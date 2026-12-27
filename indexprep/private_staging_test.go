package indexprep

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/winezer0/codeindex/indexprogress"
	"github.com/winezer0/codeindex/internal/testfixture"
)

// TestPrivateStagingWorkerRequestRoundTrip checks explicit qualification and unchanged ordinary wire payloads.
func TestPrivateStagingWorkerRequestRoundTrip(t *testing.T) {
	for _, test := range []struct {
		name    string
		private bool
	}{{"ordinary", false}, {"private", true}} {
		t.Run(test.name, func(t *testing.T) {
			request := DefaultRequest(t.TempDir())
			require.Equal(t, StagingNone, request.Staging)
			if test.private {
				request.Staging = StagingNew
			}
			wire, err := encodeWorkerRequest(request, workerGenerate, "")
			require.NoError(t, err)
			data, err := json.Marshal(wire)
			require.NoError(t, err)
			var payload map[string]json.RawMessage
			require.NoError(t, json.Unmarshal(data, &payload))
			_, exists := payload["staging"]
			require.Equal(t, test.private, exists)
			var received workerRequest
			require.NoError(t, json.Unmarshal(data, &received))
			decoded, err := decodeWorkerRequest(received)
			require.NoError(t, err)
			require.Equal(t, request.Staging, decoded.Staging)
		})
	}
}

// TestPrivateStagingGenerate checks native and actual worker-handler execution on the existing small fixture.
// This deterministic writer/publication contract remains enabled in short mode.
func TestPrivateStagingGenerate(t *testing.T) {
	for _, mode := range []string{"native", "worker"} {
		t.Run(mode, func(t *testing.T) {
			root := t.TempDir()
			for _, name := range []string{"main.go", "go.mod"} {
				fixture, err := testfixture.Path("others/flow-closure/" + name)
				require.NoError(t, err)
				data, err := os.ReadFile(fixture)
				require.NoError(t, err)
				require.NoError(t, os.WriteFile(filepath.Join(root, name), data, 0o600))
			}
			request := DefaultRequest(root)
			request.Staging = StagingNew
			request.OutputPath = filepath.Join(t.TempDir(), "private.sqlite")
			request.IndexConfig.MaxWorkers = 1
			request.IndexConfig.CrashIsolation = false
			request.IndexConfig.EnableLSP, request.IndexConfig.EnableSCIP = false, false
			request.IndexConfig.EnableSemanticPhase, request.IndexConfig.EnableGoAnalysis = false, false
			var result Result
			if mode == "worker" {
				frame := runPrivateStagingWorker(t, request, workerGenerate, "")
				require.Equal(t, workerResult, frame.Type, frame.Error)
				require.NotNil(t, frame.Result)
				result = *frame.Result
			} else {
				var err error
				result, err = Generate(t.Context(), request)
				require.NoError(t, err)
			}
			require.Equal(t, request.OutputPath, result.Path)
			require.NotNil(t, result.Index)
			require.Empty(t, result.Index.FailedFiles)
			require.NoError(t, ValidateAnalysisContract(t.Context(), result.Path))
			require.Greater(t, preparationSourceLine(t, result.Path), 0)
			requirePrivateStagingIndexes(t, result.Path)
			require.NoError(t, ValidateArtifactReady(t.Context(), result.Path))
			original, err := os.ReadFile(result.Path)
			require.NoError(t, err)
			updated := request
			updated.Staging = StagingCopied
			updated.OutputPath = filepath.Join(t.TempDir(), "copied.sqlite")
			if mode == "worker" {
				frame := runPrivateStagingWorker(t, updated, workerUpdate, result.Path)
				require.Equal(t, workerResult, frame.Type, frame.Error)
			} else {
				require.NoError(t, CopyExistingIndex(t.Context(), result.Path, updated.OutputPath))
				_, err = Update(t.Context(), updated)
				require.NoError(t, err)
			}
			require.NoError(t, ValidateArtifactReady(t.Context(), updated.OutputPath))
			require.NoError(t, ValidateAnalysisContract(t.Context(), updated.OutputPath))
			require.Equal(t, preparationSourceLine(t, result.Path), preparationSourceLine(t, updated.OutputPath))
			requirePrivateStagingIndexes(t, updated.OutputPath)
			after, err := os.ReadFile(result.Path)
			require.NoError(t, err)
			require.Equal(t, original, after)
		})
	}
}

// TestPrivateStagingExistingArtifacts proves wire qualification reaches exclusive creation without touching old files.
func TestPrivateStagingExistingArtifacts(t *testing.T) {
	for _, mode := range []string{"native", "worker"} {
		t.Run(mode, func(t *testing.T) {
			for _, suffix := range []string{"", "-wal", "-shm", "-journal"} {
				t.Run("existing"+suffix, func(t *testing.T) {
					request := DefaultRequest(t.TempDir())
					request.OutputPath = filepath.Join(t.TempDir(), "private.sqlite")
					request.Staging = StagingNew
					marker := []byte("previous artifact must remain byte-for-byte unchanged")
					require.NoError(t, os.WriteFile(request.OutputPath+suffix, marker, 0o600))
					if mode == "worker" {
						frame := runPrivateStagingWorker(t, request, workerGenerate, "")
						require.Equal(t, workerError, frame.Type)
						require.Contains(t, frame.Error, "indexprep: open sqlite store: sqlite private staging:")
					} else {
						_, err := Generate(t.Context(), request)
						require.Error(t, err)
						require.Contains(t, err.Error(), "indexprep: open sqlite store: sqlite private staging:")
					}
					data, err := os.ReadFile(request.OutputPath + suffix)
					require.NoError(t, err)
					require.Equal(t, marker, data)
					if suffix != "" {
						_, err := os.Stat(request.OutputPath)
						require.ErrorIs(t, err, os.ErrNotExist)
					}
				})
			}
		})
	}
}

// TestPrivateStagingUpdateRejectedBeforeCopy protects both host and worker update boundaries.
func TestPrivateStagingUpdateRejectedBeforeCopy(t *testing.T) {
	for _, mode := range []string{"native", "fallback", "isolated", "worker"} {
		t.Run(mode, func(t *testing.T) {
			request := DefaultRequest(t.TempDir())
			request.Staging = StagingNew
			request.OutputPath = filepath.Join(t.TempDir(), "published.sqlite")
			source := filepath.Join(t.TempDir(), "source.sqlite")
			require.NoError(t, os.WriteFile(source, []byte("different source index"), 0o600))
			marker := []byte("published index and sidecars")
			for _, suffix := range []string{"", "-wal", "-shm", "-journal"} {
				require.NoError(t, os.WriteFile(request.OutputPath+suffix, marker, 0o600))
			}
			var err error
			switch mode {
			case "native":
				_, err = Update(t.Context(), request)
			case "fallback":
				_, err = UpdateWithWorker(t.Context(), request, source, WorkerOptions{})
			case "isolated":
				_, err = UpdateWithWorker(t.Context(), request, source, WorkerOptions{Enabled: true})
			case "worker":
				frame := runPrivateStagingWorker(t, request, workerUpdate, source)
				require.Equal(t, workerError, frame.Type)
				err = errors.New(frame.Error)
			}
			require.EqualError(t, err, privateStagingUpdateError)
			for _, suffix := range []string{"", "-wal", "-shm", "-journal"} {
				data, readErr := os.ReadFile(request.OutputPath + suffix)
				require.NoError(t, readErr)
				require.Equal(t, marker, data)
			}
			data, readErr := os.ReadFile(source)
			require.NoError(t, readErr)
			require.Equal(t, []byte("different source index"), data)
		})
	}
}

// TestPrivateStagingCancellationAfterOpenRetainsSchema checks cleanup after reservation and an opened store.
func TestPrivateStagingCancellationAfterOpenRetainsSchema(t *testing.T) {
	request := DefaultRequest(t.TempDir())
	request.Staging = StagingNew
	request.OutputPath = filepath.Join(t.TempDir(), "cancelled-private.sqlite")
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	opened := false
	request.IndexConfig.Progress = func(event indexprogress.Event) {
		if event.Operation == indexprogress.OperationOpenIndex && event.State == indexprogress.StateCompleted {
			opened = true
			cancel()
		}
	}
	_, err := Generate(ctx, request)
	if !opened {
		t.Fatalf("private store did not open before cancellation: %v", err)
	}
	require.ErrorIs(t, err, context.Canceled)
	requirePrivateStagingIndexes(t, request.OutputPath)
}

// runPrivateStagingWorker uses the actual JSON worker entry point without a second process framework.
func runPrivateStagingWorker(t *testing.T, request Request, action, source string) workerFrame {
	t.Helper()
	input, err := encodeWorkerRequest(request, action, source)
	require.NoError(t, err)
	data, err := json.Marshal(input)
	require.NoError(t, err)
	var output bytes.Buffer
	handled, err := RunWorkerMode([]string{WorkerModeArgument}, bytes.NewReader(data), &output)
	require.True(t, handled)
	require.NoError(t, err)
	decoder := json.NewDecoder(&output)
	var terminal *workerFrame
	for {
		var frame workerFrame
		if err := decoder.Decode(&frame); err != nil {
			require.ErrorIs(t, err, io.EOF)
			break
		}
		if frame.Type == workerResult || frame.Type == workerError {
			require.Nil(t, terminal, "worker returned multiple terminal frames")
			terminal = &frame
		}
	}
	require.NotNil(t, terminal)
	return *terminal
}

// requirePrivateStagingIndexes opens read-only so schema creation cannot hide missing indexes.
func requirePrivateStagingIndexes(t *testing.T, path string) {
	t.Helper()
	db, err := sql.Open("sqlite", "file:"+path+"?mode=ro")
	require.NoError(t, err)
	defer func() { require.NoError(t, db.Close()) }()
	rows, err := db.QueryContext(t.Context(), `SELECT name FROM sqlite_master
WHERE type = 'index' AND name IN ('edges_by_from', 'edges_by_to', 'edges_by_kind') ORDER BY name`)
	require.NoError(t, err)
	defer func() { require.NoError(t, rows.Close()) }()
	var names []string
	for rows.Next() {
		var name string
		require.NoError(t, rows.Scan(&name))
		names = append(names, name)
	}
	require.NoError(t, rows.Err())
	require.Equal(t, []string{"edges_by_from", "edges_by_kind", "edges_by_to"}, names)
}
