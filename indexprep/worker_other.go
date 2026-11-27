//go:build !windows && !unix

package indexprep

import (
	"errors"
	"io"
	"os/exec"
)

type workerHandle struct {
	command *exec.Cmd
	stdin   io.WriteCloser
	stdout  io.ReadCloser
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
