//go:build unix

package indexprep

import (
	"errors"
	"os"
	"os/exec"
	"sync"
	"syscall"
)

type workerHandle struct {
	command   *exec.Cmd
	stdin     workerWriteCloser
	stdout    workerReadCloser
	waitMu    sync.Mutex
	waited    bool
	waitError error
}

func startWorkerProcess(executable string, arguments []string, options WorkerOptions) (*workerHandle, error) {
	if options.CPUPercent > 0 || options.MemoryCommitLimitBytes > 0 {
		return nil, ErrHardResourceLimitsUnsupported
	}
	command := exec.Command(executable, arguments...)
	command.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	command.Stderr = os.Stderr
	stdin, err := command.StdinPipe()
	if err != nil {
		return nil, err
	}
	stdout, err := command.StdoutPipe()
	if err != nil {
		_ = stdin.Close()
		return nil, err
	}
	if err := command.Start(); err != nil {
		_ = stdin.Close()
		_ = stdout.Close()
		return nil, err
	}
	return &workerHandle{command: command, stdin: stdin, stdout: stdout}, nil
}

func (handle *workerHandle) wait() error {
	handle.waitMu.Lock()
	defer handle.waitMu.Unlock()
	if handle.waited {
		return handle.waitError
	}
	handle.waitError = handle.command.Wait()
	handle.waited = true
	return handle.waitError
}

func (handle *workerHandle) terminate() {
	if handle != nil && handle.command != nil && handle.command.Process != nil {
		_ = syscall.Kill(-handle.command.Process.Pid, syscall.SIGKILL)
	}
}

func (handle *workerHandle) hitMemoryLimit(WorkerOptions) bool { return false }

func (handle *workerHandle) peakCommitBytes() uint64 { return 0 }

func (handle *workerHandle) closePipes() error {
	var errorsFound []error
	if handle.stdin != nil {
		if err := handle.stdin.Close(); err != nil {
			if !errors.Is(err, os.ErrClosed) {
				errorsFound = append(errorsFound, err)
			}
		}
		handle.stdin = nil
	}
	if handle.stdout != nil {
		if err := handle.stdout.Close(); err != nil {
			if !errors.Is(err, os.ErrClosed) {
				errorsFound = append(errorsFound, err)
			}
		}
		handle.stdout = nil
	}
	return errors.Join(errorsFound...)
}

func (handle *workerHandle) close() {
	if handle == nil {
		return
	}
	if !handle.waited {
		handle.terminate()
		_ = handle.wait()
	}
	_ = handle.closePipes()
}
