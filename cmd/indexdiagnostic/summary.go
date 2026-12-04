package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"runtime"
	"time"

	"github.com/winezer0/codeindex/indexer"
	"github.com/winezer0/codeindex/indexprep"
	"github.com/winezer0/parser/basetypes"
)

const (
	diagnosticIncompleteFormat   = "diagnostic: incomplete index: failed_files=%d failed_quality=%d failed_stages=%d failed_diagnostics=%d quarantined=%d skipped=%d"
	diagnosticMissingResult      = "diagnostic: index result is missing"
	diagnosticEncodeSummaryError = "diagnostic: encode summary: %w"
	diagnosticCreateSummaryError = "diagnostic: create summary: %w"
	diagnosticWriteSummaryError  = "diagnostic: write summary: %w"
	diagnosticPrintSummaryError  = "diagnostic: print summary: %w"
	diagnosticSummaryOutput      = "SUMMARY_JSON=%s\n"
)

type resultSummary struct {
	AnalysisConfig                                diagnosticAnalysisConfig
	Worker                                        *indexprep.WorkerResourceUsage
	HeapProcess                                   string
	ElapsedMS                                     int64
	Error                                         string
	IndexTimeout                                  bool
	Files, Nodes, Edges, ResolverPasses           int
	IndexDurationMS                               int64
	Quality                                       any
	FailedFiles                                   []string
	FileErrors                                    []indexer.IndexError
	QuarantinedFiles, SkippedFiles                int
	HeapAllocBytes, HeapSysBytes, TotalAllocBytes uint64
	OutputBytes                                   int64
}

// diagnosticCompletionError is the command's single strict acceptance policy.
// Parse errors, disabled stages and conservative value-flow gaps remain diagnostic
// evidence; failed operations and omitted source files cannot become a successful run.
func diagnosticCompletionError(result *indexer.IndexResult) error {
	if result == nil {
		return errors.New(diagnosticMissingResult)
	}
	failedStages := 0
	for _, statuses := range result.Quality.StageStatuses {
		failedStages += statuses[basetypes.StageStatusFailed]
	}
	failedDiagnostics := 0
	for _, code := range []string{
		basetypes.DiagnosticReadFailed, basetypes.DiagnosticExtractionFailed,
		basetypes.DiagnosticParserCrashed, basetypes.DiagnosticParserPanicked, basetypes.DiagnosticParserTimeout,
		basetypes.DiagnosticGraphWriteFailed, basetypes.DiagnosticBindingWriteFailed, basetypes.DiagnosticBindingLookupFailed,
	} {
		failedDiagnostics += result.Quality.DiagnosticCounts[code]
	}
	failedQuality := result.Quality.FileStatuses[basetypes.StageStatusFailed]
	if len(result.FailedFiles) == 0 && failedQuality == 0 && failedStages == 0 && failedDiagnostics == 0 && result.QuarantinedFiles == 0 && result.SkippedFiles == 0 {
		return nil
	}
	return fmt.Errorf(diagnosticIncompleteFormat, len(result.FailedFiles), failedQuality, failedStages, failedDiagnostics, result.QuarantinedFiles, result.SkippedFiles)
}

// buildDiagnosticSummary preserves all native diagnostics and resource scope even on acceptance failure.
func buildDiagnosticSummary(result indexprep.Result, config diagnosticAnalysisConfig, elapsed time.Duration, err error) resultSummary {
	runtime.GC()
	var memory runtime.MemStats
	runtime.ReadMemStats(&memory)
	summary := resultSummary{AnalysisConfig: config, Worker: result.Worker, HeapProcess: diagnosticHeapProcess,
		ElapsedMS: elapsed.Milliseconds(), IndexTimeout: errors.Is(err, indexprep.ErrIndexTimeout),
		HeapAllocBytes: memory.HeapAlloc, HeapSysBytes: memory.HeapSys, TotalAllocBytes: memory.TotalAlloc}
	if err != nil {
		summary.Error = err.Error()
	}
	if result.Index != nil {
		index := result.Index
		summary.Files, summary.Nodes, summary.Edges = index.FileCount, index.NodeCount, index.EdgeCount
		summary.ResolverPasses, summary.IndexDurationMS = index.ResolverPassCount, index.DurationMs
		summary.Quality, summary.FailedFiles, summary.FileErrors = index.Quality, index.FailedFiles, index.Errors
		summary.QuarantinedFiles, summary.SkippedFiles = index.QuarantinedFiles, index.SkippedFiles
	}
	return summary
}

// writeDiagnosticSummary writes evidence before the caller chooses its exit status.
func writeDiagnosticSummary(path string, summary resultSummary, stdout io.Writer) error {
	payload, err := json.Marshal(summary)
	if err != nil {
		return fmt.Errorf(diagnosticEncodeSummaryError, err)
	}
	file, err := os.Create(path)
	if err != nil {
		return fmt.Errorf(diagnosticCreateSummaryError, err)
	}
	_, writeErr := file.Write(append(payload, '\n'))
	if err := errors.Join(writeErr, file.Close()); err != nil {
		return fmt.Errorf(diagnosticWriteSummaryError, err)
	}
	_, err = fmt.Fprintf(stdout, diagnosticSummaryOutput, payload)
	if err != nil {
		return fmt.Errorf(diagnosticPrintSummaryError, err)
	}
	return nil
}
