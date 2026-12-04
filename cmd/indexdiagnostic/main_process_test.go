package main

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/indexprep"
)

const diagnosticTestArguments = "CODEINDEX_DIAGNOSTIC_TEST_ARGUMENTS"

// TestMain lets the real worker protocol execute in this test binary before Go flag parsing.
func TestMain(m *testing.M) {
	if handled, err := runProfiledDiagnosticWorker(os.Args[1:], os.Stdin, os.Stdout); handled {
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(2)
		}
		os.Exit(0)
	}
	os.Exit(m.Run())
}

// TestDiagnosticCLIHelper invokes the actual command, including its process exit and artifact writes.
func TestDiagnosticCLIHelper(t *testing.T) {
	encoded := os.Getenv(diagnosticTestArguments)
	if encoded == "" {
		return
	}
	var arguments []string
	if err := json.Unmarshal([]byte(encoded), &arguments); err != nil {
		t.Fatal(err)
	}
	os.Args = append([]string{"indexdiagnostic"}, arguments...)
	main()
}

// TestDiagnosticSuccessfulCLIAndEvidenceFailure exercises actual exit status after completed indexing.
func TestDiagnosticSuccessfulCLIAndEvidenceFailure(t *testing.T) {
	for _, isolated := range []bool{false, true} {
		for _, badHeap := range []bool{false, true} {
			t.Run("isolated="+strconv.FormatBool(isolated)+"/badHeap="+strconv.FormatBool(badHeap), func(t *testing.T) {
				root := t.TempDir()
				require.NoError(t, os.WriteFile(filepath.Join(root, "good.go"), []byte("package good\nfunc Good() {}\n"), 0600))
				output := t.TempDir()
				arguments := []string{root, filepath.Join(output, "graph.sqlite"), filepath.Join(output, "cpu.pprof"), filepath.Join(output, "heap.pprof"), filepath.Join(output, "events.jsonl"), filepath.Join(output, "summary.json")}
				if badHeap {
					arguments[3] = output
				}
				encoded, err := json.Marshal(arguments)
				require.NoError(t, err)
				t.Setenv(diagnosticTestArguments, string(encoded))
				t.Setenv(diagnosticNoSemanticEnvironment, "true")
				t.Setenv(indexprep.WorkerProcessEnvironment, strconv.FormatBool(isolated))
				t.Setenv(indexprep.WorkerCPUPercentEnvironment, "")
				t.Setenv(indexprep.WorkerCommitBytesEnvironment, "")
				t.Setenv(workerCPUProfileEnvironment, "")
				t.Setenv(workerMemoryDirectoryEnvironment, "")
				outputBytes, runErr := exec.Command(os.Args[0], "-test.run=^TestDiagnosticCLIHelper$").CombinedOutput()
				if badHeap {
					require.Error(t, runErr, "%s", outputBytes)
					require.Equal(t, 2, runErr.(*exec.ExitError).ExitCode())
				} else {
					require.NoError(t, runErr, "%s", outputBytes)
				}
				payload, err := os.ReadFile(arguments[5])
				require.NoError(t, err)
				var summary resultSummary
				require.NoError(t, json.Unmarshal(payload, &summary))
				require.Equal(t, 1, summary.Files)
				require.Empty(t, summary.FailedFiles)
				if badHeap {
					require.Contains(t, summary.Error, "create heap profile")
				} else {
					require.Empty(t, summary.Error)
				}
				require.NoError(t, indexprep.ValidateAnalysisContract(t.Context(), arguments[1]))
			})
		}
	}
}
