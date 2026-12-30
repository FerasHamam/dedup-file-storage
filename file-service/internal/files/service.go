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

func (s *Service) checkIfFileIsReady(status Status, fileId string) error {
	switch status {
	case DELETED:
		return fmt.Errorf("%w: id %s", ErrFileNotFound, fileId)
	case FAILED:
		return fmt.Errorf("%w: id %s", ErrFileFailed, fileId)
	case IN_PROGRESS:
		return fmt.Errorf("%w: id %s", ErrFileNotReady, fileId)
	default:
		return nil
	}
}

func (s *Service) Upload(ctx context.Context, name string, contentType string, size int64, content io.Reader) (*File, error) {
	file := NewFile(name, contentType, size, SEAWEEDFS)
	createdFile, err := s.repo.InsertFile(ctx, file)
	if err != nil {
		return nil, fmt.Errorf("(File Service) Upload -> %w", err)
	}

	if err = s.store.Put(ctx, createdFile.GetID(), content, createdFile.GetSize()); err != nil {
		cleanupCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		if _, updateErr := s.repo.UpdateFileStatus(cleanupCtx, createdFile, FAILED); updateErr != nil {
			log.Printf("(File Service) -> Upload -> Failed to mark file %s as failed status: %v", createdFile.GetID(), updateErr)
		}
		return nil, fmt.Errorf("(File Service) Upload -> %w", err)
	}

	doneFile, err := s.repo.UpdateFileStatus(ctx, createdFile, DONE)
	if err != nil {
		return nil, fmt.Errorf("(File Service) Upload -> Mark file as done -> %w", err)
	}
	return doneFile, nil
}

func (s *Service) Delete(ctx context.Context, fileId string) (*File, error) {
	// Get the file
	file, err := s.GetInfo(ctx, fileId)
	if err != nil {
		return nil, fmt.Errorf("(File Service) Delete -> %w", err)
	}

	// Update its status
	deletedFile, err := s.repo.UpdateFileStatus(ctx, file, DELETED)
	if err != nil {
		return nil, fmt.Errorf("(File Service) Delete -> %w", err)
	}

	if err = s.store.Delete(ctx, deletedFile.GetID()); err != nil {
		cleanupCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), time.Second*5)
		defer cancel()
		if _, err := s.repo.UpdateFileStatus(cleanupCtx, file, FAILED); err != nil {
			log.Printf("Cleanup failed for file id: %v", file.GetID())
		}
		return nil, fmt.Errorf("(File Service) Delete -> %w", err)
	}
	return deletedFile, nil
}

func (s *Service) Download(ctx context.Context, fileId string) (*File, io.ReadCloser, error) {
	file, err := s.GetInfo(ctx, fileId)
	if err != nil {
		return nil, nil, fmt.Errorf("(File Service)  Download -> %w", err)
	}

	reader, err := s.store.Get(ctx, file.GetID())
	if err != nil {
		return nil, nil, fmt.Errorf("(File Service)  Download -> %w", err)
	}

	return file, reader, nil
}

func (s *Service) GetInfo(ctx context.Context, fileId string) (*File, error) {
	file, err := s.repo.GetFileByID(ctx, fileId)
	if err != nil {
		return nil, fmt.Errorf("(File Service) GetInfo -> %w", err)
	}

	if err = s.checkIfFileIsReady(file.GetStatus(), fileId); err != nil {
		return nil, fmt.Errorf("(File Service) GetInfo -> %w", err)
	}

	return file, nil
}
