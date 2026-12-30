package seaweedfs

import (
	"context"
	"crypto/rand"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/FerasHamam/dedup-file-storage/file-service/internal/storage"
)

// These two tests talk to the real SeaweedFS.

func TestGetPutDelete(t *testing.T) {
	ctx := context.Background()
	s := newTestStore(t)
	id := "test-" + rand.Text()
	t.Cleanup(func() { s.Delete(ctx, id) })

	// the second Put replaces the content of the first
	for _, content := range []string{"Hello, SeaweedFS!", "something longer than before"} {
		if err := s.Put(ctx, id, strings.NewReader(content), int64(len(content))); err != nil {
			t.Fatalf("put: %v", err)
		}
		body, err := s.Get(ctx, id)
		if err != nil {
			t.Fatalf("get: %v", err)
		}
		data, err := io.ReadAll(body)
		body.Close()
		if err != nil {
			t.Fatalf("read: %v", err)
		}
		if string(data) != content {
			t.Fatalf("got %q, want %q", data, content)
		}
	}

	if err := s.Delete(ctx, id); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if _, err := s.Get(ctx, id); !errors.Is(err, storage.ErrNotFound) {
		t.Fatalf("get after delete: got %v, want ErrNotFound", err)
	}
}

func TestGetUnknown(t *testing.T) {
	s := newTestStore(t)
	if _, err := s.Get(context.Background(), "test-"+rand.Text()); !errors.Is(err, storage.ErrNotFound) {
		t.Fatalf("got %v, want ErrNotFound", err)
	}
}

func newTestStore(t *testing.T) *Seaweedfs {
	t.Helper()
	url := os.Getenv("SEAWEED_FILER_URL")
	if url == "" {
		t.Fatal("SEAWEED_FILER_URL is not set, load it with: set -a; source ../.env; set +a")
	}
	return NewSeaweedfs(url, &http.Client{})
}

// The tests below use a small fake server, so they can cause errors on purpose.

func TestServerError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	t.Cleanup(server.Close)

	checkErrors(t, context.Background(), server.URL, map[string]error{
		"get":    storage.ErrFailedToGetFile,
		"put":    storage.ErrFailedToPutFile,
		"delete": storage.ErrFailedToDeleteFile,
	})
}

func TestServerIsDown(t *testing.T) {
	server := httptest.NewServer(nil)
	server.Close() // nobody listens on this address any more

	checkErrors(t, context.Background(), server.URL, map[string]error{
		"get":    storage.ErrStorageUnavailable,
		"put":    storage.ErrStorageUnavailable,
		"delete": storage.ErrStorageUnavailable,
	})
}

func TestCancelledRequest(t *testing.T) {
	server := httptest.NewServer(nil)
	t.Cleanup(server.Close)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	// the client gave up, so this must not look like a problem of the storage
	checkErrors(t, ctx, server.URL, map[string]error{
		"get":    context.Canceled,
		"put":    context.Canceled,
		"delete": context.Canceled,
	})
}

// checkErrors calls all three methods and compares their errors.
func checkErrors(t *testing.T, ctx context.Context, url string, want map[string]error) {
	t.Helper()
	s := NewSeaweedfs(url, &http.Client{})
	_, getErr := s.Get(ctx, "id")
	got := map[string]error{
		"get":    getErr,
		"put":    s.Put(ctx, "id", strings.NewReader("hello"), 5),
		"delete": s.Delete(ctx, "id"),
	}
	for name := range want {
		if !errors.Is(got[name], want[name]) {
			t.Errorf("%s: got %v, want %v", name, got[name], want[name])
		}
	}
}
