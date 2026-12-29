package main

import (
	"database/sql"
	"log"
	"net/http"
	"os"

	"github.com/FerasHamam/hybrid-file-storage/file-service/internal/health"
	_ "github.com/jackc/pgx/v5/stdlib"
)

func main() {
	db, err := sql.Open("pgx", os.Getenv("DATABASE_URL"))
	if err != nil {
		log.Fatalf("Failed to connect to the database: %v", err)
	}
	if err := db.Ping(); err != nil {
		log.Fatalf("Failed to reach the database: %v", err)
	}
	mux := http.NewServeMux()
	healthHandler := health.NewHandler("1.0.0", db)
	healthHandler.RegisterRoutes(mux)

	log.Println("listening on 127.0.0.1:2020")
	log.Fatal(http.ListenAndServe("127.0.0.1:2020", mux))
}
