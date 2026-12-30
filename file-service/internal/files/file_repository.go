package files

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5/pgconn"
)

func (r *Repository) GetFileByID(ctx context.Context, id string) (*File, error) {
	var query = `
	SELECT 
	F.ID, F.CONTENT_HASH, F.NAME, 
	C.SIZE, F.CONTENT_TYPE, F.CREATED_AT, 
	F.UPDATED_AT, F.STORAGE_TYPE, F.STATUS 
	FROM FILE F, CONTENT C
	WHERE (
		ID = $1 AND
		F.CONTENT_HASH = C.HASH 
 	)
	`
	var (
		fileID      string
		hash        string
		name        string
		size        int64
		contentType string
		createdAt   string
		updatedAt   string
		storageType StorageType
		status      Status
	)
	err := r.db.QueryRowContext(ctx, query, id).Scan(
		&fileID,
		&hash,
		&name,
		&size,
		&contentType,
		&createdAt,
		&updatedAt,
		&storageType,
		&status,
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrFileNotFound
		}

		// 22P02: the id isn't a valid UUID, so no such file can exist
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "22P02" {
			return nil, ErrFileNotFound
		}
		return nil, err
	}
	file := RestoreFile(fileID, hash, name, size, contentType, createdAt, updatedAt, storageType, status)
	return file, nil
}

func (r *Repository) InsertFile(ctx context.Context, file *File) (*File, error) {
	var query = `INSERT INTO FILE (CONTENT_HASH, NAME, CONTENT_TYPE, STORAGE_TYPE, STATUS) VALUES ($1, $2, $3, $4, $5) RETURNING ID, CREATED_AT, UPDATED_AT`

	var (
		id        string
		createdAt string
		updatedAt string
	)
	err := r.db.QueryRowContext(ctx, query,
		file.GetHash(), file.GetName(), file.GetContentType(),
		file.GetStorageType(), file.GetStatus()).Scan(&id, &createdAt, &updatedAt)
	if err != nil {
		return nil, fmt.Errorf("%w : %w", ErrFailedToInsertFile, err)
	}
	createdFile := RestoreFile(id, file.GetHash(), file.GetName(), file.GetSize(),
		file.GetContentType(), createdAt, updatedAt,
		file.GetStorageType(), file.GetStatus())
	return createdFile, nil
}

func (r *Repository) UpdateFileStatus(ctx context.Context, file *File, status Status) (*File, error) {
	var query = `UPDATE FILE SET STATUS = $1, UPDATED_AT = now() WHERE ID = $2 RETURNING UPDATED_AT`

	var updatedAt string
	err := r.db.QueryRowContext(ctx, query, status, file.GetID()).Scan(&updatedAt)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, fmt.Errorf("%w: id %s", ErrFileNotFound, file.GetID())
		}
		return nil, fmt.Errorf("%w : %w", ErrFailedToUpdateFile, err)
	}
	updatedFile := RestoreFile(file.GetID(), file.GetHash(), file.GetName(), file.GetSize(),
		file.GetContentType(), file.GetCreatedAt(), updatedAt,
		file.GetStorageType(), status)
	return updatedFile, nil
}

// RemoveDeletedFiles removes the files that users have deleted, and returns how many.
func (r *Repository) RemoveDeletedFiles(ctx context.Context) (int64, error) {
	res, err := r.db.ExecContext(ctx, "DELETE FROM FILE WHERE STATUS = $1", DELETED)
	if err != nil {
		return 0, fmt.Errorf("remove deleted files: %w", err)
	}
	return res.RowsAffected()
}
