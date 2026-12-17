//go:build windows || unix

package indexprep

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime/debug"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/indexprogress"
	"github.com/winezer0/codeindex/internal/testfixture"
)

// TestMain exercises the same worker dispatch used by production executables.
func TestMain(m *testing.M) {
	if handled, err := RunWorkerMode(os.Args[1:], os.Stdin, os.Stdout); handled {
		if err != nil {
			os.Exit(1)
		}
		os.Exit(0)
	}
	os.Exit(m.Run())
}

// lifecycleRequest reuses the existing small indexing fixture for real process tests.
func lifecycleRequest(t *testing.T) Request {
	t.Helper()
	root := t.TempDir()
	for _, name := range []string{"main.go", "go.mod"} {
		fixturePath, err := testfixture.Path(filepath.ToSlash(filepath.Join("others", "flow-closure", name)))
		require.NoError(t, err)
		data, err := os.ReadFile(fixturePath)
		require.NoError(t, err)
		require.NoError(t, os.WriteFile(filepath.Join(root, name), data, 0600))
	}
	request := DefaultRequest(root)
	request.OutputPath = filepath.Join(t.TempDir(), "index.sqlite")
	request.IndexConfig.MaxWorkers = 1
	return request
}

// TestManagedWorkerDispatch validates real process IPC, cancellation and update ownership.
func TestManagedWorkerTransportsGoSoftMemoryBudget(t *testing.T) {
	before := debug.SetMemoryLimit(-1)
	req := lifecycleRequest(t)
	t.Setenv(WorkerGoMemorySoftBytesEnvironment, "4026531840")
	t.Setenv(WorkerProcessEnvironment, "false")
	t.Setenv(WorkerCPUPercentEnvironment, "")
	t.Setenv(WorkerCommitBytesEnvironment, "")
	opts, err := WorkerOptionsFromEnvironment()
	require.NoError(t, err)
	result, err := GenerateWithWorker(t.Context(), req, opts)
	require.NoError(t, err)
	require.True(t, result.Worker.Isolated)
	require.EqualValues(t, testWorkerGoMemoryBudget, result.Worker.GoMemorySoftLimitBytes)
	require.Zero(t, result.Worker.MemoryCommitLimitBytes)
	require.NoError(t, ValidateAnalysisContract(t.Context(), result.Path))
	update := req
	update.OutputPath = filepath.Join(t.TempDir(), "updated.sqlite")
	next, err := UpdateWithWorker(t.Context(), update, result.Path, opts)
	require.NoError(t, err)
	require.EqualValues(t, testWorkerGoMemoryBudget, next.Worker.GoMemorySoftLimitBytes)
	require.NoError(t, ValidateAnalysisContract(t.Context(), next.Path))
	require.Equal(t, before, debug.SetMemoryLimit(-1))
}
func TestManagedWorkerDispatch(t *testing.T) {
	request := lifecycleRequest(t)
	result, err := GenerateWithWorker(t.Context(), request, WorkerOptions{Enabled: true})
	require.NoError(t, err)
	require.Equal(t, request.OutputPath, result.Path)
	require.True(t, result.Worker.Isolated)
	require.NoError(t, ValidateAnalysisContract(t.Context(), result.Path))
	update := request
	update.OutputPath = filepath.Join(t.TempDir(), "updated.sqlite")
	updated, err := UpdateWithWorker(t.Context(), update, result.Path, WorkerOptions{Enabled: true})
	require.NoError(t, err)
	require.Equal(t, update.OutputPath, updated.Path)
	require.True(t, updated.Worker.Isolated)
	for _, test := range []struct {
		name    string
		ctx     context.Context
		request Request
		action  string
		options WorkerOptions
	}{
		{"nil context", nil, request, workerGenerate, WorkerOptions{}},
		{"bad action", t.Context(), request, "invalid-action", WorkerOptions{}},
		{"bad root", t.Context(), DefaultRequest(filepath.Join(t.TempDir(), "missing")), workerGenerate, WorkerOptions{}},
		{"bad CPU", t.Context(), request, workerGenerate, WorkerOptions{CPUPercent: 101}},
	} {
		t.Run(test.name, func(t *testing.T) {
			_, err := runWorker(test.ctx, test.request, test.options, test.action, "")
			require.Error(t, err)
		})
	}
	t.Run("cancel after start", func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		input := lifecycleRequest(t)
		input.IndexConfig.ProgressPublisher = indexprogress.NewPublisher(func(event indexprogress.Event) {
			if event.Operation == indexprogress.OperationIndexWorker {
				cancel()
			}
		})
		_, err := GenerateWithWorker(ctx, input, WorkerOptions{Enabled: true})
		require.ErrorIs(t, err, context.Canceled)
	})
}

// TestWorkerBoundaryContracts covers option validation, native fallback and safe copying.
func TestWorkerBoundaryContracts(t *testing.T) {
	var absent *workerHandle
	absent.close()
	absent.terminate()
	_, startErr := startWorkerProcess(filepath.Join(t.TempDir(), "missing"), nil, WorkerOptions{})
	require.Error(t, startErr)
	t.Setenv(WorkerProcessEnvironment, "true")
	t.Setenv(WorkerCPUPercentEnvironment, "25")
	t.Setenv(WorkerCommitBytesEnvironment, "1024")
	options, err := WorkerOptionsFromEnvironment()
	require.NoError(t, err)
	require.Equal(t, WorkerOptions{Enabled: true, CPUPercent: 25, MemoryCommitLimitBytes: 1024}, options)
	_, err = GenerateWithWorker(t.Context(), Request{}, WorkerOptions{CPUPercent: 101})
	require.Error(t, err)
	_, err = UpdateWithWorker(t.Context(), Request{}, "", WorkerOptions{CPUPercent: 101})
	require.Error(t, err)
	_, err = normalizeWorkerOptions(WorkerOptions{MemoryCommitLimitBytes: 1})
	require.NoError(t, err)
	request := lifecycleRequest(t)
	result, err := GenerateWithWorker(t.Context(), request, WorkerOptions{})
	require.NoError(t, err)
	require.Nil(t, result.Worker)
	copy := request
	copy.OutputPath = filepath.Join(t.TempDir(), "copy.sqlite")
	_, err = UpdateWithWorker(t.Context(), copy, result.Path, WorkerOptions{})
	require.NoError(t, err)
	_, err = UpdateWithWorker(t.Context(), copy, "", WorkerOptions{Enabled: true})
	require.Error(t, err)
	require.Error(t, CopyExistingIndex(nil, result.Path, copy.OutputPath))
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	require.ErrorIs(t, CopyExistingIndex(ctx, result.Path, filepath.Join(t.TempDir(), "canceled")), context.Canceled)
	_, err = GenerateWithWorker(ctx, request, WorkerOptions{Enabled: true})
	require.ErrorIs(t, err, context.Canceled)
	require.ErrorIs(t, newWorkerResourceLimit(WorkerOptions{MemoryCommitLimitBytes: 1}, 1), ErrWorkerResourceLimit)
	require.False(t, errors.Is(err, ErrWorkerResourceLimit))
	_, err = RunWorkerMode([]string{WorkerModeArgument, "unexpected"}, nil, nil)
	require.Error(t, err)
	_, err = RunWorkerMode([]string{WorkerModeArgument}, strings.NewReader("invalid JSON"), workerFailWriter{})
	require.Error(t, err)
	frame := runPrivateStagingWorker(t, request, "invalid-action", "")
	require.Equal(t, workerError, frame.Type)
	require.Equal(t, "indexprep: unsupported isolated worker action", frame.Error)
	_, err = writeWorkerError(json.NewEncoder(workerFailWriter{}), errors.New("failure"))
	require.Error(t, err)
	_, err = RunWorkerMode([]string{WorkerModeArgument}, bytes.NewReader(nil), &byteBuffer{})
	require.NoError(t, err)
	require.Error(t, CopyExistingIndex(t.Context(), filepath.Join(t.TempDir(), "missing"), copy.OutputPath))
	require.Error(t, CopyExistingIndex(t.Context(), result.Path, t.TempDir()))
	require.Error(t, CopyExistingIndex(t.Context(), t.TempDir(), filepath.Join(t.TempDir(), "directory-copy")))
}

type workerFailWriter struct{}

// Write injects a transport failure without starting a child process.
func (workerFailWriter) Write([]byte) (int, error) { return 0, errors.New("injected output failure") }
