package workspace

import (
	"context"
	"errors"
	"fmt"

	"github.com/winezer0/codeindex/indexer"
	codequery "github.com/winezer0/codeindex/tools/queryserv"
	"github.com/winezer0/codeindex/tools/toolscontract"

	graphapp "github.com/winezer0/codeindex/projectindex"
)

// OpenProject prepares a project and publishes its resource owner atomically.
func (s *State) OpenProject(ctx context.Context, options OpenOptions, progress func(string)) (err error) {
	s.taskMu.Lock()
	if s.closing.Load() {
		s.taskMu.Unlock()
		return ErrWorkspaceClosed
	}
	s.taskWorkers.Add(1)
	s.taskMu.Unlock()
	defer s.taskWorkers.Done()
	if s.projectIndexes == nil || s.graphIndexes == nil {
		return fmt.Errorf("project index services are unavailable")
	}
	mode, err := projectMode(options.Action)
	if err != nil {
		return err
	}
	var previousConnection *projectConnectionSnapshot
	detachedForTask := false
	defer func() {
		if previousConnection == nil || !detachedForTask || err == nil {
			return
		}
		if restoreErr := s.restoreProjectConnection(*previousConnection); restoreErr != nil {
			err = errors.Join(err, fmt.Errorf("restore project connection: %w", restoreErr))
		}
	}()
	result, err := s.projectIndexes.PrepareProject(ctx, graphapp.ProjectRequest{
		InputPath: options.Root, Mode: mode, IncludeTestFiles: options.IncludeTestFiles, SemanticConfig: options.SemanticConfig,
		Progress: progress, IndexProgress: projectProgress(options.Progress),
		BeforeMutation: func(path string) error {
			previousConnection = s.projectConnectionSnapshot(path)
			detached := s.detachIndexForRebuild(path)
			if detached == nil {
				return nil
			}
			detachedForTask = true
			return detached()
		},
		BeforePublish: s.beforeIndexPublish,
		Publish: func(ctx context.Context, publish func() error) error {
			if options.task != nil {
				return options.task.publish(ctx, publish)
			}
			return publish()
		},
	})
	if err != nil {
		return err
	}
	if progress != nil {
		progress("opening")
	}
	prepared, err := s.graphIndexes.Load(ctx, result.Root, options.IncludeTestFiles)
	if err != nil {
		return err
	}
	if prepared.Path != result.Path {
		return prepared.Close(fmt.Errorf("prepared index path %q does not match project path %q", prepared.Path, result.Path))
	}
	if result.Preparation != nil {
		prepared.Preparation = result.Preparation
	}
	var stats toolscontract.GraphStats
	if prepared.Queries == nil {
		return prepared.Close(toolscontract.ErrCapabilityUnavailable)
	}
	err = prepared.Queries.WithService(ctx, func(service *codequery.Service) error {
		var err error
		stats, err = service.QueryStatistics(ctx, toolscontract.StatsQuery{})
		return err
	})
	if err != nil || stats.TotalNodes == 0 {
		if err == nil {
			err = fmt.Errorf("code index contains no nodes")
		}
		return prepared.Close(err)
	}
	s.mu.Lock()
	previousPrepared := s.prepared
	s.root, s.dbPath = result.Root, result.Path
	s.prepared = prepared
	s.includeTestFiles = options.IncludeTestFiles
	s.mu.Unlock()
	if progress != nil {
		progress("ready")
	}
	return closeWorkspaceIndex(previousPrepared)
}

func projectMode(action IndexAction) (graphapp.ProjectMode, error) {
	switch action {
	case IndexActionLoad:
		return graphapp.ProjectModeLoad, nil
	case IndexActionAuto:
		return graphapp.ProjectModeAuto, nil
	case IndexActionRebuild:
		return graphapp.ProjectModeRebuild, nil
	default:
		return "", fmt.Errorf("unsupported index action %q", action)
	}
}

func projectProgress(progress func(indexer.IndexProgress)) func(graphapp.IndexProgress) {
	if progress == nil {
		return nil
	}
	return func(value graphapp.IndexProgress) {
		progress(indexer.IndexProgress{
			Phase: value.Phase, Completed: value.Completed, Total: value.Total,
			Workers: value.Workers, Elapsed: value.Elapsed,
		})
	}
}
