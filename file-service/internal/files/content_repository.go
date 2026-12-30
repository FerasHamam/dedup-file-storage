package files

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

// ContentInUse reports whether a file points to this content. Only then are its bytes sure to
// be there: a content without files may already be half removed by the cleanup job.
func (r *Repository) ContentInUse(ctx context.Context, hash string) (bool, error) {
	var inUse bool
	var query string = "SELECT EXISTS (SELECT 1 FROM FILE WHERE CONTENT_HASH = $1)"
	if err := r.db.QueryRowContext(ctx, query, hash).Scan(&inUse); err != nil {
		return false, fmt.Errorf("check content: %w", err)
	}
	return inUse, nil
}

// InsertContent records stored bytes. It does nothing if they're already recorded.
func (r *Repository) InsertContent(ctx context.Context, hash string, size int64) error {
	var query string = "INSERT INTO CONTENT(HASH, SIZE) VALUES ($1, $2) ON CONFLICT (HASH) DO NOTHING"
	if _, err := r.db.ExecContext(ctx, query, hash, size); err != nil {
		return fmt.Errorf("Repository -> Content -> %w", err)
	}
	return nil
}

// WithContentLock runs fn while no one else can work on the same content.
// Other contents aren't affected.
func (r *Repository) WithContentLock(ctx context.Context, hash string, fn func() error) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin content lock: %w", err)
	}
	// the lock belongs to the transaction, so ending it releases the lock
	defer tx.Rollback()

	// waits here if someone else has the lock for this hash
	if _, err := tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1, 0))", hash); err != nil {
		return fmt.Errorf("lock content: %w", err)
	}
	return fn()
}

func (r *Repository) FindUnusedContents(ctx context.Context, limit int) ([]string, error) {
	var query = `
	SELECT C.HASH FROM CONTENT C
	WHERE NOT EXISTS (SELECT 1 FROM FILE F WHERE F.CONTENT_HASH = C.HASH)
	ORDER BY C.CREATED_AT
	LIMIT $1
	`
	rows, err := r.db.QueryContext(ctx, query, limit)
	if err != nil {
		return nil, fmt.Errorf("find unused contents: %w", err)
	}
	defer rows.Close()

	var hashes []string
	for rows.Next() {
		var hash string
		if err := rows.Scan(&hash); err != nil {
			return nil, fmt.Errorf("find unused contents: %w", err)
		}
		hashes = append(hashes, hash)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("find unused contents: %w", err)
	}
	return hashes, nil
}

func (r *Repository) DeleteUnusedContent(ctx context.Context, hash string) (int64, bool, error) {
	var query = `
	DELETE FROM CONTENT C
	WHERE C.HASH = $1
	AND NOT EXISTS (SELECT 1 FROM FILE F WHERE F.CONTENT_HASH = C.HASH)
	RETURNING C.SIZE
	`
	var size int64
	err := r.db.QueryRowContext(ctx, query, hash).Scan(&size)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, fmt.Errorf("delete unused content: %w", err)
	}
	return size, true, nil
}
