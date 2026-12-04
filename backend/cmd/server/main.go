package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/distribution/distribution/v3/configuration"
	"github.com/distribution/distribution/v3/registry"
	_ "github.com/distribution/distribution/v3/registry/storage/driver/filesystem"
	_ "modernc.org/sqlite"

	"hub.itstudio.club/backend/internal/admin"
	"hub.itstudio.club/backend/internal/client"
	"hub.itstudio.club/backend/internal/store"
)

func main() {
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
	dbPath := os.Getenv("DB_PATH")
	if dbPath == "" {
		dbPath = "mirror.db"
	}

	storageRoot := ""
	if fsParams, ok := cfg.Storage["filesystem"]; ok {
		if rootRaw, ok := fsParams["rootdirectory"]; ok {
			if rootStr, ok := rootRaw.(string); ok {
				storageRoot = rootStr
			}
		}
	}

	db, err := store.Open(dbPath)
	if err != nil {
		log.Fatalf("open db: %v", err)
	}
	defer db.Close()

	if err := store.MigrateDir(db, "../migrations"); err != nil {
		log.Fatalf("migrate: %v", err)
	}

	regClient := client.NewRegistryClient("http://127.0.0.1:5000")
	srv := &http.Server{
		Addr:    ":8080",
		Handler: admin.NewServer(regClient, db, storageRoot).Handler(),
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
