package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/FerasHamam/hybrid-file-storage/file-service/internal/files/model"
)

type Repository struct {
	db *sql.DB
}

var ErrFileNotFound = errors.New("file not found")
var ErrFailedToCreateFile = errors.New("failed to create file")
var ErrFailedToUpdateFile = errors.New("failed to update file")

func NewRepository(db *sql.DB) *Repository {
	return &Repository{db: db}
}

func (r *Repository) GetFileByID(ctx context.Context, id string) (*model.File, error) {
	var query = `SELECT ID, NAME, SIZE, CONTENT_TYPE, CREATED_AT, UPDATED_AT, STORAGE_TYPE, STATUS FROM FILE WHERE ID = $1`
	var (
		fileID      string
		name        string
		size        int64
		contentType string
		createdAt   string
		updatedAt   string
		storageType model.StorageType
		status      model.Status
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
		return nil, err
	}
	file := model.RestoreFile(fileID, name, size, contentType, createdAt, updatedAt, storageType, status)
	return file, nil
}

func (r *Repository) CreateFile(ctx context.Context, file *model.File) (*model.File, error) {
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
		return nil, fmt.Errorf("%w : %w", ErrFailedToCreateFile, err)
	}
	createdFile := model.RestoreFile(id, file.GetName(), file.GetSize(),
		file.GetContentType(), createdAt, updatedAt,
		file.GetStorageType(), file.GetStatus())
	return createdFile, nil
}

func (r *Repository) UpdateFileStatus(ctx context.Context, file *model.File, status model.Status) (*model.File, error) {
	var query = `UPDATE FILE SET STATUS = $1, UPDATED_AT = now() WHERE ID = $2 RETURNING UPDATED_AT`

	var updatedAt string
	err := r.db.QueryRowContext(ctx, query, status, file.GetID()).Scan(&updatedAt)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, fmt.Errorf("%w: id %s", ErrFileNotFound, file.GetID())
		}
		return nil, fmt.Errorf("%w : %w", ErrFailedToUpdateFile, err)
	}
	updatedFile := model.RestoreFile(file.GetID(), file.GetName(), file.GetSize(),
		file.GetContentType(), file.GetCreatedAt(), updatedAt,
		file.GetStorageType(), status)
	return updatedFile, nil
}
