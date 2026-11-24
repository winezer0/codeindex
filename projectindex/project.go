package projectindex

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	graphdomain "github.com/winezer0/codeindex/projectindex/domain"
	"github.com/winezer0/codeindex/projectindex/indexpath"
)

// ProjectMode selects the project-index lifecycle policy.
type ProjectMode string

const (
	ProjectModeLoad                  ProjectMode = "load"
	ProjectModeAuto                  ProjectMode = "auto"
	ProjectModeRebuild               ProjectMode = "rebuild"
	ProjectModeEnsure                ProjectMode = "ensure"
	ProjectModeCreateMissing         ProjectMode = "create_missing"
	createOnlyPublicationUnavailable             = "graphindex: create-only publication is unavailable"
	invalidCreationRoot                          = "graphindex: index creation requires an existing code directory"
)

const inspectCreationRootError = "graphindex: inspect creation root: %w"

// Preparation phases identify lifecycle observations without filesystem locations.
const (
	ProgressResolving  = "resolving"
	ProgressIndexing   = "indexing"
	ProgressRemoving   = "removing"
	ProgressPublishing = "publishing"
)

// SemanticConfig selects the optional semantic providers used while indexing.
type SemanticConfig struct {
	EnableLSP                    bool `json:"enable_lsp"`
	EnableSCIP                   bool `json:"enable_scip"`
	EnableTSTypes                bool `json:"enable_ts_types"`
	EnableGoAnalysis             bool `json:"enable_go_analysis"`
	EnableStdlibCallableFallback bool `json:"enable_stdlib_callable_fallback"`
}

// IndexProgress describes one indexing phase without exposing an indexer implementation.
type IndexProgress struct {
	Phase     string
	Completed int
	Total     int
	Workers   int
	Elapsed   time.Duration
}

// ProjectRequest contains one project preparation request.
type ProjectRequest struct {
	InputPath        string
	Mode             ProjectMode
	IncludeTestFiles bool
	// ExcludePatterns uses CodeIndex .gitignore-style patterns relative to InputPath.
	ExcludePatterns           []string
	OverrideBuiltinExclusions bool
	SemanticConfig            SemanticConfig
	Progress                  func(string)
	IndexProgress             func(IndexProgress)
	BeforeMutation            func(string) error
	BeforePublish             func()
	Publish                   func(context.Context, func() error) error
}

// ProjectResult identifies the prepared project index.
type ProjectResult struct {
	Root        string
	Path        string
	Mode        ProjectMode
	Action      graphdomain.Action
	Preparation *graphdomain.PreparationDiagnostics
}

// ProjectBuild contains inputs for generating or updating a staged index.
type ProjectBuild struct {
	Root             string
	SourcePath       string
	OutputPath       string
	IncludeTestFiles bool
	// ExcludePatterns is applied while indexing the staged project database.
	ExcludePatterns           []string
	OverrideBuiltinExclusions bool
	SemanticConfig            SemanticConfig
	Progress                  func(IndexProgress)
}

// ProjectDependencies isolate generation and filesystem publication.
type ProjectDependencies struct {
	Stat           func(string) (os.FileInfo, error)
	Validate       func(context.Context, string) error
	StagedPath     func(string) (string, func(), error)
	Generate       func(context.Context, ProjectBuild) (graphdomain.PreparationDiagnostics, error)
	Update         func(context.Context, ProjectBuild) (graphdomain.PreparationDiagnostics, error)
	Publish        func(string, string) error
	PublishMissing func(string, string) error
}

// ProjectService owns load, rebuild, update, and publication decisions.
type ProjectService struct{ dependencies ProjectDependencies }

// NewProjectService creates a project-index lifecycle service.
func NewProjectService(dependencies ProjectDependencies) (*ProjectService, error) {
	if dependencies.Stat == nil || dependencies.Validate == nil || dependencies.StagedPath == nil ||
		dependencies.Generate == nil || dependencies.Update == nil || dependencies.Publish == nil {
		return nil, fmt.Errorf("graphindex: complete project dependencies are required")
	}
	return &ProjectService{dependencies: dependencies}, nil
}

// PrepareProject makes one project index ready for opening.
func (service *ProjectService) PrepareProject(ctx context.Context, request ProjectRequest) (ProjectResult, error) {
	if service == nil {
		return ProjectResult{}, fmt.Errorf("graphindex: project service is required")
	}
	if request.Mode != ProjectModeLoad && request.Mode != ProjectModeAuto && request.Mode != ProjectModeRebuild && request.Mode != ProjectModeEnsure && request.Mode != ProjectModeCreateMissing {
		return ProjectResult{}, fmt.Errorf("graphindex: unsupported project mode %q", request.Mode)
	}
	service.progress(request, ProgressResolving)
	root, path, err := service.resolve(request)
	if err != nil {
		return ProjectResult{}, err
	}
	if request.Mode == ProjectModeCreateMissing {
		info, rootErr := service.dependencies.Stat(root)
		if rootErr != nil {
			return ProjectResult{}, fmt.Errorf(inspectCreationRootError, rootErr)
		}
		if !info.IsDir() {
			return ProjectResult{}, errors.New(invalidCreationRoot)
		}
	}
	result := ProjectResult{Root: root, Path: path, Mode: request.Mode, Action: graphdomain.ActionReused}
	_, statErr := service.dependencies.Stat(path)
	if errors.Is(statErr, os.ErrNotExist) && request.Mode == ProjectModeLoad {
		return ProjectResult{}, fmt.Errorf("graphindex: index does not exist; use auto or rebuild")
	}
	if statErr != nil && !errors.Is(statErr, os.ErrNotExist) {
		return ProjectResult{}, fmt.Errorf("graphindex: inspect index: %w", statErr)
	}
	rebuild := request.Mode == ProjectModeRebuild || errors.Is(statErr, os.ErrNotExist)
	update := false
	if (request.Mode == ProjectModeAuto || request.Mode == ProjectModeEnsure) && statErr == nil {
		if validateErr := service.dependencies.Validate(ctx, path); validateErr != nil {
			rebuild = true
		} else if request.Mode == ProjectModeAuto {
			update = true
		}
	}
	if !rebuild && !update {
		return result, ctx.Err()
	}
	if request.BeforeMutation != nil {
		if err := request.BeforeMutation(result.Path); err != nil {
			return ProjectResult{}, err
		}
	}
	if rebuild {
		result.Action = graphdomain.ActionGenerated
		service.progress(request, ProgressRemoving)
		diagnostics, buildErr := service.generateAndPublish(ctx, request, result)
		result.Preparation, err = &diagnostics, buildErr
	} else {
		diagnostics, buildErr := service.updateAndPublish(ctx, request, result)
		result.Preparation, err = &diagnostics, buildErr
	}
	return result, err
}

func (service *ProjectService) resolve(request ProjectRequest) (string, string, error) {
	absInput, err := filepath.Abs(request.InputPath)
	if err != nil {
		return "", "", fmt.Errorf("graphindex: resolve project root: %w", err)
	}
	root, path := absInput, indexpath.Path(absInput, request.IncludeTestFiles)
	info, statErr := service.dependencies.Stat(absInput)
	if statErr == nil && !info.IsDir() {
		if !indexpath.IsFileName(filepath.Base(absInput)) {
			return "", "", fmt.Errorf("graphindex: project path must be a code directory or supported database")
		}
		expectedTests := strings.EqualFold(filepath.Base(absInput), indexpath.IncludeTestsFileName)
		if expectedTests != request.IncludeTestFiles {
			return "", "", fmt.Errorf("graphindex: database does not match include_test_files")
		}
		root, path = filepath.Dir(absInput), absInput
	} else if statErr != nil && !errors.Is(statErr, os.ErrNotExist) {
		return "", "", fmt.Errorf("graphindex: inspect project path: %w", statErr)
	}
	return root, path, nil
}

// generateAndPublish retains partial-build diagnostics independently of publication success.
func (service *ProjectService) generateAndPublish(ctx context.Context, request ProjectRequest, result ProjectResult) (graphdomain.PreparationDiagnostics, error) {
	service.progress(request, ProgressIndexing)
	staged, cleanup, err := service.dependencies.StagedPath(result.Path)
	if err != nil {
		return graphdomain.PreparationDiagnostics{}, err
	}
	defer cleanup()
	build := ProjectBuild{Root: result.Root, OutputPath: staged, IncludeTestFiles: request.IncludeTestFiles, ExcludePatterns: append([]string(nil), request.ExcludePatterns...), OverrideBuiltinExclusions: request.OverrideBuiltinExclusions, SemanticConfig: request.SemanticConfig, Progress: request.IndexProgress}
	diagnostics, err := service.dependencies.Generate(ctx, build)
	if err != nil {
		return diagnostics, fmt.Errorf("graphindex: generate project: %w", err)
	}
	return diagnostics, service.publish(ctx, request, staged, result.Path)
}

// updateAndPublish returns the successful attempt's diagnostics when an update requires rebuilding.
func (service *ProjectService) updateAndPublish(ctx context.Context, request ProjectRequest, result ProjectResult) (graphdomain.PreparationDiagnostics, error) {
	service.progress(request, ProgressIndexing)
	staged, cleanup, err := service.dependencies.StagedPath(result.Path)
	if err != nil {
		return graphdomain.PreparationDiagnostics{}, err
	}
	defer cleanup()
	build := ProjectBuild{Root: result.Root, SourcePath: result.Path, OutputPath: staged, IncludeTestFiles: request.IncludeTestFiles, ExcludePatterns: append([]string(nil), request.ExcludePatterns...), OverrideBuiltinExclusions: request.OverrideBuiltinExclusions, SemanticConfig: request.SemanticConfig, Progress: request.IndexProgress}
	diagnostics, err := service.dependencies.Update(ctx, build)
	if err != nil {
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return diagnostics, err
		}
		service.progress(request, ProgressRemoving)
		return service.generateAndPublish(ctx, request, result)
	}
	return diagnostics, service.publish(ctx, request, staged, result.Path)
}

func (service *ProjectService) publish(ctx context.Context, request ProjectRequest, staged, path string) error {
	service.progress(request, ProgressPublishing)
	if request.BeforePublish != nil {
		request.BeforePublish()
	}
	publish := func() error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if request.Mode == ProjectModeCreateMissing {
			if service.dependencies.PublishMissing == nil {
				return errors.New(createOnlyPublicationUnavailable)
			}
			return service.dependencies.PublishMissing(staged, path)
		}
		return service.dependencies.Publish(staged, path)
	}
	if request.Publish != nil {
		return request.Publish(ctx, publish)
	}
	return publish()
}

func (service *ProjectService) progress(request ProjectRequest, stage string) {
	if request.Progress != nil {
		request.Progress(stage)
	}
}
