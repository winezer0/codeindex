package adapter

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/winezer0/codeindex/indexer"
	"github.com/winezer0/codeindex/indexprep"
	graphapp "github.com/winezer0/codeindex/projectindex"
	graphdomain "github.com/winezer0/codeindex/projectindex/domain"
)

// RunIndexWorkerMode dispatches the private indexing worker before the host parses its CLI flags.
func RunIndexWorkerMode(arguments []string, stdin io.Reader, stdout io.Writer) (bool, error) {
	return indexprep.RunWorkerMode(arguments, stdin, stdout)
}

// NewLocalProjectService creates the production project-index lifecycle service.
func NewLocalProjectService() (*graphapp.ProjectService, error) {
	return graphapp.NewProjectService(graphapp.ProjectDependencies{
		Stat:     os.Stat,
		Validate: indexprep.ValidateAnalysisContract,
		ValidateRequest: func(ctx context.Context, path string, request graphapp.ProjectRequest) error {
			return indexprep.ValidateAnalysisContractWithDataflowCapabilities(ctx, path,
				request.SemanticConfig.EnableStdlibCallableFallback,
				request.DataflowMode != graphapp.DataflowModeOff,
				request.DataflowMode == graphapp.DataflowModeFull)
		},
		ValidateReady: indexprep.ValidateArtifactReady,
		ValidateReadyRequest: func(ctx context.Context, path string, request graphapp.ProjectRequest) error {
			if err := indexprep.ValidateArtifactReady(ctx, path); err != nil {
				return err
			}
			return indexprep.ValidateAnalysisContractWithDataflowCapabilities(ctx, path,
				request.SemanticConfig.EnableStdlibCallableFallback,
				request.DataflowMode != graphapp.DataflowModeOff,
				request.DataflowMode == graphapp.DataflowModeFull)
		},
		ReadFullValueFlowStatus:  indexprep.ReadFullValueFlowStatus,
		ReadDataflowCapabilities: indexprep.ReadDataflowCapabilities,
		StagedPath:               stagedPath,
		Generate:                 generateProject, Update: updateProject, Publish: publishIndex, PublishMissing: publishNewIndex,
		MaxConcurrentIndexJobs: 1,
	})
}

// generateProject preserves native extraction diagnostics for the application owner.
func generateProject(ctx context.Context, build graphapp.ProjectBuild) (graphdomain.PreparationDiagnostics, error) {
	options, err := indexprep.WorkerOptionsFromEnvironment()
	if err != nil {
		return graphdomain.PreparationDiagnostics{}, err
	}
	request := generatorRequestForContext(ctx, build)
	request.Staging = indexprep.StagingNew
	result, err := indexprep.GenerateWithWorker(ctx, request, options)
	return projectPreparationDiagnostics(result), err
}

// updateProject preserves partial extraction independently of the update's fatal error.
func updateProject(ctx context.Context, build graphapp.ProjectBuild) (graphdomain.PreparationDiagnostics, error) {
	options, err := indexprep.WorkerOptionsFromEnvironment()
	if err != nil {
		return graphdomain.PreparationDiagnostics{}, err
	}
	request := generatorRequestForContext(ctx, build)
	request.Staging = indexprep.StagingCopied
	result, err := indexprep.UpdateWithWorker(ctx, request, build.SourcePath, options)
	return projectPreparationDiagnostics(result), err
}

// projectPreparationDiagnostics detaches native error details without exposing indexer DTOs to business code.
func projectPreparationDiagnostics(result indexprep.Result) graphdomain.PreparationDiagnostics {
	diagnostics := graphdomain.PreparationDiagnostics{}
	if result.Worker != nil {
		diagnostics.Worker = &graphdomain.PreparationWorkerUsage{Isolated: result.Worker.Isolated,
			CPUPercent: result.Worker.CPUPercent, MemoryCommitLimitBytes: result.Worker.MemoryCommitLimitBytes,
			GoMemorySoftLimitBytes: result.Worker.GoMemorySoftLimitBytes, PeakJobCommitBytes: result.Worker.PeakJobCommitBytes}
	}
	if result.Index == nil {
		return diagnostics
	}
	native := result.Index
	diagnostics.FailedFiles = append([]string(nil), native.FailedFiles...)
	diagnostics.Files, diagnostics.Nodes, diagnostics.Edges = native.FileCount, native.NodeCount, native.EdgeCount
	diagnostics.QuarantinedFiles, diagnostics.SkippedFiles = native.QuarantinedFiles, native.SkippedFiles
	for _, detail := range native.Errors {
		diagnostics.Errors = append(diagnostics.Errors, graphdomain.PreparationError{FilePath: detail.FilePath, Error: detail.Error})
	}
	if len(native.Quality.LanguageStatuses) > 0 {
		diagnostics.Languages = make(map[string]int, len(native.Quality.LanguageStatuses))
		for language, statuses := range native.Quality.LanguageStatuses {
			for _, count := range statuses {
				diagnostics.Languages[language] += count
			}
		}
	}
	return diagnostics
}

// generatorRequest maps UI/audit configuration onto the native CodeIndex writer contract.
func generatorRequest(build graphapp.ProjectBuild) indexprep.Request {
	request := indexprep.DefaultRequest(build.Root)
	request.OutputPath = build.OutputPath
	request.IndexConfig.ExcludeTests = !build.IncludeTestFiles
	request.IndexConfig.ExcludePatterns = append([]string(nil), build.ExcludePatterns...)
	request.IndexConfig.OverrideBuiltinExclusions = build.OverrideBuiltinExclusions
	request.IndexConfig.EnableLSP = build.SemanticConfig.EnableLSP
	request.IndexConfig.EnableSCIP = build.SemanticConfig.EnableSCIP
	request.IndexConfig.EnableTSTypes = build.SemanticConfig.EnableTSTypes
	request.IndexConfig.EnableGoAnalysis = build.SemanticConfig.EnableGoAnalysis
	request.IndexConfig.EnableStdlibCallableFallback = build.SemanticConfig.EnableStdlibCallableFallback
	mode := build.DataflowMode
	if mode == "" {
		if build.FullValueFlowEnabled {
			mode = graphapp.DataflowModeFull
		} else {
			mode = graphapp.DataflowModeBasic
		}
	}
	switch mode {
	case graphapp.DataflowModeOff:
		request.IndexConfig.DisableValueFlow = true
	case graphapp.DataflowModeFull:
		request.IndexConfig.ParserOptions = indexer.FullValueFlowBuildOptions()
	}
	request.IndexConfig.ProgressPublisher = build.ProgressPublisher
	return request
}

// generatorRequestForContext leaves one deadline owner when the caller already has
// a deadline no later than the native preparation budget.
func generatorRequestForContext(ctx context.Context, build graphapp.ProjectBuild) indexprep.Request {
	request := generatorRequest(build)
	if deadline, ok := ctx.Deadline(); ok && time.Until(deadline) <= request.Timeout {
		request.Timeout = 0
	}
	return request
}

func stagedPath(indexPath string) (string, func(), error) {
	file, err := os.CreateTemp(filepath.Dir(indexPath), "."+filepath.Base(indexPath)+".rebuild-*")
	if err != nil {
		return "", func() {}, fmt.Errorf("graphindex: create staged index: %w", err)
	}
	path := file.Name()
	if err := file.Close(); err != nil {
		_ = os.Remove(path)
		return "", func() {}, fmt.Errorf("graphindex: close staged index: %w", err)
	}
	if err := os.Remove(path); err != nil {
		return "", func() {}, fmt.Errorf("graphindex: prepare staged index: %w", err)
	}
	cleanup := func() {
		for _, candidate := range []string{path, path + "-wal", path + "-shm"} {
			_ = os.Remove(candidate)
		}
	}
	return path, cleanup, nil
}

func copyIndex(ctx context.Context, sourcePath, destinationPath string) error {
	return indexprep.CopyExistingIndex(ctx, sourcePath, destinationPath)
}

const previousIndexSuffix = ".previous"

// replaceAtomically publishes only closed artifacts and preserves uncheckpointed target data.
func replaceAtomically(staged, target string) error {
	if err := indexprep.ValidateArtifactReady(context.Background(), staged); err != nil {
		return err
	}
	if err := indexprep.ValidateArtifactReady(context.Background(), target); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	for _, sidecar := range []string{target + "-wal", target + "-shm"} {
		if err := os.Remove(sidecar); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	backup := target + previousIndexSuffix
	if err := os.Remove(backup); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	hadTarget := false
	if _, err := os.Stat(target); err == nil {
		if err := os.Rename(target, backup); err != nil {
			return err
		}
		hadTarget = true
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err := os.Rename(staged, target); err != nil {
		if hadTarget {
			return errors.Join(err, os.Rename(backup, target))
		}
		return err
	}
	if hadTarget {
		if err := os.Remove(backup); err != nil {
			rollbackErr := os.Remove(target)
			if rollbackErr == nil {
				rollbackErr = os.Rename(backup, target)
			}
			if rollbackErr != nil {
				return fmt.Errorf("graphindex: remove previous index: %w; rollback: %v", err, rollbackErr)
			}
			return fmt.Errorf("graphindex: remove previous index: %w", err)
		}
	}
	return nil
}
