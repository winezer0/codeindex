//go:build windows

package adapter

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/winezer0/codeindex/indexprep"
	graphapp "github.com/winezer0/codeindex/projectindex"
)

const workerTestForcedExitEnvironment = "CODEINDEX_INDEXPREP_TEST_WORKER_FORCED_EXIT"

func TestMain(m *testing.M) {
	if len(os.Args) > 1 && os.Args[1] == indexprep.WorkerModeArgument && os.Getenv(workerTestForcedExitEnvironment) == "1" {
		os.Exit(23)
	}
	if handled, err := RunIndexWorkerMode(os.Args[1:], os.Stdin, os.Stdout); handled {
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(2)
		}
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func TestHardWorkerLimitPreservesPublishedIndexAndCleansStage(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "main.go"), []byte("package main\nfunc main() { println(\"ready\") }\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv(indexprep.WorkerProcessEnvironment, "1")
	t.Setenv(indexprep.WorkerCPUPercentEnvironment, "")
	t.Setenv(indexprep.WorkerCommitBytesEnvironment, "")
	service, err := NewLocalProjectService()
	if err != nil {
		t.Fatal(err)
	}
	request := graphapp.ProjectRequest{InputPath: root, Mode: graphapp.ProjectModeRebuild}
	baseline, err := service.PrepareProject(context.Background(), request)
	if err != nil {
		t.Fatalf("baseline isolated index: %v", err)
	}
	if baseline.Preparation == nil || baseline.Preparation.Worker == nil || !baseline.Preparation.Worker.Isolated {
		t.Fatalf("baseline did not run in isolated worker: %+v", baseline.Preparation)
	}
	if err := indexprep.ValidateAnalysisContract(context.Background(), baseline.Path); err != nil {
		t.Fatalf("baseline graph is invalid: %v", err)
	}
	previous, err := os.ReadFile(baseline.Path)
	if err != nil {
		t.Fatal(err)
	}
	previousDigest := sha256.Sum256(previous)
	sidecars := []string{baseline.Path + "-wal", baseline.Path + "-shm"}
	sidecarsBefore := make(map[string][]byte, len(sidecars))
	for _, path := range sidecars {
		contents, readErr := os.ReadFile(path)
		if readErr != nil && !errors.Is(readErr, os.ErrNotExist) {
			t.Fatal(readErr)
		}
		sidecarsBefore[path] = contents
	}

	t.Setenv(workerTestForcedExitEnvironment, "1")
	_, err = service.PrepareProject(context.Background(), request)
	if !errors.Is(err, indexprep.ErrWorkerProcessFailure) {
		t.Fatalf("abnormal worker exit error = %v, want isolated worker process failure", err)
	}
	if errors.Is(err, indexprep.ErrWorkerResourceLimit) {
		t.Fatalf("abnormal worker exit was misclassified as a resource limit: %v", err)
	}
	current, err := os.ReadFile(baseline.Path)
	if err != nil {
		t.Fatalf("published index missing after abnormal worker exit: %v", err)
	}
	if digest := sha256.Sum256(current); digest != previousDigest {
		t.Fatal("abnormal worker exit changed the published index")
	}
	for _, path := range sidecars {
		contents, readErr := os.ReadFile(path)
		if readErr != nil && !errors.Is(readErr, os.ErrNotExist) {
			t.Fatal(readErr)
		}
		if !bytes.Equal(contents, sidecarsBefore[path]) {
			t.Errorf("abnormal worker exit changed published-index sidecar %s", filepath.Base(path))
		}
	}
	entries, err := os.ReadDir(filepath.Dir(baseline.Path))
	if err != nil {
		t.Fatal(err)
	}
	base := filepath.Base(baseline.Path)
	for _, entry := range entries {
		name := entry.Name()
		if strings.HasPrefix(name, "."+base+".rebuild-") || name == base+".previous" {
			t.Errorf("staged or backup artifact remains after abnormal worker exit: %s", name)
		}
	}
	if err := indexprep.ValidateAnalysisContract(context.Background(), baseline.Path); err != nil {
		t.Fatalf("published graph became invalid after abnormal worker exit: %v", err)
	}

	t.Setenv(workerTestForcedExitEnvironment, "")
	t.Setenv(indexprep.WorkerCommitBytesEnvironment, fmt.Sprint(16<<20))
	_, err = service.PrepareProject(context.Background(), request)
	if !errors.Is(err, indexprep.ErrWorkerResourceLimit) {
		t.Fatalf("rebuild error = %v, want OS worker resource-limit error", err)
	}
	current, err = os.ReadFile(baseline.Path)
	if err != nil {
		t.Fatalf("published index missing after failed rebuild: %v", err)
	}
	if digest := sha256.Sum256(current); digest != previousDigest {
		t.Fatal("failed resource-limited rebuild changed the published index")
	}
	for _, path := range sidecars {
		contents, readErr := os.ReadFile(path)
		if readErr != nil && !errors.Is(readErr, os.ErrNotExist) {
			t.Fatal(readErr)
		}
		if !bytes.Equal(contents, sidecarsBefore[path]) {
			t.Errorf("failed staged rebuild changed published-index sidecar %s", filepath.Base(path))
		}
	}
	entries, err = os.ReadDir(filepath.Dir(baseline.Path))
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		name := entry.Name()
		if strings.HasPrefix(name, "."+base+".rebuild-") || name == base+".previous" {
			t.Errorf("staged or backup artifact remains after failed rebuild: %s", name)
		}
	}
	if err := indexprep.ValidateAnalysisContract(context.Background(), baseline.Path); err != nil {
		t.Fatalf("published graph became invalid after failed rebuild: %v", err)
	}
}
