// Package source describes the upstream registries that the mirror proxies.
//
// Each source gets its own distribution pull-through cache instance and its own
// public hostname, for example ghcr.example.com. The configuration is loaded
// once at startup; adding a source requires editing the configuration file and
// restarting the service.
package source

import (
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"regexp"
	"strings"
	"time"

	yaml "go.yaml.in/yaml/v2"
)

// KeySeparator joins a source id and a repository name into the internal
// database identity. "~" is not a valid character in a Docker repository name,
// so this cannot collide with a real upstream repository.
const KeySeparator = "~"

var idPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,31}$`)

// Config is the root of sources.yml.
type Config struct {
	Version int      `yaml:"version"`
	Sources []Source `yaml:"sources"`
}

// Source is one upstream registry and its local distribution instance.
type Source struct {
	ID   string `yaml:"id"`
	Name string `yaml:"name"`
	Host string `yaml:"host"`

	Default bool `yaml:"default"`

	RemoteURL string `yaml:"remoteurl"`
	Username  string `yaml:"username"`
	Password  string `yaml:"password"`

	// CredentialHelper is an optional docker-credential-* command passed to
	// distribution's proxy.exec configuration.
	CredentialHelper   string `yaml:"credential_helper"`
	CredentialLifetime string `yaml:"credential_lifetime"`

	TTL string `yaml:"ttl"`

	StorageRoot string `yaml:"storage_root"`
	Listen      string `yaml:"listen"`
	// AdminURL overrides the URL the admin API uses to reach this instance.
	// When empty, InternalURL derives it from Listen.
	AdminURL string `yaml:"admin_url"`

	Public *bool `yaml:"public"`

	ttlDuration                time.Duration
	credentialLifetimeDuration time.Duration
}

// Set is a validated, indexed collection of sources.
type Set struct {
	Sources []*Source
	Default *Source

	byID   map[string]*Source
	byHost map[string]*Source
}

// Load reads, expands and validates a sources.yml file.
func Load(path string) (*Set, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	expanded := os.Expand(string(data), func(key string) string {
		return os.Getenv(key)
	})
	var cfg Config
	if err := yaml.Unmarshal([]byte(expanded), &cfg); err != nil {
		return nil, fmt.Errorf("parse %s: %w", path, err)
	}
	if len(cfg.Sources) == 0 {
		return nil, fmt.Errorf("%s: no sources configured", path)
	}
	sources := make([]*Source, 0, len(cfg.Sources))
	for i := range cfg.Sources {
		item := &cfg.Sources[i]
		if err := item.normalize(); err != nil {
			return nil, err
		}
		sources = append(sources, item)
	}
	return NewSet(sources)
}

// NewSet validates and indexes a list of sources.
func NewSet(sources []*Source) (*Set, error) {
	if len(sources) == 0 {
		return nil, errors.New("at least one source is required")
	}
	set := &Set{
		Sources: sources,
		byID:    make(map[string]*Source, len(sources)),
		byHost:  make(map[string]*Source, len(sources)),
	}
	roots := make(map[string]string, len(sources))
	listens := make(map[string]string, len(sources))
	defaults := 0
	for _, item := range sources {
		if item == nil {
			return nil, errors.New("nil source")
		}
		if err := item.normalize(); err != nil {
			return nil, err
		}
		if _, ok := set.byID[item.ID]; ok {
			return nil, fmt.Errorf("duplicate source id %q", item.ID)
		}
		hostKey := normalizeHost(item.Host)
		if _, ok := set.byHost[hostKey]; ok {
			return nil, fmt.Errorf("duplicate source host %q", item.Host)
		}
		if previous, ok := roots[item.StorageRoot]; ok {
			return nil, fmt.Errorf("sources %q and %q share storage_root %q", previous, item.ID, item.StorageRoot)
		}
		if previous, ok := listens[item.Listen]; ok {
			return nil, fmt.Errorf("sources %q and %q share listen address %q", previous, item.ID, item.Listen)
		}
		roots[item.StorageRoot] = item.ID
		listens[item.Listen] = item.ID
		set.byID[item.ID] = item
		set.byHost[hostKey] = item
		if item.Default {
			defaults++
			set.Default = item
		}
	}
	if defaults == 0 {
		set.Default = sources[0]
		set.Default.Default = true
	}
	if defaults > 1 {
		return nil, errors.New("only one source may set default: true")
	}
	return set, nil
}

func (s *Source) normalize() error {
	s.ID = strings.ToLower(strings.TrimSpace(s.ID))
	s.Name = strings.TrimSpace(s.Name)
	s.Host = strings.ToLower(strings.TrimSpace(s.Host))
	s.RemoteURL = strings.TrimSpace(s.RemoteURL)
	s.StorageRoot = strings.TrimSpace(s.StorageRoot)
	s.Listen = strings.TrimSpace(s.Listen)
	s.AdminURL = strings.TrimSpace(s.AdminURL)
	s.Username = strings.TrimSpace(s.Username)
	s.CredentialHelper = strings.TrimSpace(s.CredentialHelper)
	s.CredentialLifetime = strings.TrimSpace(s.CredentialLifetime)
	s.TTL = strings.TrimSpace(s.TTL)

	if !idPattern.MatchString(s.ID) {
		return fmt.Errorf("invalid source id %q", s.ID)
	}
	if s.Name == "" {
		s.Name = s.ID
	}
	if s.Host == "" {
		return fmt.Errorf("source %q: host is required", s.ID)
	}
	if strings.ContainsAny(normalizeHost(s.Host), "/~") {
		return fmt.Errorf("source %q: invalid host %q", s.ID, s.Host)
	}
	if s.RemoteURL == "" {
		return fmt.Errorf("source %q: remoteurl is required", s.ID)
	}
	parsed, err := url.Parse(s.RemoteURL)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return fmt.Errorf("source %q: remoteurl must be an http(s) URL", s.ID)
	}
	if s.StorageRoot == "" {
		return fmt.Errorf("source %q: storage_root is required", s.ID)
	}
	if s.Listen == "" {
		return fmt.Errorf("source %q: listen is required", s.ID)
	}
	if _, _, err := net.SplitHostPort(s.Listen); err != nil {
		return fmt.Errorf("source %q: listen must be host:port: %w", s.ID, err)
	}
	if s.TTL == "" {
		s.TTL = "168h"
	}
	if s.TTL == "0" {
		s.ttlDuration = 0
	} else {
		ttl, err := time.ParseDuration(s.TTL)
		if err != nil || ttl < 0 {
			return fmt.Errorf("source %q: invalid ttl %q", s.ID, s.TTL)
		}
		s.ttlDuration = ttl
	}
	if s.CredentialLifetime != "" {
		lifetime, err := time.ParseDuration(s.CredentialLifetime)
		if err != nil || lifetime < 0 {
			return fmt.Errorf("source %q: invalid credential_lifetime %q", s.ID, s.CredentialLifetime)
		}
		s.credentialLifetimeDuration = lifetime
	}
	return nil
}

// ByID returns the source with the given id.
func (s *Set) ByID(id string) *Source {
	if s == nil {
		return nil
	}
	return s.byID[id]
}

// ByHost returns the source whose public host matches host. The port is ignored
// so Nginx's $host and Host headers with a port both work.
func (s *Set) ByHost(host string) *Source {
	if s == nil {
		return nil
	}
	return s.byHost[normalizeHost(host)]
}

// PublicSources returns the sources that may be advertised to the public UI.
func (s *Set) PublicSources() []*Source {
	if s == nil {
		return nil
	}
	items := make([]*Source, 0, len(s.Sources))
	for _, item := range s.Sources {
		if item.PublicEnabled() {
			items = append(items, item)
		}
	}
	return items
}

// Key returns the internal database identity for repo in this source.
func (s *Source) Key(repo string) string {
	return s.ID + KeySeparator + repo
}

// ParseKey splits an internal identity. Bare names without a separator are
// treated as legacy Docker Hub names.
func (s *Set) ParseKey(key string) (*Source, string, error) {
	key = strings.TrimSpace(key)
	if key == "" {
		return nil, "", errors.New("repository name is required")
	}
	index := strings.Index(key, KeySeparator)
	if index < 0 {
		if s.Default == nil {
			return nil, "", errors.New("no default source configured")
		}
		return s.Default, key, nil
	}
	id := key[:index]
	repo := key[index+1:]
	item := s.ByID(id)
	if item == nil {
		return nil, "", fmt.Errorf("unknown source %q", id)
	}
	if repo == "" {
		return nil, "", errors.New("repository name is required")
	}
	if strings.Contains(repo, KeySeparator) {
		return nil, "", errors.New("invalid repository name")
	}
	return item, repo, nil
}

// InternalURL is the loopback URL used by the admin API to reach this source's
// distribution instance.
func (s *Source) InternalURL() string {
	if s.AdminURL != "" {
		return strings.TrimRight(s.AdminURL, "/")
	}
	host, port, err := net.SplitHostPort(s.Listen)
	if err != nil {
		return "http://" + s.Listen
	}
	switch host {
	case "", "0.0.0.0", "::", "[::]":
		host = "127.0.0.1"
	}
	return "http://" + net.JoinHostPort(host, port)
}

// PublicEnabled reports whether the source is advertised to public clients.
func (s *Source) PublicEnabled() bool {
	return s.Public == nil || *s.Public
}

// TTLDuration returns the configured cache TTL. Zero means never expire.
func (s *Source) TTLDuration() time.Duration {
	return s.ttlDuration
}

// CredentialLifetimeDuration returns the configured credential helper cache
// lifetime.
func (s *Source) CredentialLifetimeDuration() time.Duration {
	return s.credentialLifetimeDuration
}

func normalizeHost(host string) string {
	host = strings.TrimSpace(strings.ToLower(host))
	host = strings.TrimSuffix(host, ".")
	if h, _, err := net.SplitHostPort(host); err == nil {
		return h
	}
	return host
}
