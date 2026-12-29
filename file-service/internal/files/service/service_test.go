package service

import (
	"context"
	"database/sql"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"

	"github.com/FerasHamam/hybrid-file-storage/file-service/internal/files/model"
	"github.com/FerasHamam/hybrid-file-storage/file-service/internal/files/repository"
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
