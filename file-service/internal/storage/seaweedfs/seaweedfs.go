package seaweedfs

import (
	"context"
	"fmt"
	"io"
	"net/http"

	storage "github.com/FerasHamam/hybrid-file-storage/file-service/internal/storage/interfaces"
)

type Seaweedfs struct {
	baseURL string
	client  *http.Client
}

var _ storage.Storage = (*Seaweedfs)(nil) // Ensure Seaweedfs implements the Storage interface

// Constructor for Seaweedfs storage
func NewSeaweedfs(baseURL string, client *http.Client) *Seaweedfs {
	return &Seaweedfs{
		baseURL: baseURL,
		client:  client,
	}
}

// API methods for Seaweedfs storage (Get, Put, Delete)
func (s *Seaweedfs) Get(ctx context.Context, id string) (io.ReadCloser, error) {
	url := s.baseURL + "/file/" + id
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", storage.ErrFailedToCreateRequest, err)
	}
	resp, err := s.client.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, fmt.Errorf("get file: %w", ctx.Err())
		}
		return nil, fmt.Errorf("%w: %w", storage.ErrStorageUnavailable, err)
	}
	if resp.StatusCode != http.StatusOK {
		if resp.StatusCode == http.StatusNotFound {
			resp.Body.Close()
			return nil, fmt.Errorf("%w", storage.ErrNotFound)
		}
		resp.Body.Close()
		return nil, fmt.Errorf("%w: %d", storage.ErrFailedToGetFile, resp.StatusCode)
	}
	return resp.Body, nil
}

func (s *Seaweedfs) Put(ctx context.Context, id string, r io.Reader, size int64) error {
	url := s.baseURL + "/file/" + id
	req, err := http.NewRequestWithContext(ctx, http.MethodPut, url, r)
	if err != nil {
		return fmt.Errorf("%w: %w", storage.ErrFailedToCreateRequest, err)
	}
	req.ContentLength = size
	resp, err := s.client.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return fmt.Errorf("put file: %w", ctx.Err())
		}
		return fmt.Errorf("%w: %w", storage.ErrStorageUnavailable, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusCreated {
		return fmt.Errorf("%w: %d", storage.ErrFailedToPutFile, resp.StatusCode)
	}
	return nil
}

func (s *Seaweedfs) Delete(ctx context.Context, id string) error {
	url := s.baseURL + "/file/" + id
	req, err := http.NewRequestWithContext(ctx, http.MethodDelete, url, nil)
	if err != nil {
		return fmt.Errorf("%w: %w", storage.ErrFailedToCreateRequest, err)
	}
	resp, err := s.client.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return fmt.Errorf("delete file: %w", ctx.Err())
		}
		return fmt.Errorf("%w: %w", storage.ErrStorageUnavailable, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusNoContent {
		if resp.StatusCode == http.StatusNotFound {
			return fmt.Errorf("%w", storage.ErrNotFound)
		}
		return fmt.Errorf("%w: %d", storage.ErrFailedToDeleteFile, resp.StatusCode)
	}
	return nil
}
