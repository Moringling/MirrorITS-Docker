package main

import (
	"context"
	"database/sql"
	"flag"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/distribution/distribution/v3/configuration"
	"github.com/distribution/distribution/v3/registry"
	_ "github.com/distribution/distribution/v3/registry/storage/driver/filesystem"
	_ "modernc.org/sqlite"

	"hub.itstudio.club/backend/internal/admin"
	"hub.itstudio.club/backend/internal/client"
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

	f, err := os.Open("config.yml")
	if err != nil {
		log.Fatalf("open config: %v", err)
	}
	cfg, err := configuration.Parse(f)
	if err != nil {
		log.Fatalf("parse config: %v", err)
	}
	f.Close()

	go runRegistry(ctx, cfg)
	go runAdmin(ctx, cfg)

	<-ctx.Done()
	log.Println("Shutting down")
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

func runRegistry(ctx context.Context, cfg *configuration.Configuration) {
	reg, err := registry.NewRegistry(ctx, cfg)
	if err != nil {
		log.Fatalf("new registry: %v", err)
	}
	log.Printf("registry listening on %s", cfg.HTTP.Addr)
	if err := reg.ListenAndServe(); err != nil {
		log.Fatalf("registry server: %v", err)
	}
}

func runAdmin(ctx context.Context, cfg *configuration.Configuration) {
	dbPath := databasePath()

	storageRoot := ""
	if fsParams, ok := cfg.Storage["filesystem"]; ok {
		if rootRaw, ok := fsParams["rootdirectory"]; ok {
			if rootStr, ok := rootRaw.(string); ok {
				storageRoot = rootStr
			}
		}
	}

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
	go stats.Run(ctx, db, accessLogPath, statsInterval)

	uploadDir := os.Getenv("UPLOAD_DIR")
	if uploadDir == "" {
		uploadDir = filepath.Join(filepath.Dir(dbPath), "uploads")
	}

	registryURL := strings.TrimRight(os.Getenv("REGISTRY_URL"), "/")
	if registryURL == "" {
		registryURL = "http://127.0.0.1:5000"
	}
	adminAddr := os.Getenv("ADMIN_ADDR")
	if adminAddr == "" {
		adminAddr = ":8080"
	}
	regClient := client.NewRegistryClient(registryURL)
	srv := &http.Server{
		Addr:    adminAddr,
		Handler: admin.NewServer(regClient, db, storageRoot, uploadDir).Handler(),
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
