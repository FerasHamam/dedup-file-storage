package files

import (
	"context"
	"errors"
	"fmt"
	"io"

	storage "github.com/FerasHamam/dedup-file-storage/file-service/internal/storage"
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
	osFile, hash, size, err := spool(content)
	if err != nil {
		return nil, fmt.Errorf("(File Service) Upload -> %w", err)
	}
	defer removeTemp(osFile)

	// the cleanup job takes the same lock, so it can't remove the bytes while we rely on them
	var createdFile *File
	err = s.repo.WithContentLock(ctx, hash, func() error {
		stored, err := s.repo.ContentInUse(ctx, hash)
		if err != nil {
			return err
		}
		if !stored {
			if err := s.store.Put(ctx, hash, osFile, size); err != nil {
				return err
			}
			if err := s.repo.InsertContent(ctx, hash, size); err != nil {
				return err
			}
		}
		createdFile, err = s.repo.InsertFile(ctx, NewFile(name, hash, contentType, size, SEAWEEDFS))
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("(File Service) Upload -> %w", err)
	}

	return createdFile, nil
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

	return deletedFile, nil
}

func (s *Service) Download(ctx context.Context, fileId string) (*File, io.ReadCloser, error) {
	file, err := s.GetInfo(ctx, fileId)
	if err != nil {
		return nil, nil, fmt.Errorf("(File Service)  Download -> %w", err)
	}

	reader, err := s.store.Get(ctx, file.GetHash())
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
