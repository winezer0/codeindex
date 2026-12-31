package projectindex

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/winezer0/codeindex/indexprogress"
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
const defaultMaxConcurrentIndexJobs = 1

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

// IndexProgress aliases the shared progress contract without exposing indexer internals.
type IndexProgress = indexprogress.Event

// ProjectRequest contains one project preparation request.
type ProjectRequest struct {
	InputPath        string
	Mode             ProjectMode
	IncludeTestFiles bool
	DataflowMode     DataflowMode
	// FullValueFlowEnabled selects an index-build capability. Changing it requires a replacement index.
	// It remains for compatibility with existing callers; new callers should set DataflowMode.
	FullValueFlowEnabled bool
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
	Root                 string
	Path                 string
	Mode                 ProjectMode
	Action               graphdomain.Action
	DataflowMode         DataflowMode
	BaseValueFlowEnabled bool
	FullValueFlowEnabled bool
	FullValueFlowStatus  string
	Preparation          *graphdomain.PreparationDiagnostics
}

// ProjectBuild contains inputs for generating or updating a staged index.
type ProjectBuild struct {
	Root                 string
	SourcePath           string
	OutputPath           string
	IncludeTestFiles     bool
	DataflowMode         DataflowMode
	FullValueFlowEnabled bool
	// ExcludePatterns is applied while indexing the staged project database.
	ExcludePatterns           []string
	OverrideBuiltinExclusions bool
	SemanticConfig            SemanticConfig
	ProgressPublisher         *indexprogress.Publisher
	// Progress remains available to custom legacy generators; native indexing uses ProgressPublisher.
	Progress func(IndexProgress)
}

// ProjectDependencies isolate generation and filesystem publication.
type ProjectDependencies struct {
	Stat     func(string) (os.FileInfo, error)
	Validate func(context.Context, string) error
	// ValidateRequest checks a published index against the requested build-time capabilities.
	ValidateRequest func(context.Context, string, ProjectRequest) error
	ValidateReady   func(context.Context, string) error
	// ValidateReadyRequest validates a staged artifact's structure and requested build-time capabilities.
	ValidateReadyRequest     func(context.Context, string, ProjectRequest) error
	ReadFullValueFlowStatus  func(context.Context, string) (string, error)
	ReadDataflowCapabilities func(context.Context, string) (DataflowCapabilities, error)
	StagedPath               func(string) (string, func(), error)
	Generate                 func(context.Context, ProjectBuild) (graphdomain.PreparationDiagnostics, error)
	Update                   func(context.Context, ProjectBuild) (graphdomain.PreparationDiagnostics, error)
	Publish                  func(context.Context, string, string) error
	PublishMissing           func(context.Context, string, string) error
	// MaxConcurrentIndexJobs bounds simultaneous generation and publication within this service instance.
	MaxConcurrentIndexJobs int
}

// ProjectService owns load, rebuild, update, and publication decisions.
type ProjectService struct {
	dependencies ProjectDependencies
	indexSlots   chan struct{}
}

// NewProjectService creates a project-index lifecycle service.
func NewProjectService(dependencies ProjectDependencies) (*ProjectService, error) {
	if dependencies.Stat == nil || dependencies.Validate == nil || dependencies.ValidateReady == nil || dependencies.StagedPath == nil ||
		dependencies.Generate == nil || dependencies.Update == nil || dependencies.Publish == nil {
		return nil, fmt.Errorf("graphindex: complete project dependencies are required")
	}
	limit := dependencies.MaxConcurrentIndexJobs
	if limit <= 0 {
		limit = defaultMaxConcurrentIndexJobs
	}
	return &ProjectService{dependencies: dependencies, indexSlots: make(chan struct{}, limit)}, nil
}

// PrepareProject makes one project index ready for opening.
func (service *ProjectService) PrepareProject(ctx context.Context, request ProjectRequest) (ProjectResult, error) {
	if service == nil {
		return ProjectResult{}, fmt.Errorf("graphindex: project service is required")
	}
	if request.Mode != ProjectModeLoad && request.Mode != ProjectModeAuto && request.Mode != ProjectModeRebuild && request.Mode != ProjectModeEnsure && request.Mode != ProjectModeCreateMissing {
		return ProjectResult{}, fmt.Errorf("graphindex: unsupported project mode %q", request.Mode)
	}
	dataflowMode, err := ResolveDataflowMode(request.DataflowMode, request.FullValueFlowEnabled)
	if err != nil {
		return ProjectResult{}, err
	}
	request.DataflowMode = dataflowMode
	request.FullValueFlowEnabled = dataflowMode == DataflowModeFull
	service.progress(request, ProgressResolving)
	publisher := indexprogress.NewPublisher(request.IndexProgress)
	resolveOperation := publisher.Start(indexprogress.PhasePreparation, indexprogress.OperationResolveIndexPath, indexprogress.UnitOperations, 1, 0)
	root, path, err := service.resolve(request)
	resolveOperation.Finish(err, boolToCount(err == nil))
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
	var releaseIndexSlot func()
	if request.Mode != ProjectModeLoad {
		releaseIndexSlot, err = service.acquireIndexSlot(ctx, publisher)
		if err != nil {
			return ProjectResult{}, err
		}
		defer releaseIndexSlot()
	}
	result := ProjectResult{Root: root, Path: path, Mode: request.Mode, Action: graphdomain.ActionReused, DataflowMode: request.DataflowMode}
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
		validateOperation := publisher.Start(indexprogress.PhasePreparation, indexprogress.OperationValidateIndex, indexprogress.UnitOperations, 1, 0)
		validateErr := error(nil)
		if service.dependencies.ValidateRequest != nil {
			validateErr = service.dependencies.ValidateRequest(ctx, path, request)
		} else {
			validateErr = service.dependencies.Validate(ctx, path)
		}
		if validateErr != nil {
			validateOperation.Finish(validateErr, 0)
			rebuild = true
		} else if request.Mode == ProjectModeAuto {
			validateOperation.Finish(nil, 1)
			update = true
		} else {
			validateOperation.Finish(nil, 1)
		}
	}
	if !rebuild && !update {
		if err := ctx.Err(); err != nil {
			return ProjectResult{}, err
		}
		return service.attachFullValueFlowStatus(ctx, result, request)
	}
	if request.BeforeMutation != nil {
		if err := request.BeforeMutation(result.Path); err != nil {
			return ProjectResult{}, err
		}
	}
	if rebuild {
		result.Action = graphdomain.ActionGenerated
		service.progress(request, ProgressRemoving)
		diagnostics, buildErr := service.generateAndPublish(ctx, request, result, publisher)
		result.Preparation, err = &diagnostics, buildErr
	} else {
		diagnostics, buildErr := service.updateAndPublish(ctx, request, result, publisher)
		result.Preparation, err = &diagnostics, buildErr
	}
	if err != nil {
		return result, err
	}
	return service.attachFullValueFlowStatus(ctx, result, request)
}

func (service *ProjectService) attachFullValueFlowStatus(ctx context.Context, result ProjectResult, request ProjectRequest) (ProjectResult, error) {
	if service.dependencies.ReadDataflowCapabilities != nil {
		capabilities, err := service.dependencies.ReadDataflowCapabilities(ctx, result.Path)
		if err != nil {
			return ProjectResult{}, err
		}
		result.BaseValueFlowEnabled = capabilities.BaseValueFlowEnabled
		result.FullValueFlowEnabled = capabilities.FullValueFlowEnabled
		result.FullValueFlowStatus = capabilities.FullValueFlowStatus
		result.DataflowMode = DataflowModeForCapabilities(capabilities.BaseValueFlowEnabled, capabilities.FullValueFlowEnabled)
		return result, nil
	}
	result.BaseValueFlowEnabled = request.DataflowMode != DataflowModeOff
	result.FullValueFlowEnabled = request.DataflowMode == DataflowModeFull
	if service.dependencies.ReadFullValueFlowStatus == nil {
		if request.FullValueFlowEnabled {
			result.FullValueFlowStatus = "unknown"
		} else {
			result.FullValueFlowStatus = "disabled"
		}
		return result, nil
	}
	status, err := service.dependencies.ReadFullValueFlowStatus(ctx, result.Path)
	if err != nil {
		return ProjectResult{}, err
	}
	result.FullValueFlowStatus = status
	return result, nil
}

// acquireIndexSlot waits for the service-wide index allowance without creating staged output.
func (service *ProjectService) acquireIndexSlot(ctx context.Context, publisher *indexprogress.Publisher) (func(), error) {
	operation := publisher.Start(indexprogress.PhasePreparation, indexprogress.OperationAcquireIndexSlot, indexprogress.UnitOperations, 1, 0)
	select {
	case service.indexSlots <- struct{}{}:
		operation.Finish(nil, 1)
		return func() { <-service.indexSlots }, nil
	case <-ctx.Done():
		operation.Finish(ctx.Err(), 0)
		return nil, ctx.Err()
	}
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
func (service *ProjectService) generateAndPublish(ctx context.Context, request ProjectRequest, result ProjectResult, publisher *indexprogress.Publisher) (graphdomain.PreparationDiagnostics, error) {
	service.progress(request, ProgressIndexing)
	indexOperation := publisher.Start(indexprogress.PhasePreparation, indexprogress.OperationProjectIndex, indexprogress.UnitOperations, 1, 0)
	staged, cleanup, err := service.dependencies.StagedPath(result.Path)
	if err != nil {
		indexOperation.Finish(err, 0)
		return graphdomain.PreparationDiagnostics{}, err
	}
	defer cleanup()
	build := ProjectBuild{Root: result.Root, OutputPath: staged, IncludeTestFiles: request.IncludeTestFiles,
		DataflowMode: request.DataflowMode, FullValueFlowEnabled: request.FullValueFlowEnabled, ExcludePatterns: append([]string(nil), request.ExcludePatterns...),
		OverrideBuiltinExclusions: request.OverrideBuiltinExclusions, SemanticConfig: request.SemanticConfig,
		ProgressPublisher: publisher, Progress: request.IndexProgress}
	diagnostics, err := service.dependencies.Generate(ctx, build)
	if err != nil {
		indexOperation.Finish(err, 0)
		return diagnostics, fmt.Errorf("graphindex: generate project: %w", err)
	}
	indexOperation.Finish(nil, 1)
	return diagnostics, service.publish(ctx, request, staged, result.Path, publisher)
}

// updateAndPublish returns the successful attempt's diagnostics when an update requires rebuilding.
func (service *ProjectService) updateAndPublish(ctx context.Context, request ProjectRequest, result ProjectResult, publisher *indexprogress.Publisher) (graphdomain.PreparationDiagnostics, error) {
	service.progress(request, ProgressIndexing)
	indexOperation := publisher.Start(indexprogress.PhasePreparation, indexprogress.OperationProjectIndex, indexprogress.UnitOperations, 1, 0)
	staged, cleanup, err := service.dependencies.StagedPath(result.Path)
	if err != nil {
		indexOperation.Finish(err, 0)
		return graphdomain.PreparationDiagnostics{}, err
	}
	defer cleanup()
	build := ProjectBuild{Root: result.Root, SourcePath: result.Path, OutputPath: staged, IncludeTestFiles: request.IncludeTestFiles,
		DataflowMode: request.DataflowMode, FullValueFlowEnabled: request.FullValueFlowEnabled, ExcludePatterns: append([]string(nil), request.ExcludePatterns...),
		OverrideBuiltinExclusions: request.OverrideBuiltinExclusions, SemanticConfig: request.SemanticConfig,
		ProgressPublisher: publisher, Progress: request.IndexProgress}
	diagnostics, err := service.dependencies.Update(ctx, build)
	if err != nil {
		indexOperation.Finish(err, 0)
		if !errors.Is(err, graphdomain.ErrRebuildRequired) {
			return diagnostics, err
		}
		service.progress(request, ProgressRemoving)
		return service.generateAndPublish(ctx, request, result, publisher)
	}
	indexOperation.Finish(nil, 1)
	return diagnostics, service.publish(ctx, request, staged, result.Path, publisher)
}

func (service *ProjectService) publish(ctx context.Context, request ProjectRequest, staged, path string, publisher *indexprogress.Publisher) error {
	service.progress(request, ProgressPublishing)
	publishOperation := publisher.Start(indexprogress.PhasePublish, indexprogress.OperationPublishIndex, indexprogress.UnitOperations, 1, 0)
	if request.BeforePublish != nil {
		request.BeforePublish()
	}
	publish := func() error {
		if err := ctx.Err(); err != nil {
			return err
		}
		validateErr := error(nil)
		if service.dependencies.ValidateReadyRequest != nil {
			validateErr = service.dependencies.ValidateReadyRequest(ctx, staged, request)
		} else {
			validateErr = service.dependencies.ValidateReady(ctx, staged)
		}
		if validateErr != nil {
			return validateErr
		}
		if request.Mode == ProjectModeCreateMissing {
			if service.dependencies.PublishMissing == nil {
				return errors.New(createOnlyPublicationUnavailable)
			}
			return service.dependencies.PublishMissing(ctx, staged, path)
		}
		return service.dependencies.Publish(ctx, staged, path)
	}
	if request.Publish != nil {
		err := request.Publish(ctx, publish)
		publishOperation.Finish(err, boolToCount(err == nil))
		return err
	}
	err := publish()
	publishOperation.Finish(err, boolToCount(err == nil))
	return err
}

func boolToCount(ok bool) int {
	if ok {
		return 1
	}
	return 0
}

func (service *ProjectService) progress(request ProjectRequest, stage string) {
	if request.Progress != nil {
		request.Progress(stage)
	}
}
