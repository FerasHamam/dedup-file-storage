package files

import (
	"context"
	"database/sql"
	"errors"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"

	"github.com/FerasHamam/hybrid-file-storage/file-service/internal/storage"
	"github.com/FerasHamam/hybrid-file-storage/file-service/internal/storage/seaweedfs"
	_ "github.com/jackc/pgx/v5/stdlib"
)

func TestUpload(t *testing.T) {
	db, err := sql.Open("pgx", os.Getenv("DATABASE_URL"))
	if err != nil {
		t.Fatalf("open database: %v", err)
	}
	t.Cleanup(func() { db.Close() })

	ctx := context.Background()
	store := seaweedfs.NewSeaweedfs("http://127.0.0.1:8888", &http.Client{})
	s := NewService(NewRepository(db), store)

	content := "hello from the service"
	file, err := s.Upload(ctx, "hello.txt", "text/plain", int64(len(content)), strings.NewReader(content))
	if err != nil {
		t.Fatalf("upload: %v", err)
	}
	t.Logf("id: %s", file.GetID())

	if file.GetStatus() != DONE {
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
	store := seaweedfs.NewSeaweedfs(os.Getenv("SEAWEED_URL"), &http.Client{})
	service := NewService(NewRepository(db), store)

	// 1. Upload
	content := "Test Delete"
	file, err := service.Upload(ctx, "hello.txt", "text/plain", int64(len(content)), strings.NewReader(content))
	if err != nil {
		t.Fatalf("upload: %v", err)
	}
	t.Logf("id: %s", file.GetID())

	if file.GetStatus() != DONE {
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
	if _, err := service.Delete(ctx, file.GetID()); !errors.Is(err, ErrFileNotFound) {
		t.Fatalf("second delete: got %v, want ErrFileNotFound", err)
	}

}

func TestDownload(t *testing.T) {
	db, err := sql.Open("pgx", os.Getenv("DATABASE_URL"))
	if err != nil {
		t.Fatalf("open database: %v", err)
	}
	t.Cleanup(func() { db.Close() })

	ctx := context.Background()
	store := seaweedfs.NewSeaweedfs(os.Getenv("SEAWEED_URL"), &http.Client{})
	service := NewService(NewRepository(db), store)

	// 1. Upload
	content := "Test Download"
	file, err := service.Upload(ctx, "hello.txt", "text/plain", int64(len(content)), strings.NewReader(content))
	if err != nil {
		t.Fatalf("upload: %v", err)
	}
	t.Logf("id: %s", file.GetID())

	if file.GetStatus() != DONE {
		t.Fatalf("Status is not done. status: %s", file.GetStatus())
	}

	file, body, err := service.Download(ctx, file.GetID())
	if err != nil {
		t.Fatalf("Download failed:")
	}
	defer body.Close()

	downloadedContentByets, err := io.ReadAll(body)
	if err != nil {
		t.Fatalf("Reading the file bytes failed, id: %v", file.GetID())
	}

	downloadedContent := string(downloadedContentByets)
	if downloadedContent != content {
		t.Fatalf("Mismatch between the downloaded content: %v and the original content %v", downloadedContent, content)
	}

	t.Logf("file id: %v, original content: %v, downloaded content: %v", file.GetID(), content, downloadedContent)

	_, err = service.Delete(ctx, file.GetID())
	if err != nil {
		t.Fatalf("Deleting file: %v failed", file.GetID())
	}

	_, _, err = service.Download(ctx, file.GetID())
	if err == nil {
		t.Fatalf("Test Failed downloading already deleted file.")
	}

	if !errors.Is(err, ErrFileNotFound) {
		t.Fatalf("Expecting ErrFileNotFound err got %v", err)
	}

	t.Logf("Test Log: %v", err)
}
