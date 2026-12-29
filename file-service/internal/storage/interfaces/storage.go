package storage

import (
	"context"
	"errors"
	"io"
)

var ErrNotFound = errors.New("file not found")
var ErrStorageUnavailable = errors.New("storage service unavailable")
var ErrFailedToCreateRequest = errors.New("failed to create request")
var ErrFailedToGetFile = errors.New("failed to get file")
var ErrFailedToPutFile = errors.New("failed to put file")
var ErrFailedToDeleteFile = errors.New("failed to delete file")

type Storage interface {
	Get(ctx context.Context, id string) (io.ReadCloser, error)
	Put(ctx context.Context, id string, r io.Reader, size int64) error
	Delete(ctx context.Context, id string) error
}
