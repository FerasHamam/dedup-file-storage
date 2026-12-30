package files

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5/pgconn"
)

type Repository struct {
	db *sql.DB
}

var ErrFileNotFound = errors.New("file not found")
var ErrFailedToInsertFile = errors.New("failed to create file")
var ErrFailedToUpdateFile = errors.New("failed to update file")

func NewRepository(db *sql.DB) *Repository {
	return &Repository{db: db}
}

func (r *Repository) GetFileByID(ctx context.Context, id string) (*File, error) {
	var query = `SELECT ID, NAME, SIZE, CONTENT_TYPE, CREATED_AT, UPDATED_AT, STORAGE_TYPE, STATUS FROM FILE WHERE ID = $1`
	var (
		fileID      string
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
	file := RestoreFile(fileID, name, size, contentType, createdAt, updatedAt, storageType, status)
	return file, nil
}

func (r *Repository) InsertFile(ctx context.Context, file *File) (*File, error) {
	var query = `INSERT INTO FILE (NAME, SIZE, CONTENT_TYPE, STORAGE_TYPE) VALUES ($1, $2, $3, $4) RETURNING ID, CREATED_AT, UPDATED_AT`

	var (
		id        string
		createdAt string
		updatedAt string
	)
	err := r.db.QueryRowContext(ctx, query,
		file.GetName(), file.GetSize(),
		file.GetContentType(), file.GetStorageType()).Scan(&id, &createdAt, &updatedAt)
	if err != nil {
		return nil, fmt.Errorf("%w : %w", ErrFailedToInsertFile, err)
	}
	createdFile := RestoreFile(id, file.GetName(), file.GetSize(),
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
	updatedFile := RestoreFile(file.GetID(), file.GetName(), file.GetSize(),
		file.GetContentType(), file.GetCreatedAt(), updatedAt,
		file.GetStorageType(), status)
	return updatedFile, nil
}
