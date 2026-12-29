package service

import (
	"context"
	"database/sql"
	"errors"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"

	"github.com/FerasHamam/hybrid-file-storage/file-service/internal/files/model"
	"github.com/FerasHamam/hybrid-file-storage/file-service/internal/files/repository"
	"github.com/FerasHamam/hybrid-file-storage/file-service/internal/storage"
	"github.com/FerasHamam/hybrid-file-storage/file-service/internal/storage/seaweedfs"
)

func TestUpload(t *testing.T) {
	db, err := sql.Open("pgx", os.Getenv("DATABASE_URL"))
	if err != nil {
		t.Fatalf("open database: %v", err)
	}
	t.Cleanup(func() { db.Close() })

	ctx := context.Background()
	store := seaweedfs.NewSeaweedfs("http://127.0.0.1:8888", &http.Client{})
	s := NewService(repository.NewRepository(db), store)

	content := "hello from the service"
	file, err := s.Upload(ctx, "hello.txt", "text/plain", int64(len(content)), strings.NewReader(content))
	if err != nil {
		t.Fatalf("upload: %v", err)
	}
	t.Logf("id: %s", file.GetID())

	if file.GetStatus() != model.DONE {
		t.Fatalf("Status is not done. status: %s", file.GetStatus())
	}

	body, err := store.Get(ctx, file.GetID())
	if err != nil {
		t.Fatalf("Storage Get: %v", err)
	}
	defer body.Close()
	data, err := io.ReadAll(body)
	if err != nil {
		t.Fatalf("Error reading body: %v", err)
	}

	if string(data) != content {
		t.Fatalf("got %q, want %q", data, content)
	}
	t.Logf("Uploaded content: %q, original content: %q", string(data), content)
}

func TestDelete(t *testing.T) {
	db, err := sql.Open("pgx", os.Getenv("DATABASE_URL"))
	if err != nil {
		t.Fatalf("open database: %v", err)
	}
	t.Cleanup(func() { db.Close() })

	ctx := context.Background()
	store := seaweedfs.NewSeaweedfs("http://127.0.0.1:8888", &http.Client{})
	service := NewService(repository.NewRepository(db), store)

	// 1. Upload
	content := "hello from the service"
	file, err := service.Upload(ctx, "hello.txt", "text/plain", int64(len(content)), strings.NewReader(content))
	if err != nil {
		t.Fatalf("upload: %v", err)
	}
	t.Logf("id: %s", file.GetID())

	if file.GetStatus() != model.DONE {
		t.Fatalf("Status is not done. status: %s", file.GetStatus())
	}

	// 2. Delete
	if _, err := service.Delete(ctx, file.GetID()); err != nil {
		t.Fatalf("Service Detele failed: %v", err)
	}

	// 3. Get
	if _, err := store.Get(ctx, file.GetID()); !errors.Is(err, storage.ErrNotFound) {
		t.Fatalf("get after delete: got %v, want ErrNotFound", err)
	}

	// 4. Delete again
	if _, err := service.Delete(ctx, file.GetID()); !errors.Is(err, repository.ErrFileNotFound) {
		t.Fatalf("second delete: got %v, want ErrFileNotFound", err)
	}

}
