package files

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"
	"sync"
	"testing"
	"testing/iotest"

	"github.com/FerasHamam/dedup-file-storage/file-service/internal/storage"
)

func TestUpload(t *testing.T) {
	s := newTestService(t)
	text := uniqueText(t)

	file := s.upload(t, "hello.txt", text)

	if file.GetStatus() != DONE {
		t.Fatalf("status is %s, want DONE", file.GetStatus())
	}
	if file.GetName() != "hello.txt" || file.GetContentType() != "text/plain" || file.GetSize() != int64(len(text)) {
		t.Fatalf("wrong values: %+v", *file)
	}

	info, err := s.GetInfo(context.Background(), file.GetID())
	if err != nil {
		t.Fatalf("info: %v", err)
	}
	if *info != *file {
		t.Fatalf("info %+v\nwant %+v", *info, *file)
	}
	if got := s.download(t, file.GetID()); got != text {
		t.Fatalf("got %q, want %q", got, text)
	}
}

func TestUploadSameContentTwice(t *testing.T) {
	s := newTestService(t)
	text := uniqueText(t)

	cat := s.upload(t, "cat.png", text)
	dog := s.upload(t, "dog.png", text)

	if cat.GetID() == dog.GetID() {
		t.Fatal("two uploads must have two ids")
	}
	if cat.GetHash() != dog.GetHash() {
		t.Fatalf("same content, different hashes: %s and %s", cat.GetHash(), dog.GetHash())
	}
	if puts := s.store.puts.Load(); puts != 1 {
		t.Fatalf("the bytes were stored %d times, want 1", puts)
	}
	if count := countContents(t, s.db, cat.GetHash()); count != 1 {
		t.Fatalf("got %d contents, want 1", count)
	}

	// deleting one file must not damage the other
	if _, err := s.Delete(context.Background(), cat.GetID()); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if got := s.download(t, dog.GetID()); got != text {
		t.Fatalf("got %q, want %q", got, text)
	}
}

func TestUploadDifferentContent(t *testing.T) {
	s := newTestService(t)
	text1, text2 := uniqueText(t), uniqueText(t)

	// the same name on purpose: only the content counts
	file1 := s.upload(t, "same.txt", text1)
	file2 := s.upload(t, "same.txt", text2)

	if file1.GetHash() == file2.GetHash() {
		t.Fatal("different contents must have different hashes")
	}
	if got := s.download(t, file1.GetID()); got != text1 {
		t.Fatalf("first file: got %q, want %q", got, text1)
	}
	if got := s.download(t, file2.GetID()); got != text2 {
		t.Fatalf("second file: got %q, want %q", got, text2)
	}
}

func TestUploadSameContentAtTheSameTime(t *testing.T) {
	const uploads = 10
	s := newTestService(t)
	text := uniqueText(t)
	s.removeLater(t, hashOf(text))

	files := make([]*File, uploads)
	errs := make([]error, uploads)
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i := range uploads {
		wg.Go(func() {
			<-start // wait, so that all of them begin together
			files[i], errs[i] = s.Upload(context.Background(), "cat.png", "text/plain", int64(len(text)), strings.NewReader(text))
		})
	}
	close(start)
	wg.Wait()

	for i, err := range errs {
		if err != nil {
			t.Fatalf("upload %d: %v", i, err)
		}
	}
	// the first one stores the bytes, and the others wait for it and then find them
	if puts := s.store.puts.Load(); puts != 1 {
		t.Fatalf("the bytes were stored %d times, want 1", puts)
	}
	if count := countContents(t, s.db, hashOf(text)); count != 1 {
		t.Fatalf("got %d contents, want 1", count)
	}
	for _, file := range files {
		if got := s.download(t, file.GetID()); got != text {
			t.Fatalf("got %q, want %q", got, text)
		}
	}
}

func TestUploadWhenStorageFails(t *testing.T) {
	s := newTestService(t)
	text := uniqueText(t)
	s.store.putErr = storage.ErrStorageUnavailable

	_, err := s.Upload(context.Background(), "cat.png", "text/plain", int64(len(text)), strings.NewReader(text))
	if !errors.Is(err, storage.ErrStorageUnavailable) {
		t.Fatalf("got %v, want ErrStorageUnavailable", err)
	}
	// a content row would say that the bytes are there, and they aren't
	if count := countContents(t, s.db, hashOf(text)); count != 0 {
		t.Fatalf("got %d contents, want 0", count)
	}

	// when the storage is back, the same upload works
	s.store.putErr = nil
	file := s.upload(t, "cat.png", text)
	if got := s.download(t, file.GetID()); got != text {
		t.Fatalf("got %q, want %q", got, text)
	}
}

func TestUploadWhenClientDisconnects(t *testing.T) {
	s := newTestService(t)
	broken := errors.New("connection lost")

	_, err := s.Upload(context.Background(), "cat.png", "text/plain", 100, iotest.ErrReader(broken))
	if !errors.Is(err, broken) {
		t.Fatalf("got %v, want %v", err, broken)
	}
	if puts := s.store.puts.Load(); puts != 0 {
		t.Fatalf("the storage was called %d times, want 0", puts)
	}
}

func TestDelete(t *testing.T) {
	ctx := context.Background()
	s := newTestService(t)
	file := s.upload(t, "hello.txt", uniqueText(t))

	deleted, err := s.Delete(ctx, file.GetID())
	if err != nil {
		t.Fatalf("delete: %v", err)
	}
	if deleted.GetStatus() != DELETED {
		t.Fatalf("status is %s, want DELETED", deleted.GetStatus())
	}

	if _, err := s.GetInfo(ctx, file.GetID()); !errors.Is(err, ErrFileNotFound) {
		t.Fatalf("info after delete: got %v, want ErrFileNotFound", err)
	}
	if _, _, err := s.Download(ctx, file.GetID()); !errors.Is(err, ErrFileNotFound) {
		t.Fatalf("download after delete: got %v, want ErrFileNotFound", err)
	}
	if _, err := s.Delete(ctx, file.GetID()); !errors.Is(err, ErrFileNotFound) {
		t.Fatalf("second delete: got %v, want ErrFileNotFound", err)
	}
}

func TestUploadAgainAfterDelete(t *testing.T) {
	s := newTestService(t)
	text := uniqueText(t)
	first := s.upload(t, "cat.png", text)
	if _, err := s.Delete(context.Background(), first.GetID()); err != nil {
		t.Fatalf("delete: %v", err)
	}

	second := s.upload(t, "cat.png", text)
	if got := s.download(t, second.GetID()); got != text {
		t.Fatalf("got %q, want %q", got, text)
	}
}

func TestFileThatIsNotReady(t *testing.T) {
	ctx := context.Background()
	s := newTestService(t)

	tests := map[Status]error{
		IN_PROGRESS: ErrFileNotReady,
		FAILED:      ErrFileFailed,
	}
	for status, want := range tests {
		t.Run(string(status), func(t *testing.T) {
			file := s.upload(t, "cat.png", uniqueText(t))
			if _, err := s.repo.UpdateFileStatus(ctx, file, status); err != nil {
				t.Fatalf("update: %v", err)
			}
			if _, _, err := s.Download(ctx, file.GetID()); !errors.Is(err, want) {
				t.Fatalf("download: got %v, want %v", err, want)
			}
			if _, err := s.Delete(ctx, file.GetID()); !errors.Is(err, want) {
				t.Fatalf("delete: got %v, want %v", err, want)
			}
		})
	}
}

// hashOf calculates the hash without spool, to check spool's work.
func hashOf(text string) string {
	sum := sha256.Sum256([]byte(text))
	return hex.EncodeToString(sum[:])
}
