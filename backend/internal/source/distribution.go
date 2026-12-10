package source

import (
	"net/http"

	"github.com/distribution/distribution/v3/configuration"
)

// DistributionConfig builds the distribution configuration for this source.
// The resulting instance is a read-only pull-through cache listening on Listen.
func (s *Source) DistributionConfig() *configuration.Configuration {
	ttl := s.TTLDuration()
	proxy := configuration.Proxy{
		RemoteURL: s.RemoteURL,
		Username:  s.Username,
		Password:  s.Password,
		TTL:       &ttl,
	}
	if s.CredentialHelper != "" {
		exec := &configuration.ExecConfig{Command: s.CredentialHelper}
		if lifetime := s.CredentialLifetimeDuration(); lifetime > 0 {
			exec.Lifetime = &lifetime
		}
		proxy.Exec = exec
		proxy.Username = ""
		proxy.Password = ""
	}

	return &configuration.Configuration{
		Version: configuration.CurrentVersion,
		Log: configuration.Log{
			Level:     "info",
			Fields:    map[string]any{"service": "mirror", "source": s.ID},
			AccessLog: configuration.AccessLog{Disabled: true},
		},
		Storage: configuration.Storage{
			"filesystem": configuration.Parameters{"rootdirectory": s.StorageRoot},
			"cache":      configuration.Parameters{"blobdescriptor": "inmemory"},
			"delete":     configuration.Parameters{"enabled": true},
		},
		Proxy: proxy,
		HTTP: configuration.HTTP{
			Addr:    s.Listen,
			Headers: http.Header{"X-Content-Type-Options": {"nosniff"}},
		},
		Catalog: configuration.Catalog{MaxEntries: 10000},
		Tags:    configuration.Tags{MaxTags: 10000},
	}
}
