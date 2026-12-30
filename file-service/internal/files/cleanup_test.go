package files

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/FerasHamam/dedup-file-storage/file-service/internal/storage"
)

func (s *testService) mustDelete(t *testing.T, file *File) {
	t.Helper()
	if _, err := s.Delete(context.Background(), file.GetID()); err != nil {
		t.Fatalf("delete %s: %v", file.GetName(), err)
	}
}

func (s *testService) mustCleanUp(t *testing.T) {
	t.Helper()
	if err := s.CleanUp(context.Background()); err != nil {
		t.Fatalf("clean up: %v", err)
	}
}

func (s *testService) bytesExist(t *testing.T, hash string) bool {
	t.Helper()
	body, err := s.store.Get(context.Background(), hash)
	if errors.Is(err, storage.ErrNotFound) {
		return false
	}
	if err != nil {
		t.Fatalf("get bytes: %v", err)
	}
	body.Close()
	return true
}

func TestCleanUp(t *testing.T) {
	s := newTestService(t)
	text := uniqueText(t)
	file := s.upload(t, "cat.png", text)
	hash := file.GetHash()

	// a file that is still there keeps its bytes
	s.mustCleanUp(t)
	if got := s.download(t, file.GetID()); got != text {
		t.Fatalf("got %q, want %q", got, text)
	}

	s.mustDelete(t, file)
	if !s.bytesExist(t, hash) {
		t.Fatal("Delete only marks the file, so the bytes must still be there")
	}

	s.mustCleanUp(t)
	if s.bytesExist(t, hash) {
		t.Fatal("the bytes are still there after the cleanup")
	}
	if count := countContents(t, s.db, hash); count != 0 {
		t.Fatalf("got %d contents, want 0", count)
	}
	if _, err := s.repo.GetFileByID(context.Background(), file.GetID()); !errors.Is(err, ErrFileNotFound) {
		t.Fatalf("got %v, want ErrFileNotFound", err)
	}

	// the same content can come back
	again := s.upload(t, "cat.png", text)
	if got := s.download(t, again.GetID()); got != text {
		t.Fatalf("got %q, want %q", got, text)
	}
}

func TestCleanUpKeepsSharedContent(t *testing.T) {
	s := newTestService(t)
	text := uniqueText(t)
	cat := s.upload(t, "cat.png", text)
	dog := s.upload(t, "dog.png", text)

	s.mustDelete(t, cat)
	s.mustCleanUp(t)
	if got := s.download(t, dog.GetID()); got != text {
		t.Fatalf("got %q, want %q", got, text)
	}

	s.mustDelete(t, dog)
	s.mustCleanUp(t)
	if s.bytesExist(t, dog.GetHash()) {
		t.Fatal("nobody uses the bytes any more, but they are still there")
	}
}

func TestCleanUpTriesAgain(t *testing.T) {
	s := newTestService(t)
	file := s.upload(t, "cat.png", uniqueText(t))
	s.mustDelete(t, file)

	s.store.onDelete = func(context.Context, string) error { return storage.ErrStorageUnavailable }
	if err := s.CleanUp(context.Background()); !errors.Is(err, storage.ErrStorageUnavailable) {
		t.Fatalf("got %v, want ErrStorageUnavailable", err)
	}
	// without this row, nobody would ever remove the bytes
	if count := countContents(t, s.db, file.GetHash()); count != 1 {
		t.Fatalf("got %d contents, want 1", count)
	}

	s.store.onDelete = nil
	s.mustCleanUp(t)
	if s.bytesExist(t, file.GetHash()) {
		t.Fatal("the second cleanup did not remove the bytes")
	}
}

// SeaweedFS deletes the bytes, but the connection breaks before its answer arrives.
// We get an error although the bytes are gone, so the next upload must store them again.
func TestUploadAfterLostAnswer(t *testing.T) {
	s := newTestService(t)
	text := uniqueText(t)
	s.mustDelete(t, s.upload(t, "cat.png", text))

	s.store.onDelete = func(ctx context.Context, id string) error {
		if err := s.store.Storage.Delete(ctx, id); err != nil {
			return err
		}
		return storage.ErrStorageUnavailable
	}
	if err := s.CleanUp(context.Background()); err == nil {
		t.Fatal("the cleanup must report the error")
	}
	s.store.onDelete = nil

	again := s.upload(t, "cat.png", text)
	if got := s.download(t, again.GetID()); got != text {
		t.Fatalf("got %q, want %q", got, text)
	}
}

func TestCleanUpStopsWhenStorageIsDown(t *testing.T) {
	s := newTestService(t)
	for range 3 {
		s.mustDelete(t, s.upload(t, "cat.png", uniqueText(t)))
	}

	calls := 0
	s.store.onDelete = func(context.Context, string) error {
		calls++
		return storage.ErrStorageUnavailable
	}
	if err := s.CleanUp(context.Background()); !errors.Is(err, storage.ErrStorageUnavailable) {
		t.Fatalf("got %v, want ErrStorageUnavailable", err)
	}
	if calls != 1 {
		t.Fatalf("the storage was called %d times, want 1", calls)
	}
}

func TestCleanUpContinuesAfterOneError(t *testing.T) {
	s := newTestService(t)
	bad := s.upload(t, "bad.png", uniqueText(t))
	good := s.upload(t, "good.png", uniqueText(t))
	s.mustDelete(t, bad)
	s.mustDelete(t, good)

	s.store.onDelete = func(ctx context.Context, id string) error {
		if id == bad.GetHash() {
			return storage.ErrFailedToDeleteFile
		}
		return s.store.Storage.Delete(ctx, id)
	}
	if err := s.CleanUp(context.Background()); !errors.Is(err, storage.ErrFailedToDeleteFile) {
		t.Fatalf("got %v, want ErrFailedToDeleteFile", err)
	}
	if s.bytesExist(t, good.GetHash()) {
		t.Fatal("one bad content stopped the cleanup of the others")
	}
}

func TestCleanUpWhenStorageHangs(t *testing.T) {
	s := newTestService(t)
	file := s.upload(t, "cat.png", uniqueText(t))
	s.mustDelete(t, file)

	normal := contentTimeout
	contentTimeout = 100 * time.Millisecond
	t.Cleanup(func() { contentTimeout = normal })
	s.store.onDelete = func(ctx context.Context, id string) error {
		select {
		case <-ctx.Done(): // the time limit ends the waiting
			return ctx.Err()
		case <-time.After(5 * time.Second):
			return errors.New("there was no time limit")
		}
	}

	if err := s.CleanUp(context.Background()); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("got %v, want DeadlineExceeded", err)
	}
	if count := countContents(t, s.db, file.GetHash()); count != 1 {
		t.Fatalf("got %d contents, want 1, so that the next run tries again", count)
	}
}

func TestDeleteUnusedContentKeepsUsedContent(t *testing.T) {
	s := newTestService(t)
	file := s.upload(t, "cat.png", uniqueText(t))

	_, removed, err := s.repo.DeleteUnusedContent(context.Background(), file.GetHash())
	if err != nil {
		t.Fatalf("delete unused content: %v", err)
	}
	if removed {
		t.Fatal("a content that a file uses was removed")
	}
}

func TestFindUnusedContents(t *testing.T) {
	s := newTestService(t)
	used := s.upload(t, "cat.png", uniqueText(t)).GetHash()
	unused := insertTestContent(t, s.repo, 1000)

	hashes, err := s.repo.FindUnusedContents(context.Background(), 1_000_000)
	if err != nil {
		t.Fatalf("find: %v", err)
	}
	if !slices.Contains(hashes, unused) {
		t.Error("the unused content is missing")
	}
	if slices.Contains(hashes, used) {
		t.Error("a used content must not be in the list")
	}
}

// Uploads, deletes and cleanups of the same content all run at once.
// Every upload that succeeds must be complete, whatever the cleanup does.
func TestCleanUpWhileUploading(t *testing.T) {
	s := newTestService(t)
	text := uniqueText(t)
	s.removeLater(t, hashOf(text))
	ctx := context.Background()

	stop := make(chan struct{})
	var cleaner sync.WaitGroup
	cleaner.Go(func() {
		for {
			select {
			case <-stop:
				return
			default:
				if err := s.CleanUp(ctx); err != nil {
					t.Errorf("clean up: %v", err)
				}
			}
		}
	})

	var users sync.WaitGroup
	for range 4 {
		users.Go(func() {
			for range 10 {
				file, err := s.Upload(ctx, "cat.png", "text/plain", int64(len(text)), strings.NewReader(text))
				if err != nil {
					t.Errorf("upload: %v", err)
					return
				}
				_, body, err := s.Download(ctx, file.GetID())
				if err != nil {
					t.Errorf("download right after the upload: %v", err)
					return
				}
				body.Close()
				if _, err := s.Delete(ctx, file.GetID()); err != nil {
					t.Errorf("delete: %v", err)
					return
				}
			}
		})
	}
	users.Wait()
	close(stop)
	cleaner.Wait()
}

func TestRunCleanupStops(t *testing.T) {
	s := newTestService(t)
	file := s.upload(t, "cat.png", uniqueText(t))
	s.mustDelete(t, file)

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		s.RunCleanup(ctx, 10*time.Millisecond)
		close(done)
	}()

	deadline := time.Now().Add(5 * time.Second)
	for countContents(t, s.db, file.GetHash()) != 0 {
		if time.Now().After(deadline) {
			t.Fatal("the job did not clean up")
		}
		time.Sleep(10 * time.Millisecond)
	}

	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("the job did not stop")
	}
}
