package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/winezer0/codeindex/indexprep"
)

// TestWorkerCPUProfileScope checks opt-in, worker dispatch, and evidence preservation.
func TestWorkerCPUProfileScope(t *testing.T) {
	path := filepath.Join(t.TempDir(), "worker.pprof")
	t.Setenv(workerCPUProfileEnvironment, path)
	if handled, err := runProfiledDiagnosticWorker(nil, &bytes.Buffer{}, &bytes.Buffer{}); handled || err != nil {
		t.Fatalf("parent dispatch = %v, %v", handled, err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("parent created profile: %v", err)
	}
	handled, _ := runProfiledDiagnosticWorker([]string{indexprep.WorkerModeArgument}, &bytes.Buffer{}, &bytes.Buffer{})
	if !handled {
		t.Fatal("worker was not handled")
	}
	before, err := os.ReadFile(path)
	if err != nil || len(before) == 0 {
		t.Fatalf("missing worker profile: %v", err)
	}
	if handled, err := runProfiledDiagnosticWorker([]string{indexprep.WorkerModeArgument}, &bytes.Buffer{}, &bytes.Buffer{}); !handled || err == nil {
		t.Fatalf("existing evidence accepted: %v, %v", handled, err)
	}
	after, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(before, after) {
		t.Fatalf("profile overwritten: %v", err)
	}
}
