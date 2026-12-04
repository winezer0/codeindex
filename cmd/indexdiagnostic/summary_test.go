package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/indexer"
	"github.com/winezer0/codeindex/indexprep"
	"github.com/winezer0/parser/basetypes"
)

// TestDiagnosticCompletionPolicy separates successful partial evidence from failed file operations.
func TestDiagnosticCompletionPolicy(t *testing.T) {
	for _, test := range []struct {
		name   string
		result *indexer.IndexResult
		want   string
	}{
		{name: "missing result", want: diagnosticMissingResult},
		{name: "empty repository", result: &indexer.IndexResult{}},
		{name: "parse and conservative diagnostics", result: &indexer.IndexResult{FileCount: 429, Errors: []indexer.IndexError{{FilePath: "partial.c", Error: "parse error"}}, Quality: indexer.QualitySummary{
			FileStatuses:     map[basetypes.StageStatus]int{basetypes.StageStatusPartial: 270, basetypes.StageStatusSuccess: 159},
			DiagnosticCounts: map[string]int{basetypes.DiagnosticParseError: 185, basetypes.DiagnosticStageDisabled: 429, basetypes.GapValueDefinitionMissing: 3044}}}},
		{name: "reported failed file", result: &indexer.IndexResult{FailedFiles: []string{"upgrade.go"}}, want: fmt.Sprintf(diagnosticIncompleteFormat, 1, 0, 0, 0, 0, 0)},
		{name: "failed quality without path sample", result: &indexer.IndexResult{Quality: indexer.QualitySummary{FileStatuses: map[basetypes.StageStatus]int{basetypes.StageStatusFailed: 1}}}, want: fmt.Sprintf(diagnosticIncompleteFormat, 0, 1, 0, 0, 0, 0)},
		{name: "failed stage", result: &indexer.IndexResult{Quality: indexer.QualitySummary{StageStatuses: map[basetypes.StageID]map[basetypes.StageStatus]int{basetypes.StageParse: {basetypes.StageStatusFailed: 1}}}}, want: fmt.Sprintf(diagnosticIncompleteFormat, 0, 0, 1, 0, 0, 0)},
		{name: "quarantine", result: &indexer.IndexResult{QuarantinedFiles: 1}, want: fmt.Sprintf(diagnosticIncompleteFormat, 0, 0, 0, 0, 1, 0)},
		{name: "skipped input", result: &indexer.IndexResult{SkippedFiles: 1}, want: fmt.Sprintf(diagnosticIncompleteFormat, 0, 0, 0, 0, 0, 1)},
	} {
		t.Run(test.name, func(t *testing.T) {
			err := diagnosticCompletionError(test.result)
			if test.want == "" {
				require.NoError(t, err)
			} else {
				require.EqualError(t, err, test.want)
			}
		})
	}
	for _, code := range []string{basetypes.DiagnosticReadFailed, basetypes.DiagnosticExtractionFailed, basetypes.DiagnosticParserCrashed, basetypes.DiagnosticParserPanicked, basetypes.DiagnosticParserTimeout, basetypes.DiagnosticGraphWriteFailed, basetypes.DiagnosticBindingWriteFailed, basetypes.DiagnosticBindingLookupFailed} {
		t.Run(code, func(t *testing.T) {
			result := &indexer.IndexResult{Quality: indexer.QualitySummary{DiagnosticCounts: map[string]int{code: 1}}}
			require.EqualError(t, diagnosticCompletionError(result), fmt.Sprintf(diagnosticIncompleteFormat, 0, 0, 0, 1, 0, 0))
		})
	}
}

// TestDiagnosticSummaryPreservesFailureEvidence verifies timeout identity and complete native result data survive encoding.
func TestDiagnosticSummaryPreservesFailureEvidence(t *testing.T) {
	native := &indexer.IndexResult{FileCount: 1, NodeCount: 3, EdgeCount: 2, ResolverPassCount: 4, DurationMs: 5,
		FailedFiles: []string{"bad.go"}, Errors: []indexer.IndexError{{FilePath: "bad.go", Error: "write failed"}},
		QuarantinedFiles: 2, SkippedFiles: 3, Quality: indexer.QualitySummary{DiagnosticCounts: map[string]int{basetypes.DiagnosticGraphWriteFailed: 1}}}
	result := indexprep.Result{Index: native, Worker: &indexprep.WorkerResourceUsage{Isolated: true, CPUPercent: 75, MemoryCommitLimitBytes: 12 << 30, PeakJobCommitBytes: 4 << 30}}
	failure := errors.Join(indexprep.ErrIndexTimeout, diagnosticCompletionError(native))
	summary := buildDiagnosticSummary(result, diagnosticAnalysisConfig{Mode: diagnosticNoSemanticMode}, time.Second, failure)
	require.True(t, summary.IndexTimeout)
	require.Equal(t, 1000, int(summary.ElapsedMS))
	require.Equal(t, []string{"bad.go"}, summary.FailedFiles)
	require.Equal(t, native.Errors, summary.FileErrors)
	require.Equal(t, native.Quality, summary.Quality)
	require.Equal(t, result.Worker, summary.Worker)
	require.Equal(t, []int{1, 3, 2, 4, 2, 3}, []int{summary.Files, summary.Nodes, summary.Edges, summary.ResolverPasses, summary.QuarantinedFiles, summary.SkippedFiles})
	var stdout bytes.Buffer
	path := filepath.Join(t.TempDir(), "summary.json")
	require.NoError(t, writeDiagnosticSummary(path, summary, &stdout))
	payload, err := os.ReadFile(path)
	require.NoError(t, err)
	require.Equal(t, "SUMMARY_JSON="+string(bytes.TrimSuffix(payload, []byte{'\n'}))+"\n", stdout.String())
	var decoded resultSummary
	require.NoError(t, json.Unmarshal(payload, &decoded))
	require.Equal(t, failure.Error(), decoded.Error)
	require.Equal(t, summary.FailedFiles, decoded.FailedFiles)
	require.True(t, decoded.IndexTimeout)
	require.False(t, buildDiagnosticSummary(indexprep.Result{}, diagnosticAnalysisConfig{}, 0, context.Canceled).IndexTimeout)
}

// TestDiagnosticSummaryWriteFailures keeps encoding, destination and stdout errors observable.
func TestDiagnosticSummaryWriteFailures(t *testing.T) {
	root := t.TempDir()
	require.ErrorContains(t, writeDiagnosticSummary(filepath.Join(root, "bad.json"), resultSummary{Quality: make(chan int)}, io.Discard), "encode summary")
	require.ErrorContains(t, writeDiagnosticSummary(root, resultSummary{}, io.Discard), "create summary")
	failure := errors.New("stdout closed")
	path := filepath.Join(root, "valid.json")
	err := writeDiagnosticSummary(path, resultSummary{Error: "retained"}, &diagnosticFaultWriter{writeError: failure})
	require.ErrorIs(t, err, failure)
	payload, err := os.ReadFile(path)
	require.NoError(t, err)
	require.Contains(t, string(payload), `"Error":"retained"`)
}
