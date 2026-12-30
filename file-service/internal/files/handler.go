package files

import (
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"strconv"

	"github.com/FerasHamam/hybrid-file-storage/file-service/internal/web"
)

type fileResponse struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Size        int64  `json:"size"`
	ContentType string `json:"contentType"`
	CreatedAt   string `json:"createdAt"`
}

type Handler struct {
	service *Service
}

var (
	ErrNameRequired        = errors.New("name is required")
	ErrSizeRequired        = errors.New("Content-Length is required and must be more than 0")
	ErrContentTypeRequired = errors.New("Content-Type is not specified")
)

func writeError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrNameRequired),
		errors.Is(err, ErrSizeRequired),
		errors.Is(err, ErrContentTypeRequired):
		web.WriteJson(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
	case errors.Is(err, ErrFileNotFound):
		web.WriteJson(w, http.StatusNotFound, map[string]string{"error": "file not found"})
	case errors.Is(err, ErrFileFailed):
		web.WriteJson(w, http.StatusConflict, map[string]string{"error": "file has a failed status"})
	case errors.Is(err, ErrFileNotReady):
		web.WriteJson(w, http.StatusConflict, map[string]string{"error": "file is not ready yet"})
	default:
		log.Printf("request failed: %v", err)
		web.WriteJson(w, http.StatusInternalServerError, map[string]string{"error": "something went wrong"})
	}
}

func NewHandler(service *Service) *Handler {
	return &Handler{service: service}
}

func (h *Handler) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /files", h.UploadFile)
	mux.HandleFunc("GET /files/{id}", h.DownloadFile)
	mux.HandleFunc("GET /files/{id}/info", h.GetFileInfo)
	mux.HandleFunc("DELETE /files/{id}", h.DeleteFile)
}

func (h *Handler) UploadFile(w http.ResponseWriter, r *http.Request) {
	name := r.URL.Query().Get("name")
	contentType := r.Header.Get("Content-Type")
	size := r.ContentLength // bytes
	if name == "" {
		writeError(w, ErrNameRequired)
		return
	}

	if size <= 0 {
		writeError(w, ErrSizeRequired)
		return
	}

	if contentType == "" {
		writeError(w, ErrContentTypeRequired)
		return
	}
	file, err := h.service.Upload(r.Context(), name, contentType, size, r.Body)
	if err != nil {
		writeError(w, fmt.Errorf("upload %q: %w", name, err))
		return
	}

	web.WriteJson(w, http.StatusCreated, map[string]string{"id": file.GetID()})
}

func (h *Handler) DownloadFile(w http.ResponseWriter, r *http.Request) {
	fileId := r.PathValue("id")
	file, body, err := h.service.Download(r.Context(), fileId)
	if err != nil {
		writeError(w, err)
		return
	}
	defer body.Close()
	w.Header().Set("Content-Type", file.GetContentType())
	w.Header().Set("Content-Length", strconv.FormatInt(file.GetSize(), 10))
	if _, err := io.Copy(w, body); err != nil {
		log.Printf("download %s: %v", fileId, err)
	}
}

func (h *Handler) GetFileInfo(w http.ResponseWriter, r *http.Request) {
	fileId := r.PathValue("id")
	file, err := h.service.GetInfo(r.Context(), fileId)
	if err != nil {
		writeError(w, err)
		return
	}
	response := fileResponse{ID: file.GetID(), Name: file.GetName(),
		Size: file.GetSize(), ContentType: file.GetContentType(),
		CreatedAt: file.GetCreatedAt()}
	web.WriteJson(w, http.StatusOK, response)
}

func (h *Handler) DeleteFile(w http.ResponseWriter, r *http.Request) {
	fileId := r.PathValue("id")
	deletedFile, err := h.service.Delete(r.Context(), fileId)
	if err != nil {
		writeError(w, err)
		return
	}
	response := fileResponse{ID: deletedFile.GetID(), Name: deletedFile.GetName(),
		Size: deletedFile.GetSize(), ContentType: deletedFile.GetContentType(),
		CreatedAt: deletedFile.GetCreatedAt()}
	web.WriteJson(w, http.StatusOK, response)
}
