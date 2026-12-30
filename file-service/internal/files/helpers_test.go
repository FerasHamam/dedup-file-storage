package files

import (
	"context"
	"crypto/rand"
	"database/sql"
	"io"
	"net/http"
	"os"
	"strings"
	"sync/atomic"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"

	"github.com/FerasHamam/dedup-file-storage/file-service/internal/storage"
	"github.com/FerasHamam/dedup-file-storage/file-service/internal/storage/seaweedfs"
)

const unknownID = "00000000-0000-0000-0000-000000000000"

// env returns a setting, and stops the test with a clear message if it's missing.
func env(t *testing.T, name string) string {
	t.Helper()
	value := os.Getenv(name)
	if value == "" {
		t.Fatalf("%s is not set, load it with: set -a; source ../.env; set +a", name)
	}
	return value
}

func newTestDB(t *testing.T) *sql.DB {
	t.Helper()
	db, err := sql.Open("pgx", env(t, "DATABASE_URL"))
	if err != nil {
		t.Fatalf("open database: %v", err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

// testStore is the real SeaweedFS, but it counts the calls to Put, and a test can replace Put's result and Delete.
type testStore struct {
	storage.Storage
	puts     atomic.Int32
	putErr   error
	onDelete func(ctx context.Context, id string) error
}

func (s *testStore) Put(ctx context.Context, id string, r io.Reader, size int64) error {
	s.puts.Add(1)
	if s.putErr != nil {
		return s.putErr
	}
	return s.Storage.Put(ctx, id, r, size)
}

func (s *testStore) Delete(ctx context.Context, id string) error {
	if s.onDelete != nil {
		return s.onDelete(ctx, id)
	}
	return s.Storage.Delete(ctx, id)
}

// testService holds everything that a service test needs.
type testService struct {
	*Service
	db    *sql.DB
	store *testStore
}

func newTestService(t *testing.T) *testService {
	t.Helper()
	db := newTestDB(t)
	store := &testStore{Storage: seaweedfs.NewSeaweedfs(env(t, "SEAWEED_FILER_URL"), &http.Client{})}
	return &testService{Service: NewService(NewRepository(db), store), db: db, store: store}
}

// upload uploads a text and removes everything about it when the test ends.
func (s *testService) upload(t *testing.T, name, text string) *File {
	t.Helper()
	file, err := s.Upload(context.Background(), name, "text/plain", int64(len(text)), strings.NewReader(text))
	if err != nil {
		t.Fatalf("upload %s: %v", name, err)
	}
	s.removeLater(t, file.GetHash())
	return file
}

func (s *testService) removeLater(t *testing.T, hash string) {
	t.Helper()
	t.Cleanup(func() {
		removeContent(t, s.db, hash)
		s.store.Delete(context.Background(), hash)
	})
}

// download returns the text of a file.
func (s *testService) download(t *testing.T, id string) string {
	t.Helper()
	_, body, err := s.Download(context.Background(), id)
	if err != nil {
		t.Fatalf("download %s: %v", id, err)
	}
	defer body.Close()
	data, err := io.ReadAll(body)
	if err != nil {
		t.Fatalf("read %s: %v", id, err)
	}
	return string(data)
}

// removeContent deletes a content and all files that use it.
func removeContent(t *testing.T, db *sql.DB, hash string) {
	t.Helper()
	for _, query := range []string{
		"DELETE FROM FILE WHERE CONTENT_HASH = $1",
		"DELETE FROM CONTENT WHERE HASH = $1",
	} {
		if _, err := db.ExecContext(context.Background(), query, hash); err != nil {
			t.Errorf("clean up %s: %v", hash, err)
		}
	}
}

func countContents(t *testing.T, db *sql.DB, hash string) int {
	t.Helper()
	var count int
	if err := db.QueryRowContext(context.Background(), "SELECT count(*) FROM CONTENT WHERE HASH = $1", hash).Scan(&count); err != nil {
		t.Fatalf("count contents: %v", err)
	}
	return count
}

// uniqueText returns a text that no other test and no earlier run has used.
func uniqueText(t *testing.T) string {
	t.Helper()
	return t.Name() + " " + rand.Text()
}
