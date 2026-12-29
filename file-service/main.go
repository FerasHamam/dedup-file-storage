package main

import (
	"database/sql"
	"log"
	"net/http"
	"os"

	"github.com/FerasHamam/hybrid-file-storage/file-service/internal/files"
	"github.com/FerasHamam/hybrid-file-storage/file-service/internal/files/repository"
	"github.com/FerasHamam/hybrid-file-storage/file-service/internal/files/service"
	"github.com/FerasHamam/hybrid-file-storage/file-service/internal/health"
	"github.com/FerasHamam/hybrid-file-storage/file-service/internal/storage/seaweedfs"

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
	var seaweedURL string = os.Getenv("SEAWEED_URL")
	if seaweedURL == "" {
		log.Fatal("SEAWEED URL is not set")
	}
	var seaweedStore *seaweedfs.Seaweedfs = seaweedfs.NewSeaweedfs(seaweedURL, &http.Client{})
	var repo *repository.Repository = repository.NewRepository(db)
	var service *service.Service = service.NewService(repo, seaweedStore)
	var filesHandler *files.Handler = files.NewHandler(service)
	filesHandler.RegisterRoutes(mux)

	// Server
	log.Println("listening on 127.0.0.1:2020")
	log.Fatal(http.ListenAndServe("127.0.0.1:2020", mux))
}
