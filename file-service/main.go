package main

import (
	"context"
	"database/sql"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/FerasHamam/dedup-file-storage/file-service/internal/files"
	"github.com/FerasHamam/dedup-file-storage/file-service/internal/health"
	"github.com/FerasHamam/dedup-file-storage/file-service/internal/storage/seaweedfs"

	_ "github.com/jackc/pgx/v5/stdlib"
)

func main() {
	// Postgres
	db, err := sql.Open("pgx", os.Getenv("DATABASE_URL"))
	if err != nil {
		log.Fatalf("Failed to connect to the database: %v", err)
	}
	if err := db.Ping(); err != nil {
		log.Fatalf("Failed to reach the database: %v", err)
	}

	mux := http.NewServeMux()

	// health
	var healthHandler *health.Handler = health.NewHandler("1.0.0", db)
	healthHandler.RegisterRoutes(mux)

	// files
	var seaweedURL string = os.Getenv("SEAWEED_FILER_URL")
	if seaweedURL == "" {
		log.Fatal("SEAWEED URL is not set")
	}
	var seaweedStore *seaweedfs.Seaweedfs = seaweedfs.NewSeaweedfs(seaweedURL, &http.Client{})
	var repo *files.Repository = files.NewRepository(db)
	var service *files.Service = files.NewService(repo, seaweedStore)
	var filesHandler *files.Handler = files.NewHandler(service)
	filesHandler.RegisterRoutes(mux)

	// cleanup job
	cleanupInterval := 5 * time.Minute
	if value := os.Getenv("CLEANUP_INTERVAL"); value != "" {
		cleanupInterval, err = time.ParseDuration(value)
		if err != nil || cleanupInterval <= 0 {
			log.Fatalf("CLEANUP_INTERVAL must be a duration like 5m or 30s, got %q", value)
		}
	}
	go service.RunCleanup(context.Background(), cleanupInterval)

	// Server
	addr := os.Getenv("LISTEN_ADDR")
	if addr == "" {
		addr = "127.0.0.1:2020"
	}
	log.Printf("listening on %s", addr)
	log.Fatal(http.ListenAndServe(addr, mux))
}
