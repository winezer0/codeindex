package main

import (
	"errors"
	"io"
	"os"
	"runtime/pprof"

	"github.com/winezer0/codeindex/indexprep"
)

const workerCPUProfileEnvironment = "CODEINDEX_DIAGNOSTIC_WORKER_CPU_PROFILE"

// runProfiledDiagnosticWorker profiles only an explicitly requested worker invocation.
func runProfiledDiagnosticWorker(arguments []string, stdin io.Reader, stdout io.Writer) (bool, error) {
	path := os.Getenv(workerCPUProfileEnvironment)
	if path == "" || len(arguments) == 0 || arguments[0] != indexprep.WorkerModeArgument {
		return runDiagnosticWorker(arguments, stdin, stdout)
	}
	profile, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return true, err
	}
	if err := pprof.StartCPUProfile(profile); err != nil {
		return true, errors.Join(err, profile.Close())
	}
	handled, workerErr := runDiagnosticWorker(arguments, stdin, stdout)
	pprof.StopCPUProfile()
	return handled, errors.Join(workerErr, profile.Close())
}
