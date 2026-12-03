package indexprep

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_store"
)

// TestStagingValidationRejectsBeforeMutation covers native and worker ownership boundaries.
func TestStagingValidationRejectsBeforeMutation(t *testing.T) {
	for _, test := range []struct {
		mode   StagingMode
		update bool
	}{
		{StagingNew, true}, {StagingCopied, false}, {StagingMode("unknown"), false},
	} {
		request := DefaultRequest(t.TempDir())
		request.Staging = test.mode
		request.OutputPath = filepath.Join(t.TempDir(), "untouched.sqlite")
		var err error
		if test.update {
			_, err = Update(t.Context(), request)
		} else {
			_, err = Generate(t.Context(), request)
		}
		require.Error(t, err)
		_, statErr := os.Stat(request.OutputPath)
		require.ErrorIs(t, statErr, os.ErrNotExist)
		frame := runPrivateStagingWorker(t, request, map[bool]string{true: workerUpdate, false: workerGenerate}[test.update], "")
		require.Equal(t, workerError, frame.Type)
		require.Equal(t, err.Error(), frame.Error)
	}
	var output bytes.Buffer
	handled, err := RunWorkerMode([]string{WorkerModeArgument}, bytes.NewBufferString(`{"private_staging":true}`), &output)
	require.True(t, handled)
	require.NoError(t, err)
	var frame workerFrame
	require.NoError(t, json.NewDecoder(&output).Decode(&frame))
	require.Equal(t, workerError, frame.Type, "obsolete ownership fields must not silently become online writers")
	require.Contains(t, frame.Error, `unknown field "private_staging"`)
}

// TestArtifactReadinessAndCopyOwnership prevents copying active WAL data or overwriting unrelated staged files.
func TestArtifactReadinessAndCopyOwnership(t *testing.T) {
	root := t.TempDir()
	source := filepath.Join(root, "source.sqlite")
	require.NoError(t, os.WriteFile(source, []byte("sealed facts"), 0o600))
	require.ErrorIs(t, ValidateArtifactReady(nil, source), graph_store.ErrNilContext)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	require.ErrorIs(t, ValidateArtifactReady(ctx, source), context.Canceled)
	require.Error(t, ValidateArtifactReady(t.Context(), root))
	empty := filepath.Join(root, "empty")
	require.NoError(t, os.WriteFile(empty, nil, 0o600))
	require.Error(t, ValidateArtifactReady(t.Context(), empty))
	for _, suffix := range []string{"", "-wal", "-shm", "-journal"} {
		t.Run("existing destination"+suffix, func(t *testing.T) {
			destination := filepath.Join(t.TempDir(), "destination")
			require.NoError(t, os.WriteFile(destination+suffix, []byte("unowned"), 0o600))
			require.Error(t, CopyExistingIndex(t.Context(), source, destination))
			data, err := os.ReadFile(destination + suffix)
			require.NoError(t, err)
			require.Equal(t, "unowned", string(data))
			if suffix != "" {
				_, err := os.Stat(destination)
				require.ErrorIs(t, err, os.ErrNotExist)
			}
		})
	}
	for _, suffix := range []string{"-wal", "-journal"} {
		require.NoError(t, os.WriteFile(source+suffix, []byte("uncheckpointed"), 0o600))
		destination := filepath.Join(t.TempDir(), "destination")
		require.Error(t, ValidateArtifactReady(t.Context(), source))
		require.Error(t, CopyExistingIndex(t.Context(), source, destination))
		_, err := os.Stat(destination)
		require.ErrorIs(t, err, os.ErrNotExist)
		require.NoError(t, os.Remove(source+suffix))
	}
	require.NoError(t, ValidateArtifactReady(t.Context(), source))
}
