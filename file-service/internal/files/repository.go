package files

import (
	"database/sql"
	"errors"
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
