// Package filelock coordinates writers with process-owned operating system locks.
package filelock

import (
	"errors"
	"fmt"
	"os"
	"sync"
)

const (
	openError    = "file lock: open: %w"
	acquireError = "file lock: acquire: %w"
	releaseError = "file lock: release: %w"
)

// ErrBusy identifies a lock already held by another owner.
var ErrBusy = errors.New("file lock is busy")

// Lock holds an exclusive lock until Close or process termination.
type Lock struct {
	file *os.File
	once sync.Once
	err  error
}

// Acquire obtains a non-blocking lock; the caller must create the parent directory.
// The lock file stays in place so waiting writers always coordinate on the same file.
func Acquire(path string) (*Lock, error) {
	file, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, fmt.Errorf(openError, err)
	}
	if err := lockFile(file); err != nil {
		return nil, fmt.Errorf(acquireError, errors.Join(err, file.Close()))
	}
	return &Lock{file: file}, nil
}

// Close releases the lock once, retaining any cleanup error for subsequent calls.
func (l *Lock) Close() error {
	if l == nil || l.file == nil {
		return nil
	}
	l.once.Do(func() {
		if err := errors.Join(unlockFile(l.file), l.file.Close()); err != nil {
			l.err = fmt.Errorf(releaseError, err)
		}
	})
	return l.err
}
