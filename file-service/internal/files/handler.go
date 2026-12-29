package files

import (
	"log"
	"net/http"

	"github.com/FerasHamam/hybrid-file-storage/file-service/internal/files/service"
	"github.com/FerasHamam/hybrid-file-storage/file-service/internal/web"
)

type Handler struct {
	service *service.Service
}

func NewHandler(service *service.Service) *Handler {
	return &Handler{service: service}
}

func (h *Handler) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /files", h.upload)
}

func (h *Handler) upload(w http.ResponseWriter, r *http.Request) {
	name := r.URL.Query().Get("name")
	contentType := r.Header.Get("Content-Type")
	size := r.ContentLength // bytes
	if name == "" {
		web.WriteJson(w, http.StatusBadRequest, map[string]string{"error": "name is required"})
		return
	}

	if size <= 0 {
		web.WriteJson(w, http.StatusBadRequest, map[string]string{"error": "Content-Length is required and must be more than 0"})
		return
	}

	if contentType == "" {
		web.WriteJson(w, http.StatusBadRequest, map[string]string{"error": "Content-Type is not specified"})
		return
	}
	file, err := h.service.Upload(r.Context(), name, contentType, size, r.Body)
	if err != nil {
		log.Printf("upload %q: %v", name, err)
		web.WriteJson(w, http.StatusInternalServerError, map[string]string{"error": "Could not store the file"})
		return
	}
	// 5. 201 with a fileResponse
	web.WriteJson(w, http.StatusCreated, map[string]string{"id": file.GetID()})
}
