//go:build windows || unix

package indexprep

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"runtime"
	"syscall"

	"github.com/winezer0/processkit/processrunner"
)

const statusCommitmentLimit = uint32(0xC000012D)
const windowsCommitmentLimit = syscall.Errno(1455)

const (
	workerAccountingFailureMessage = "worker resource accounting failed"
	workerCleanupFailureMessage    = "index worker cleanup failed"
)

type workerHandle struct {
	process *processrunner.Handle
	stdin   workerWriteCloser
	stdout  workerReadCloser
}

// startWorkerProcess applies tree ownership and hard limits before execution.
func startWorkerProcess(executable string, arguments []string, options WorkerOptions) (*workerHandle, error) {
	if runtime.GOOS != "windows" && (options.CPUPercent > 0 || options.MemoryCommitLimitBytes > 0) {
		return nil, ErrHardResourceLimitsUnsupported
	}
	process, streams, err := processrunner.StartStdio(context.Background(), processrunner.Invocation{
		Binary: executable, Args: arguments, Stderr: os.Stderr,
		HideWindow: true, Limits: processrunner.ResourceLimits{
			CPUPercent: options.CPUPercent, MemoryCommitBytes: options.MemoryCommitLimitBytes,
		}})
	if err != nil {
		return nil, classifyWorkerStartError(err, options)
	}
	return &workerHandle{process: process, stdin: streams.Stdin, stdout: streams.Stdout}, nil
}

// classifyWorkerStartError retains native startup evidence when a commit budget prevents creation.
func classifyWorkerStartError(err error, options WorkerOptions) error {
	if runtime.GOOS == "windows" && options.MemoryCommitLimitBytes > 0 && errors.Is(err, windowsCommitmentLimit) {
		return errors.Join(ErrWorkerResourceLimit, err)
	}
	return err
}

// wait shares final exit and cleanup results with every caller.
func (handle *workerHandle) wait() error {
	_, err := handle.process.Wait(context.Background())
	return err
}

// cleanupError preserves cleanup failure independently of a protocol or context error.
func (handle *workerHandle) cleanupError() error { return handle.process.CleanupError() }

// terminate requests tree termination without racing a concurrent wait.
func (handle *workerHandle) terminate() {
	if handle != nil {
		handle.process.Stop()
	}
}

// hitMemoryLimit preserves commit-limit exit and peak-memory classification.
func (handle *workerHandle) hitMemoryLimit(options WorkerOptions) bool {
	if options.MemoryCommitLimitBytes == 0 {
		return false
	}
	return uint32(handle.process.Snapshot().ExitCode) == statusCommitmentLimit || handle.peakCommitBytes() >= options.MemoryCommitLimitBytes
}

// peakCommitBytes reads retained final accounting after process cleanup.
func (handle *workerHandle) peakCommitBytes() uint64 {
	usage, err := handle.process.ResourceUsage()
	if err != nil {
		slog.Error(workerAccountingFailureMessage, "error", err)
	}
	return usage.PeakJobCommitBytes
}

// closePipes tolerates endpoints already released by the process Handle.
func (handle *workerHandle) closePipes() error {
	var err error
	for _, pipe := range []interface{ Close() error }{handle.stdin, handle.stdout} {
		if pipe != nil {
			if closeErr := pipe.Close(); !errors.Is(closeErr, os.ErrClosed) {
				err = errors.Join(err, closeErr)
			}
		}
	}
	handle.stdin, handle.stdout = nil, nil
	return err
}

// close joins cleanup even if another caller already waited or stopped the worker.
func (handle *workerHandle) close() {
	if handle == nil {
		return
	}
	handle.terminate()
	_ = handle.wait()
	if err := errors.Join(handle.process.CleanupError(), handle.closePipes()); err != nil {
		slog.Error(workerCleanupFailureMessage, "error", err)
	}
}
