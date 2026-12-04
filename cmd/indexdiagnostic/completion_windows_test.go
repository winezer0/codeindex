//go:build windows

package main

import (
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/indexprep"
	"github.com/winezer0/parser/basetypes"
	"golang.org/x/sys/windows"
)

// TestDiagnosticRejectsFileFailureAcrossProcessModes guards nil operation errors with failed files.
// A real Windows sharing violation keeps one file unreadable while another can be indexed.
func TestDiagnosticRejectsFileFailureAcrossProcessModes(t *testing.T) {
	for _, isolated := range []bool{false, true} {
		t.Run("isolated="+strconv.FormatBool(isolated), func(t *testing.T) {
			root := t.TempDir()
			good := filepath.Join(root, "good.go")
			bad := filepath.Join(root, "locked.go")
			require.NoError(t, os.WriteFile(good, []byte("package sample\nfunc Good() int { return 1 }\n"), 0o600))
			require.NoError(t, os.WriteFile(bad, []byte("package sample\nfunc Locked() {}\n"), 0o600))
			path, err := windows.UTF16PtrFromString(bad)
			require.NoError(t, err)
			handle, err := windows.CreateFile(path, windows.GENERIC_READ, 0, nil, windows.OPEN_EXISTING, windows.FILE_ATTRIBUTE_NORMAL, 0)
			require.NoError(t, err)
			t.Cleanup(func() { require.NoError(t, windows.CloseHandle(handle)) })
			output := t.TempDir()
			arguments := []string{root, filepath.Join(output, "graph.sqlite"), filepath.Join(output, "cpu.pprof"),
				filepath.Join(output, "heap.pprof"), filepath.Join(output, "events.jsonl"), filepath.Join(output, "summary.json")}
			encoded, err := json.Marshal(arguments)
			require.NoError(t, err)
			t.Setenv(diagnosticTestArguments, string(encoded))
			t.Setenv(diagnosticNoSemanticEnvironment, "true")
			t.Setenv(indexprep.WorkerProcessEnvironment, strconv.FormatBool(isolated))
			t.Setenv(indexprep.WorkerCPUPercentEnvironment, "")
			t.Setenv(indexprep.WorkerCommitBytesEnvironment, "")
			t.Setenv(workerCPUProfileEnvironment, "")
			t.Setenv(workerMemoryDirectoryEnvironment, "")
			command := exec.Command(os.Args[0], "-test.run=^TestDiagnosticCLIHelper$")
			log, runErr := command.CombinedOutput()
			var exit *exec.ExitError
			require.True(t, errors.As(runErr, &exit), "incomplete index returned success: %s", log)
			require.Equal(t, 2, exit.ExitCode(), "%s", log)
			payload, err := os.ReadFile(arguments[5])
			require.NoError(t, err)
			var summary resultSummary
			require.NoError(t, json.Unmarshal(payload, &summary))
			require.NotEmpty(t, summary.Error)
			require.Equal(t, []string{"locked.go"}, summary.FailedFiles)
			require.False(t, summary.IndexTimeout)
			require.Len(t, summary.FileErrors, 1)
			require.Equal(t, "locked.go", summary.FileErrors[0].FilePath)
			require.NotEmpty(t, summary.FileErrors[0].Error)
			var quality struct {
				DiagnosticCounts map[string]int `json:"diagnostic_counts"`
			}
			qualityPayload, err := json.Marshal(summary.Quality)
			require.NoError(t, err)
			require.NoError(t, json.Unmarshal(qualityPayload, &quality))
			require.Equal(t, 1, quality.DiagnosticCounts[basetypes.DiagnosticReadFailed])
			require.Contains(t, string(log), "SUMMARY_JSON=")
			for _, path := range arguments[1:] {
				_, err := os.Stat(path)
				require.NoError(t, err, "failure evidence %s was lost", path)
			}
			require.NoError(t, indexprep.ValidateAnalysisContract(t.Context(), arguments[1]), "partial graph evidence must remain readable")
		})
	}
}
