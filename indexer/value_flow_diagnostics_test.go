package indexer

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/parser/basetypes"
)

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
