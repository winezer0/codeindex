//go:build !windows

package filelock

import (
	"errors"
	"os"
	"syscall"
)

// lockFile obtains a non-blocking Unix advisory lock.
func lockFile(file *os.File) error {
	err := syscall.Flock(int(file.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
	if errors.Is(err, syscall.EWOULDBLOCK) || errors.Is(err, syscall.EAGAIN) {
		return errors.Join(ErrBusy, err)
	}
	return err
}

// unlockFile releases the Unix advisory lock.
func unlockFile(file *os.File) error {
	return syscall.Flock(int(file.Fd()), syscall.LOCK_UN)
}
