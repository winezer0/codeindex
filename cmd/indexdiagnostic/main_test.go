package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/winezer0/codeindex/indexer"
	"github.com/winezer0/codeindex/indexprep"
	"github.com/winezer0/codeindex/indexprogress"
)

// TestDiagnosticRequestModes checks explicit modes, unchanged indexing options and invalid input.
func TestDiagnosticRequestModes(t *testing.T) {
	for _, tc := range []struct {
		name, setting, mode string
		disabled, invalid   bool
	}{
		{name: "native defaults", mode: diagnosticDefaultMode},
		{name: "explicit defaults", setting: "false", mode: diagnosticDefaultMode},
		{name: "no semantic", setting: "true", mode: diagnosticNoSemanticMode, disabled: true},
		{name: "invalid setting", setting: "disable", invalid: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			request, recorded, err := diagnosticRequest("diagnostic-source", tc.setting)
			if tc.invalid {
				require.Error(t, err)
				require.True(t, strings.HasPrefix(err.Error(), diagnosticModeError+":"))
				require.Equal(t, indexprep.Request{}, request)
				require.Equal(t, diagnosticAnalysisConfig{}, recorded)
				return
			}
			require.NoError(t, err)
			expected := indexprep.DefaultRequest("diagnostic-source")
			if tc.disabled {
				expected.IndexConfig.EnableSemanticPhase = false
				expected.IndexConfig.EnableGoAnalysis = false
				expected.IndexConfig.EnableLSP = false
				expected.IndexConfig.EnableSCIP = false
			}
			// The manifest provider contains a function; compare its type separately.
			require.IsType(t, expected.IndexConfig.BuildIdentityProvider, request.IndexConfig.BuildIdentityProvider)
			expected.IndexConfig.BuildIdentityProvider, request.IndexConfig.BuildIdentityProvider = nil, nil
			require.Equal(t, expected, request)
			require.Equal(t, diagnosticAnalysisConfig{
				Mode: tc.mode, EnableSemanticPhase: !tc.disabled, EnableGoAnalysis: !tc.disabled,
				EnableLSP: !tc.disabled, EnableSCIP: !tc.disabled,
			}, recorded)
			payload, err := json.Marshal(resultSummary{AnalysisConfig: recorded})
			require.NoError(t, err)
			var decoded resultSummary
			require.NoError(t, json.Unmarshal(payload, &decoded))
			require.Equal(t, recorded, decoded.AnalysisConfig)
			require.Equal(t, indexer.DefaultConfig().EnableSemanticPhase, true)
		})
	}
}

// TestDiagnosticNoSemanticRun verifies the mode, provider follow-up exclusion and retained index stages.
func TestDiagnosticNoSemanticRun(t *testing.T) {
	root := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(root, "example.go"), []byte("package example\nfunc Answer() int { return 42 }\n"), 0600))
	output := t.TempDir()
	args := os.Args
	t.Cleanup(func() { os.Args = args })
	os.Args = []string{"indexdiagnostic", root, filepath.Join(output, "graph.sqlite"),
		filepath.Join(output, "cpu.pprof"), filepath.Join(output, "heap.pprof"),
		filepath.Join(output, "events.jsonl"), filepath.Join(output, "summary.json")}
	t.Setenv(diagnosticNoSemanticEnvironment, "true")
	t.Setenv("CODEINDEX_INDEX_WORKER_PROCESS", "0")
	t.Setenv(workerMemoryDirectoryEnvironment, "")
	main()
	payload, err := os.ReadFile(filepath.Join(output, "summary.json"))
	require.NoError(t, err)
	var summary resultSummary
	require.NoError(t, json.Unmarshal(payload, &summary))
	require.Empty(t, summary.Error)
	require.Equal(t, 1, summary.Files)
	require.Empty(t, summary.FailedFiles)
	require.Empty(t, summary.FileErrors)
	require.Zero(t, summary.QuarantinedFiles)
	require.Zero(t, summary.SkippedFiles)
	require.Equal(t, diagnosticAnalysisConfig{Mode: diagnosticNoSemanticMode}, summary.AnalysisConfig)
	data, err := os.ReadFile(filepath.Join(output, "events.jsonl"))
	require.NoError(t, err)
	completed := make(map[string]bool)
	for _, line := range strings.Split(strings.TrimSpace(string(data)), "\n") {
		var event eventRecord
		require.NoError(t, json.Unmarshal([]byte(line), &event))
		require.NotEqual(t, indexprogress.OperationPostSemanticResolve, event.Operation)
		if event.State == indexprogress.StateCompleted {
			completed[event.Operation] = true
		}
	}
	require.True(t, completed[indexprogress.OperationContracts])
	require.True(t, completed[indexprogress.OperationPublishGraph])
	require.True(t, completed[indexprogress.OperationAuditGraph])
}
