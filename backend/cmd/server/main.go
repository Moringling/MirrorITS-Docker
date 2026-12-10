package main

import (
	"context"
	"database/sql"
	"errors"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"sync"
	"syscall"
	"time"

	"github.com/distribution/distribution/v3/configuration"
	"github.com/distribution/distribution/v3/registry"
	_ "github.com/distribution/distribution/v3/registry/storage/driver/filesystem"
	_ "modernc.org/sqlite"

	"hub.itstudio.club/backend/internal/admin"
	"hub.itstudio.club/backend/internal/source"
	"hub.itstudio.club/backend/internal/stats"
	"hub.itstudio.club/backend/internal/store"
)

func main() {
	initAdmin := flag.String("init-admin", "", "create or reset an admin user and exit")
	adminPassword := flag.String("admin-password", "", "password for -init-admin; a random password is generated when empty")
	flag.Parse()

	if *initAdmin != "" {
		initAdminUser(*initAdmin, *adminPassword)
		return
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	sources, err := loadSources()
	if err != nil {
		log.Fatalf("load sources: %v", err)
	}

	registries := startRegistries(ctx, sources)
	go runAdmin(ctx, sources)

	<-ctx.Done()
	log.Println("Shutting down")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	registries.shutdown(shutdownCtx)
}

func databasePath() string {
	if value := os.Getenv("DB_PATH"); value != "" {
		return value
	}
	return "mirror.db"
}

func migrationsPath() string {
	if value := os.Getenv("MIGRATIONS_DIR"); value != "" {
		return value
	}
	return "../migrations"
}

func openDatabase(path string) (*sql.DB, error) {
	db, err := store.Open(path)
	if err != nil {
		return nil, err
	}
	if err := store.MigrateDir(db, migrationsPath()); err != nil {
		_ = db.Close()
		return nil, err
	}
	return db, nil
}

func initAdminUser(username, password string) {
	if password == "" {
		generated, err := admin.GeneratePassword()
		if err != nil {
			log.Fatalf("generate password: %v", err)
		}
		password = generated
	}
	db, err := openDatabase(databasePath())
	if err != nil {
		log.Fatalf("open db: %v", err)
	}
	defer db.Close()
	hash, err := admin.HashPassword(password)
	if err != nil {
		log.Fatalf("hash password: %v", err)
	}
	if err := store.UpsertUser(context.Background(), db, username, hash); err != nil {
		log.Fatalf("save admin: %v", err)
	}
	log.Printf("admin user %q created. password: %s", username, password)
}

// loadSources reads sources.yml. When it does not exist, the legacy config.yml
// is converted into a single Docker Hub source so existing deployments keep
// working without a configuration migration.
func loadSources() (*source.Set, error) {
	path := os.Getenv("SOURCES_CONFIG")
	if path == "" {
		path = "sources.yml"
	}
	set, err := source.Load(path)
	if err == nil {
		return set, nil
	}
	if !os.IsNotExist(err) {
		return nil, err
	}
	return legacySources()
}

func legacySources() (*source.Set, error) {
	f, err := os.Open("config.yml")
	if err != nil {
		return nil, err
	}
	defer f.Close()
	cfg, err := configuration.Parse(f)
	if err != nil {
		return nil, err
	}

	root := ""
	if params, ok := cfg.Storage["filesystem"]; ok {
		if value, ok := params["rootdirectory"].(string); ok {
			root = value
		}
	}
	if root == "" {
		return nil, errors.New("config.yml: storage.filesystem.rootdirectory is required")
	}
	remoteURL := cfg.Proxy.RemoteURL
	if remoteURL == "" {
		remoteURL = "https://registry-1.docker.io"
	}
	listen := cfg.HTTP.Addr
	if listen == "" {
		listen = "0.0.0.0:5000"
	}
	ttl := "168h"
	if cfg.Proxy.TTL != nil {
		if *cfg.Proxy.TTL == 0 {
			ttl = "0"
		} else {
			ttl = cfg.Proxy.TTL.String()
		}
	}
	host := os.Getenv("PUBLIC_REGISTRY_HOST")
	if host == "" {
		host = "hub.itstudio.club"
	}
	public := true
	item := &source.Source{
		ID:          "docker",
		Name:        "Docker Hub",
		Host:        host,
		Default:     true,
		RemoteURL:   remoteURL,
		Username:    cfg.Proxy.Username,
		Password:    cfg.Proxy.Password,
		TTL:         ttl,
		StorageRoot: root,
		Listen:      listen,
		AdminURL:    os.Getenv("REGISTRY_URL"),
		Public:      &public,
	}
	if cfg.Proxy.Exec != nil {
		item.CredentialHelper = cfg.Proxy.Exec.Command
		if cfg.Proxy.Exec.Lifetime != nil {
			item.CredentialLifetime = cfg.Proxy.Exec.Lifetime.String()
		}
	}
	return source.NewSet([]*source.Source{item})
}

type registrySet struct {
	mu    sync.Mutex
	items map[string]*registry.Registry
}

func (r *registrySet) add(id string, reg *registry.Registry) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.items[id] = reg
}

func (r *registrySet) remove(id string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.items, id)
}

func (r *registrySet) shutdown(ctx context.Context) {
	r.mu.Lock()
	items := make(map[string]*registry.Registry, len(r.items))
	for id, reg := range r.items {
		items[id] = reg
	}
	r.mu.Unlock()
	for id, reg := range items {
		if err := reg.Shutdown(ctx); err != nil {
			log.Printf("shutdown registry %s: %v", id, err)
		}
	}
}

// startRegistries starts one distribution instance per source. A source whose
// upstream is unreachable must not prevent the other sources from starting; the
// failed source is logged and stays unavailable until the next restart.
func startRegistries(ctx context.Context, sources *source.Set) *registrySet {
	set := &registrySet{items: make(map[string]*registry.Registry, len(sources.Sources))}
	for _, item := range sources.Sources {
		go func(item *source.Source) {
			reg, err := newRegistry(ctx, item)
			if err != nil {
				log.Printf("registry %s unavailable: %v", item.ID, err)
				return
			}
			set.add(item.ID, reg)
			log.Printf("registry %s listening on %s (public %s)", item.ID, item.Listen, item.Host)
			err = reg.ListenAndServe()
			set.remove(item.ID)
			if err != nil && !errors.Is(err, http.ErrServerClosed) && ctx.Err() == nil {
				log.Printf("registry %s server: %v", item.ID, err)
			}
		}(item)
	}
	return set
}

func newRegistry(ctx context.Context, item *source.Source) (reg *registry.Registry, err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			err = fmt.Errorf("initialize registry: %v", recovered)
		}
	}()
	return registry.NewRegistry(ctx, item.DistributionConfig())
}

func runAdmin(ctx context.Context, sources *source.Set) {
	dbPath := databasePath()

	db, err := openDatabase(dbPath)
	if err != nil {
		log.Fatalf("open db: %v", err)
	}
	defer db.Close()

	accessLogPath := os.Getenv("ACCESS_LOG_PATH")
	if accessLogPath == "" {
		accessLogPath = "/var/log/nginx/mirror.access.log"
	}
	statsInterval := 24 * time.Hour
	if value := os.Getenv("STATS_INTERVAL"); value != "" {
		parsed, err := time.ParseDuration(value)
		if err != nil {
			log.Fatalf("parse STATS_INTERVAL: %v", err)
		}
		statsInterval = parsed
	}
	resolveSource := func(host string) string {
		if item := sources.ByHost(host); item != nil {
			return item.ID
		}
		if sources.Default != nil {
			return sources.Default.ID
		}
		return ""
	}
	go stats.Run(ctx, db, accessLogPath, statsInterval, resolveSource)

	uploadDir := os.Getenv("UPLOAD_DIR")
	if uploadDir == "" {
		uploadDir = filepath.Join(filepath.Dir(dbPath), "uploads")
	}

	adminAddr := os.Getenv("ADMIN_ADDR")
	if adminAddr == "" {
		adminAddr = ":8080"
	}
	srv := &http.Server{
		Addr:    adminAddr,
		Handler: admin.NewServer(sources, db, uploadDir).Handler(),
	}

	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutdownCtx)
	}()

	log.Printf("admin api listening on %s", srv.Addr)
	if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatalf("admin serve: %v", err)
	}
}
