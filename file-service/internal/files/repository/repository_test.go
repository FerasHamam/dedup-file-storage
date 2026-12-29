package repository

import (
	"context"
	"database/sql"
	"os"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"

	"github.com/FerasHamam/hybrid-file-storage/file-service/internal/files/model"
)

func TestRepository(t *testing.T) {
	db, err := sql.Open("pgx", os.Getenv("DATABASE_URL"))
	if err != nil {
		t.Fatalf("open database: %v", err)
	}

	ctx := context.Background()
	repo := NewRepository(db)

	// CREATE
	created, err := repo.CreateFile(ctx, model.NewFile("cat.png", "image/png", 1000, model.SEAWEEDFS))
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	t.Logf("new id: %s", created.GetID())

	// SELECT
	retrieved, err := repo.GetFileByID(ctx, created.GetID())
	if err != nil {
		t.Fatalf("Select(GetFileByID): %v", err)
	}
	if retrieved.GetID() != created.GetID() {
		t.Fatalf("Mismatch between createrd and selected IDs")
	}

	if retrieved.GetName() != created.GetName() {
		t.Fatalf("Mismatch between createrd and selected Names")
	}

	// UPDATE
	updated, err := repo.UpdateFileStatus(ctx, retrieved, model.DONE)
	if err != nil {
		t.Fatalf("Update: %v", err)
	}
	if updated.GetStatus() != model.DONE {
		t.Fatalf("returned file has status %s, want DONE", updated.GetStatus())
	}

	retrieved_after_update, err := repo.GetFileByID(ctx, retrieved.GetID())
	if err != nil {
		t.Fatalf("2: Select(GetFileByID): %v", err)
	}
	if retrieved_after_update.GetStatus() != model.DONE {
		t.Fatalf("File did not get updated!")
	}

	t.Cleanup(func() {
		db.ExecContext(ctx, "DELETE FROM file WHERE id = $1", created.GetID())
		db.Close()
	})

}
