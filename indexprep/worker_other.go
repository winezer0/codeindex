//go:build !windows && !unix

package indexprep

import (
	"errors"
	"io"
)

type workerHandle struct {
	stdin  io.WriteCloser
	stdout io.ReadCloser
}

func startWorkerProcess(string, []string, WorkerOptions) (*workerHandle, error) {
	return nil, ErrWorkerProcessUnsupported
}

func (*workerHandle) wait() error                       { return errors.New("indexprep: unsupported worker") }
func (*workerHandle) terminate()                        {}
func (*workerHandle) hitMemoryLimit(WorkerOptions) bool { return false }
func (*workerHandle) peakCommitBytes() uint64           { return 0 }
func (*workerHandle) closePipes() error                 { return nil }
func (*workerHandle) close()                            {}

// cleanupError has no owned resources on unsupported platforms.
func (*workerHandle) cleanupError() error { return nil }
