package graph_sqlite

import (
	"context"
	"errors"
	"path/filepath"
	"time"

	"github.com/winezer0/codeindex/pkg/filelock"
)

const indexFileLockSuffix = ".publication.lock"

// WithIndexFileGuard coordinates archive mutations, file copies and publication across processes.
// The lock belongs to the pathname so it remains stable while SQLite artifacts are replaced.
func WithIndexFileGuard(ctx context.Context, path string, fn func() error) (err error) {
	if err := contextErr(ctx); err != nil {
		return err
	}
	absolute, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	lock, err := acquireIndexFileLock(ctx, absolute+indexFileLockSuffix)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, lock.Close()) }()
	return fn()
}

// acquireIndexFileLock waits briefly for another valid owner while respecting caller cancellation.
func acquireIndexFileLock(ctx context.Context, path string) (*filelock.Lock, error) {
	const waitLimit = 5 * time.Second
	const retry = 20 * time.Millisecond
	wait, cancel := context.WithTimeout(ctx, waitLimit)
	defer cancel()
	ticker := time.NewTicker(retry)
	defer ticker.Stop()
	for {
		if err := wait.Err(); err != nil {
			return nil, err
		}
		lock, err := filelock.Acquire(path)
		if !errors.Is(err, filelock.ErrBusy) {
			return lock, err
		}
		select {
		case <-wait.Done():
			return nil, errors.Join(wait.Err(), err)
		case <-ticker.C:
		}
	}
}
