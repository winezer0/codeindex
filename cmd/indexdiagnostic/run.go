package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/winezer0/codeindex/indexprep"
	"github.com/winezer0/codeindex/indexprogress"
)

const (
	diagnosticUsage             = "usage: indexdiagnostic root output cpu-profile heap-profile event-log summary-json"
	diagnosticInspectIndexError = "diagnostic: inspect index artifact: %w"
)

type diagnosticPaths struct{ root, output, cpu, heap, events, summary string }

// parseDiagnosticPaths validates the command boundary without starting profiles or indexing.
func parseDiagnosticPaths(arguments []string) (diagnosticPaths, error) {
	if len(arguments) != 6 {
		return diagnosticPaths{}, errors.New(diagnosticUsage)
	}
	return diagnosticPaths{root: arguments[0], output: arguments[1], cpu: arguments[2], heap: arguments[3], events: arguments[4], summary: arguments[5]}, nil
}

// runDiagnostic preserves partial artifacts, then reports strict acceptance and evidence failures.
// Index preparation deliberately returns partial graphs. A nil operation error is
// not a complete-run proof (TestDiagnosticRejectsFileFailureAcrossProcessModes).
func runDiagnostic(ctx context.Context, arguments []string) (runErr error) {
	paths, err := parseDiagnosticPaths(arguments)
	if err != nil {
		return err
	}
	options, err := indexprep.WorkerOptionsFromEnvironment()
	if err != nil {
		return err
	}
	request, analysisConfig, err := diagnosticRequest(paths.root, os.Getenv(diagnosticNoSemanticEnvironment))
	if err != nil {
		return err
	}
	artifacts, err := startDiagnosticArtifacts(paths, options.Enabled, os.Stderr)
	if err != nil {
		return err
	}
	defer func() { runErr = errors.Join(runErr, artifacts.Close()) }()
	request.OutputPath, request.Staging = paths.output, indexprep.StagingNew
	request.IndexConfig.ProgressPublisher = indexprogress.NewPublisher(artifacts.record)
	started := time.Now()
	result, indexErr := indexprep.GenerateWithWorker(ctx, request, options)
	elapsed := time.Since(started)
	runErr = errors.Join(indexErr, diagnosticCompletionError(result.Index), artifacts.Close())
	summary := buildDiagnosticSummary(result, analysisConfig, elapsed, runErr)
	if info, statErr := os.Stat(paths.output); statErr == nil {
		summary.OutputBytes = info.Size()
	} else {
		runErr = errors.Join(runErr, fmt.Errorf(diagnosticInspectIndexError, statErr))
	}
	runErr = errors.Join(runErr, writeDiagnosticHeap(paths.heap))
	if runErr != nil {
		summary.Error = runErr.Error()
	}
	return errors.Join(runErr, writeDiagnosticSummary(paths.summary, summary, os.Stdout))
}
