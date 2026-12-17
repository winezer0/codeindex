package indexer

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/indexprogress"
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/slogs"
)

// TestTraceExtractionDiagnosticsIndependentSinks exercises the configured file and console logger.
func TestTraceExtractionDiagnosticsIndependentSinks(t *testing.T) {
	for _, test := range []struct {
		name, console, file       string
		consoleDetail, fileDetail bool
	}{
		{"file_debug", "info", "debug", false, true},
		{"console_debug", "debug", "info", true, false},
		{"production", "info", "info", false, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "diagnostics.jsonl")
			reader, writer, err := os.Pipe()
			require.NoError(t, err)
			t.Cleanup(func() { _ = reader.Close(); _ = writer.Close() })
			original := os.Stdout
			os.Stdout = writer
			managed, err := slogs.NewLogger(slogs.LogConfig{ConsoleLevel: test.console, FileLevel: test.file, ConsoleFormat: "text", LogFileFormat: "json", LogFilePath: path, MaxSize: 10})
			os.Stdout = original
			require.NoError(t, err)
			diagnostic := basetypes.StageDiagnostic{Code: basetypes.GapValueDefinitionMissing, FilePath: "diagnostic-sink-probe.go", Line: 4, Count: 1}
			traceExtractionDiagnostics(t.Context(), managed.Slog(), diagnostic.FilePath, []basetypes.StageDiagnostic{diagnostic})
			require.NoError(t, managed.Close())
			require.NoError(t, writer.Close())
			console, err := io.ReadAll(reader)
			require.NoError(t, err)
			file, err := os.ReadFile(path)
			if os.IsNotExist(err) && !test.fileDetail {
				file, err = nil, nil
			}
			require.NoError(t, err)
			require.Equal(t, test.consoleDetail, bytes.Contains(console, []byte(diagnostic.FilePath)))
			require.Equal(t, test.fileDetail, bytes.Contains(file, []byte(diagnostic.FilePath)))
		})
	}
}

type diagnosticCompactionProbe struct {
	*graph_memory.Graph
	err        error
	repository scope.RepositoryScope
}

// CompactValueFlowDiagnosticDetailsContext records the forwarded scope and failure.
func (probe *diagnosticCompactionProbe) CompactValueFlowDiagnosticDetailsContext(_ context.Context, repository scope.RepositoryScope) (int, error) {
	probe.repository = repository
	return 2, probe.err
}

// TestCompactDiagnosticDetailsProgress preserves failures and the final consumer boundary.
func TestCompactDiagnosticDetailsProgress(t *testing.T) {
	for _, test := range []struct {
		name      string
		err       error
		state     indexprogress.State
		completed int
	}{
		{"success", nil, indexprogress.StateCompleted, 1},
		{"failure", errors.New("compaction failed"), indexprogress.StateFailed, 0},
		{"cancelled", context.Canceled, indexprogress.StateCancelled, 0},
	} {
		t.Run(test.name, func(t *testing.T) {
			var events []indexprogress.Event
			probe := &diagnosticCompactionProbe{err: test.err}
			idx := &Indexer{graph: probe, progress: indexprogress.NewPublisher(func(event indexprogress.Event) { events = append(events, event) })}
			repository := scope.RepositoryScope{WorkspaceID: "workspace", RepoPrefix: "repository"}
			require.ErrorIs(t, idx.compactDiagnosticDetails(t.Context(), repository), test.err)
			require.Equal(t, repository, probe.repository)
			require.Len(t, events, 2)
			require.Equal(t, indexprogress.StateStarted, events[0].State)
			require.Equal(t, test.state, events[1].State)
			require.Equal(t, test.completed, events[1].Completed)
			require.Equal(t, indexprogress.OperationCompactDiagnostics, events[1].Operation)
			require.True(t, indexprogress.KnownOperation(events[1].Operation))
		})
	}
}

// TestTraceExtractionDiagnosticsLevel verifies detail tracing follows each sink's level.
func TestTraceExtractionDiagnosticsLevel(t *testing.T) {
	diagnostic := basetypes.StageDiagnostic{Code: basetypes.GapValueDefinitionMissing, FilePath: "flow.go", Line: 4, Count: 1}
	for _, level := range []slog.Level{slog.LevelInfo, slog.LevelDebug} {
		t.Run(level.String(), func(t *testing.T) {
			var output bytes.Buffer
			logger := slog.New(slog.NewJSONHandler(&output, &slog.HandlerOptions{Level: level}))
			traceExtractionDiagnostics(t.Context(), logger, "flow.go", []basetypes.StageDiagnostic{diagnostic})
			if level == slog.LevelInfo {
				require.Empty(t, output.String())
				return
			}
			var record struct {
				Message    string                    `json:"msg"`
				File       string                    `json:"file"`
				Diagnostic basetypes.StageDiagnostic `json:"diagnostic"`
			}
			require.NoError(t, json.Unmarshal(output.Bytes(), &record))
			require.Equal(t, "indexer extraction diagnostic", record.Message)
			require.Equal(t, "flow.go", record.File)
			require.Equal(t, diagnostic, record.Diagnostic)
		})
	}
	traceExtractionDiagnostics(t.Context(), nil, "flow.go", nil)
}
