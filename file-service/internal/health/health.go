package health

import (
	"database/sql"
	"log"
	"net/http"

	"github.com/FerasHamam/hybrid-file-storage/file-service/internal/web"
)

type Handler struct {
	version string
	db      *sql.DB
}

func NewHandler(version string, db *sql.DB) *Handler {
	return &Handler{version: version, db: db}
}

func (h *Handler) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /health", h.healthCheck)
}

func (h *Handler) healthCheck(w http.ResponseWriter, r *http.Request) {

	var healthStatus map[string]string

	err := h.db.PingContext(r.Context())
	if err != nil {
		log.Printf("Health Check: %v", err)
		healthStatus = map[string]string{
			"status":  "not ready",
			"version": h.version,
		}
		web.WriteJson(w, http.StatusServiceUnavailable, healthStatus)
		return
	}

	healthStatus = map[string]string{
		"status":  "ready",
		"version": h.version,
	}
	web.WriteJson(w, http.StatusOK, healthStatus)
}
