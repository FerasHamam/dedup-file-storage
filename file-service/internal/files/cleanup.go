package files

import (
	"context"
	"errors"
	"fmt"
	"log"
	"time"

	"github.com/FerasHamam/dedup-file-storage/file-service/internal/storage"
)

// one run removes at most this many contents, so that it never takes too long
const cleanupLimit = 100

// the longest time that one content may take. It's a variable, so that a test can shorten it.
var contentTimeout = 30 * time.Second

// RunCleanup calls CleanUp again and again, until ctx is cancelled.
func (s *Service) RunCleanup(ctx context.Context, every time.Duration) {
	ticker := time.NewTicker(every)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done(): // the service is stopping
			return
		case <-ticker.C: // the time is over
			if err := s.CleanUp(ctx); err != nil {
				log.Printf("clean up: %v", err)
			}
		}
	}
}

// CleanUp removes the files that users have deleted, and the contents that no file uses any more.
func (s *Service) CleanUp(ctx context.Context) error {
	files, err := s.repo.RemoveDeletedFiles(ctx)
	if err != nil {
		return err
	}
	hashes, err := s.repo.FindUnusedContents(ctx, cleanupLimit)
	if err != nil {
		return err
	}

	contents := 0
	var errs []error
	for _, hash := range hashes {
		contentCtx, cancel := context.WithTimeout(ctx, contentTimeout)
		removed, err := s.removeUnusedContent(contentCtx, hash)
		cancel() // not defer, because that would wait until the whole loop is finished
		if err != nil {
			errs = append(errs, fmt.Errorf("content %s: %w", hash, err))
			if errors.Is(err, storage.ErrStorageUnavailable) {
				break // the storage is down, so the others would fail too
			}
			continue // one problem must not stop the others
		}
		if removed {
			contents++
		}
	}
	if files > 0 || contents > 0 {
		log.Printf("clean up: removed %d files and %d contents", files, contents)
	}
	return errors.Join(errs...)
}

// removeUnusedContent removes the row first and the bytes second. If we crash in between,
// some bytes are left over. The other way round, a row would point to bytes that are gone.
func (s *Service) removeUnusedContent(ctx context.Context, hash string) (bool, error) {
	removed := false
	err := s.repo.WithContentLock(ctx, hash, func() error {
		size, unused, err := s.repo.DeleteUnusedContent(ctx, hash)
		if err != nil {
			return err
		}
		if !unused {
			return nil // someone has uploaded it again in the meantime
		}

		err = s.store.Delete(ctx, hash)
		if err != nil && !errors.Is(err, storage.ErrNotFound) {
			if errors.Is(err, context.DeadlineExceeded) {
				err = fmt.Errorf("%w: %w", storage.ErrStorageUnavailable, err)
			}
			// put the row back, so that the next run tries again. The bytes may be gone or not,
			// and Upload knows that: it only trusts a content that a file points to
			restoreCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
			defer cancel()
			return errors.Join(err, s.repo.InsertContent(restoreCtx, hash, size))
		}
		removed = true
		return nil
	})
	return removed, err
}
