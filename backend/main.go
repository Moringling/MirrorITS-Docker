package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"syscall"

	"github.com/distribution/distribution/v3/configuration"
	"github.com/distribution/distribution/v3/registry"

	_ "github.com/distribution/distribution/v3/registry/storage/driver/filesystem"
)

func main() {
	f, err := os.Open("config.yml")
	if err != nil {
		log.Fatal(err)
	}
	cfg, err := configuration.Parse(f)
	if err != nil {
		log.Fatal(err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	reg, err := registry.NewRegistry(ctx, cfg)
	if err != nil {
		log.Fatal(err)
	}

	log.Printf("mirror registry listening on %s", cfg.HTTP.Addr)
	if err := reg.ListenAndServe(); err != nil {
		log.Fatal(err)
	}
}
