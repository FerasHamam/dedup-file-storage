package files

import (
	"context"
	"fmt"
)

// ContentExists reports whether the bytes with this hash are already stored.
func (r *Repository) ContentExists(ctx context.Context, hash string) (bool, error) {
	var exists bool
	var query string = "SELECT EXISTS (SELECT 1 FROM CONTENT WHERE HASH = $1)"
	if err := r.db.QueryRowContext(ctx, query, hash).Scan(&exists); err != nil {
		return false, fmt.Errorf("check content: %w", err)
	}
	return exists, nil
}

// InsertContent records stored bytes. It does nothing if they're already recorded.
func (r *Repository) InsertContent(ctx context.Context, hash string, size int64) error {
	var query string = "INSERT INTO CONTENT(HASH, SIZE) VALUES ($1, $2) ON CONFLICT (HASH) DO NOTHING"
	if _, err := r.db.ExecContext(ctx, query, hash, size); err != nil {
		return fmt.Errorf("Repository -> Content -> %w", err)
	}
	return nil
}
