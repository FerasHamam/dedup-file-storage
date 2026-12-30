package files

import (
	"context"
	"errors"
	"testing"
)

// insertTestContent adds a content to point to, and removes it when the test ends.
func insertTestContent(t *testing.T, repo *Repository, size int64) string {
	t.Helper()
	hash := uniqueText(t)
	if err := repo.InsertContent(context.Background(), hash, size); err != nil {
		t.Fatalf("insert content: %v", err)
	}
	t.Cleanup(func() { removeContent(t, repo.db, hash) })
	return hash
}

func TestInsertAndGetFile(t *testing.T) {
	ctx := context.Background()
	repo := NewRepository(newTestDB(t))
	hash := insertTestContent(t, repo, 1000)

	created, err := repo.InsertFile(ctx, NewFile("cat.png", hash, "image/png", 1000, SEAWEEDFS))
	if err != nil {
		t.Fatalf("insert: %v", err)
	}
	if created.GetID() == "" {
		t.Fatal("the new file has no id")
	}

	got, err := repo.GetFileByID(ctx, created.GetID())
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	// * compares the whole structs, so every field must be the same
	if *got != *created {
		t.Fatalf("got  %+v\nwant %+v", *got, *created)
	}
	if got.GetName() != "cat.png" || got.GetHash() != hash || got.GetContentType() != "image/png" ||
		got.GetSize() != 1000 || got.GetStorageType() != SEAWEEDFS || got.GetStatus() != DONE {
		t.Fatalf("wrong values: %+v", *got)
	}
}

func TestInsertFileWithoutContent(t *testing.T) {
	repo := NewRepository(newTestDB(t))

	_, err := repo.InsertFile(context.Background(), NewFile("cat.png", uniqueText(t), "image/png", 1000, SEAWEEDFS))
	if !errors.Is(err, ErrFailedToInsertFile) {
		t.Fatalf("got %v, want ErrFailedToInsertFile", err)
	}
}

func TestGetFileByIDNotFound(t *testing.T) {
	repo := NewRepository(newTestDB(t))

	tests := map[string]string{
		"unknown id": unknownID,
		"not a uuid": "abc",
		"empty id":   "",
	}
	for name, id := range tests {
		t.Run(name, func(t *testing.T) {
			if _, err := repo.GetFileByID(context.Background(), id); !errors.Is(err, ErrFileNotFound) {
				t.Fatalf("got %v, want ErrFileNotFound", err)
			}
		})
	}
}

func TestUpdateFileStatus(t *testing.T) {
	ctx := context.Background()
	repo := NewRepository(newTestDB(t))
	hash := insertTestContent(t, repo, 1000)
	created, err := repo.InsertFile(ctx, NewFile("cat.png", hash, "image/png", 1000, SEAWEEDFS))
	if err != nil {
		t.Fatalf("insert: %v", err)
	}

	updated, err := repo.UpdateFileStatus(ctx, created, DELETED)
	if err != nil {
		t.Fatalf("update: %v", err)
	}
	if updated.GetStatus() != DELETED {
		t.Fatalf("returned status is %s, want DELETED", updated.GetStatus())
	}
	if updated.GetUpdatedAt() == created.GetUpdatedAt() {
		t.Fatal("UPDATED_AT did not change")
	}

	saved, err := repo.GetFileByID(ctx, created.GetID())
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if *saved != *updated {
		t.Fatalf("saved    %+v\nreturned %+v", *saved, *updated)
	}
}

func TestUpdateFileStatusNotFound(t *testing.T) {
	repo := NewRepository(newTestDB(t))
	unknown := RestoreFile(unknownID, "hash", "cat.png", 1000, "image/png", "", "", SEAWEEDFS, DONE)

	if _, err := repo.UpdateFileStatus(context.Background(), unknown, DELETED); !errors.Is(err, ErrFileNotFound) {
		t.Fatalf("got %v, want ErrFileNotFound", err)
	}
}

func TestContentInUse(t *testing.T) {
	ctx := context.Background()
	repo := NewRepository(newTestDB(t))
	hash := insertTestContent(t, repo, 1000)

	check := func(when string, want bool) {
		t.Helper()
		got, err := repo.ContentInUse(ctx, hash)
		if err != nil {
			t.Fatalf("%s: %v", when, err)
		}
		if got != want {
			t.Fatalf("%s: got %v, want %v", when, got, want)
		}
	}

	check("without a file", false)
	file, err := repo.InsertFile(ctx, NewFile("cat.png", hash, "image/png", 1000, SEAWEEDFS))
	if err != nil {
		t.Fatalf("insert file: %v", err)
	}
	check("with a file", true)
	// the cleanup job hasn't removed this row yet, so the bytes are still there
	if _, err := repo.UpdateFileStatus(ctx, file, DELETED); err != nil {
		t.Fatalf("update: %v", err)
	}
	check("with a file that is marked as deleted", true)
}

func TestInsertContentTwice(t *testing.T) {
	repo := NewRepository(newTestDB(t))
	hash := insertTestContent(t, repo, 1000)

	// the same content again is not an error, and doesn't add a second row
	if err := repo.InsertContent(context.Background(), hash, 1000); err != nil {
		t.Fatalf("second insert: %v", err)
	}
	if count := countContents(t, repo.db, hash); count != 1 {
		t.Fatalf("got %d rows, want 1", count)
	}
}
