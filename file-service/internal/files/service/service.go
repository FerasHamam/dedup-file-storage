package service

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"time"

	"github.com/FerasHamam/hybrid-file-storage/file-service/internal/files/model"
	"github.com/FerasHamam/hybrid-file-storage/file-service/internal/files/repository"
	storage "github.com/FerasHamam/hybrid-file-storage/file-service/internal/storage"
)

type Service struct {
	repo  *repository.Repository
	store storage.Storage
}

var ErrFileNotReady = errors.New("file is not ready")
var ErrFileFailed = errors.New("file has a FAILED status")

func NewService(repo *repository.Repository, store storage.Storage) *Service {
	return &Service{repo: repo, store: store}
}

func (s *Service) Upload(ctx context.Context, name string, contentType string, size int64, content io.Reader) (*model.File, error) {
	file := model.NewFile(name, contentType, size, model.SEAWEEDFS)
	createdFile, err := s.repo.CreateFile(ctx, file)
	if err != nil {
		return nil, fmt.Errorf("create file: %w", err)
	}

	if err = s.store.Put(ctx, createdFile.GetID(), content, createdFile.GetSize()); err != nil {
		cleanupCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		if _, updateErr := s.repo.UpdateFileStatus(cleanupCtx, createdFile, model.FAILED); updateErr != nil {
			log.Printf("Failed to mark file %s as failed status: %v", createdFile.GetID(), updateErr)
		}
		return nil, fmt.Errorf("store file: %w", err)
	}

	doneFile, err := s.repo.UpdateFileStatus(ctx, createdFile, model.DONE)
	if err != nil {
		return nil, fmt.Errorf("mark file as done: %w", err)
	}
	return doneFile, nil
}

func (s *Service) Delete(ctx context.Context, fileId string) (*model.File, error) {
	// Get the file
	file, err := s.repo.GetFileByID(ctx, fileId)
	if err != nil {
		return nil, fmt.Errorf("Service Delete(GetFileByID): %w", err)
	}

	switch file.GetStatus() {
	case model.DELETED:
		return nil, fmt.Errorf("%w: id %s", repository.ErrFileNotFound, fileId)
	case model.FAILED:
		return nil, fmt.Errorf("%w: id %s", ErrFileFailed, fileId)
	case model.IN_PROGRESS:
		return nil, fmt.Errorf("%w: id %s", ErrFileNotReady, fileId)
	}

	// Update its status
	deletedFile, err := s.repo.UpdateFileStatus(ctx, file, model.DELETED)
	if err != nil {
		return nil, fmt.Errorf("Service Delete(UpdateFileStatus): %w", err)
	}

	if err = s.store.Delete(ctx, deletedFile.GetID()); err != nil {
		cleanupCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), time.Second*5)
		defer cancel()
		if _, err := s.repo.UpdateFileStatus(cleanupCtx, file, model.FAILED); err != nil {
			log.Printf("Cleanup failed for file id: %v", file.GetID())
		}
		return nil, fmt.Errorf("Service Delete(Store Delete): %w", err)
	}
	return deletedFile, nil
}
