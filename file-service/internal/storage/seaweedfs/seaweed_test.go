package seaweedfs

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	storage "github.com/FerasHamam/hybrid-file-storage/file-service/internal/storage/interfaces"
)

func TestGetPutDelete(t *testing.T) {
	ctx := context.Background()
	s := NewSeaweedfs("http://localhost:8888", &http.Client{})

	content := "Hello, SeaweedFS!"

	// Test Put
	err := s.Put(ctx, "test_1", strings.NewReader(content), int64(len(content)))
	if err != nil {
		t.Fatalf("Put: %v", err)
	}

	// Test Get
	body, err := s.Get(ctx, "test_1")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	defer body.Close()

	data, err := io.ReadAll(body)
	if err != nil {
		t.Fatalf("ReadAll: %v", err)
	}
	if string(data) != content {
		t.Fatalf("Expected %q, got %q", content, string(data))
	}

	// Test Delete
	err = s.Delete(ctx, "test_1")
	if err != nil {
		t.Fatalf("Delete: %v", err)
	}

	// Test Get after Delete
	body, err = s.Get(ctx, "test_1")
	if !errors.Is(err, storage.ErrNotFound) {
		t.Fatalf("after delete: got %v, want ErrNotFound", err)
	}
}
