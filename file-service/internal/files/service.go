package files

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"time"

	storage "github.com/FerasHamam/hybrid-file-storage/file-service/internal/storage"
)

type Service struct {
	repo  *Repository
	store storage.Storage
}

var ErrFileNotReady = errors.New("file is not ready")
var ErrFileFailed = errors.New("file has a FAILED status")

func NewService(repo *Repository, store storage.Storage) *Service {
	return &Service{repo: repo, store: store}
}

func (s *Service) Upload(ctx context.Context, name string, contentType string, size int64, content io.Reader) (*File, error) {
	file := NewFile(name, contentType, size, SEAWEEDFS)
	createdFile, err := s.repo.InsertFile(ctx, file)
	if err != nil {
		return nil, fmt.Errorf("create file: %w", err)
	}

	if err = s.store.Put(ctx, createdFile.GetID(), content, createdFile.GetSize()); err != nil {
		cleanupCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		if _, updateErr := s.repo.UpdateFileStatus(cleanupCtx, createdFile, FAILED); updateErr != nil {
			log.Printf("Failed to mark file %s as failed status: %v", createdFile.GetID(), updateErr)
		}
		return nil, fmt.Errorf("store file: %w", err)
	}

	doneFile, err := s.repo.UpdateFileStatus(ctx, createdFile, DONE)
	if err != nil {
		return nil, fmt.Errorf("mark file as done: %w", err)
	}
	return doneFile, nil
}

func (s *Service) Delete(ctx context.Context, fileId string) (*File, error) {
	// Get the file
	file, err := s.repo.GetFileByID(ctx, fileId)
	if err != nil {
		return nil, fmt.Errorf("Service Delete(GetFileByID): %w", err)
	}

	switch file.GetStatus() {
	case DELETED:
		return nil, fmt.Errorf("%w: id %s", ErrFileNotFound, fileId)
	case FAILED:
		return nil, fmt.Errorf("%w: id %s", ErrFileFailed, fileId)
	case IN_PROGRESS:
		return nil, fmt.Errorf("%w: id %s", ErrFileNotReady, fileId)
	}

	// Update its status
	deletedFile, err := s.repo.UpdateFileStatus(ctx, file, DELETED)
	if err != nil {
		return nil, fmt.Errorf("Service Delete(UpdateFileStatus): %w", err)
	}

	if err = s.store.Delete(ctx, deletedFile.GetID()); err != nil {
		cleanupCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), time.Second*5)
		defer cancel()
		if _, err := s.repo.UpdateFileStatus(cleanupCtx, file, FAILED); err != nil {
			log.Printf("Cleanup failed for file id: %v", file.GetID())
		}
		return nil, fmt.Errorf("Service Delete(Store Delete): %w", err)
	}
	return deletedFile, nil
}
