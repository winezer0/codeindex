package adapter

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/winezer0/codeindex/indexer"
	"github.com/winezer0/codeindex/indexprep"
	graphapp "github.com/winezer0/codeindex/projectindex"
	graphdomain "github.com/winezer0/codeindex/projectindex/domain"
)

// NewLocalProjectService creates the production project-index lifecycle service.
func NewLocalProjectService() (*graphapp.ProjectService, error) {
	return graphapp.NewProjectService(graphapp.ProjectDependencies{
		Stat: os.Stat, Validate: indexprep.ValidateAnalysisContract, StagedPath: stagedPath,
		Generate: generateProject, Update: updateProject, Publish: replaceAtomically, PublishMissing: publishMissing,
	})
}

// generateProject preserves native extraction diagnostics for the application owner.
func generateProject(ctx context.Context, build graphapp.ProjectBuild) (graphdomain.PreparationDiagnostics, error) {
	result, err := indexprep.Generate(ctx, generatorRequest(build))
	return projectPreparationDiagnostics(result.Index), err
}

// updateProject preserves partial extraction independently of the update's fatal error.
func updateProject(ctx context.Context, build graphapp.ProjectBuild) (graphdomain.PreparationDiagnostics, error) {
	if err := copyIndex(ctx, build.SourcePath, build.OutputPath); err != nil {
		return graphdomain.PreparationDiagnostics{}, err
	}
	result, err := indexprep.Update(ctx, generatorRequest(build))
	return projectPreparationDiagnostics(result.Index), err
}

// projectPreparationDiagnostics detaches native error details without exposing indexer DTOs to business code.
func projectPreparationDiagnostics(result *indexer.IndexResult) graphdomain.PreparationDiagnostics {
	if result == nil {
		return graphdomain.PreparationDiagnostics{}
	}
	diagnostics := graphdomain.PreparationDiagnostics{FailedFiles: append([]string(nil), result.FailedFiles...),
		Files: result.FileCount, Nodes: result.NodeCount, Edges: result.EdgeCount,
		QuarantinedFiles: result.QuarantinedFiles, SkippedFiles: result.SkippedFiles}
	for _, detail := range result.Errors {
		diagnostics.Errors = append(diagnostics.Errors, graphdomain.PreparationError{FilePath: detail.FilePath, Error: detail.Error})
	}
	diagnostics.Languages = make(map[string]int, len(result.Quality.LanguageStatuses))
	for language, statuses := range result.Quality.LanguageStatuses {
		for _, count := range statuses {
			diagnostics.Languages[language] += count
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
	if build.Progress != nil {
		request.IndexConfig.Progress = func(progress indexer.IndexProgress) {
			build.Progress(graphapp.IndexProgress{
				Phase: progress.Phase, Completed: progress.Completed, Total: progress.Total,
				Workers: progress.Workers, Elapsed: progress.Elapsed,
			})
		}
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
	source, err := os.Open(sourcePath)
	if err != nil {
		return err
	}
	defer source.Close()
	info, err := source.Stat()
	if err != nil {
		return err
	}
	destination, err := os.OpenFile(destinationPath, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, info.Mode().Perm())
	if err != nil {
		return err
	}
	defer destination.Close()
	buffer := make([]byte, 128*1024)
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		count, readErr := source.Read(buffer)
		if count > 0 {
			written, writeErr := destination.Write(buffer[:count])
			if writeErr != nil {
				return writeErr
			}
			if written != count {
				return io.ErrShortWrite
			}
		}
		if errors.Is(readErr, io.EOF) {
			break
		}
		if readErr != nil {
			return readErr
		}
	}
	return destination.Sync()
}

func replaceAtomically(staged, target string) error {
	for _, sidecar := range []string{target + "-wal", target + "-shm"} {
		if err := os.Remove(sidecar); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	backup := target + ".previous"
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
			_ = os.Rename(backup, target)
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
