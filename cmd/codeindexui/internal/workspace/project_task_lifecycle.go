package workspace

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/winezer0/codeindex/indexprep"
	graphapp "github.com/winezer0/codeindex/projectindex"
)

const (
	maxRetainedProjectTasks = 100
	projectTaskTimeout      = 30 * time.Minute
)

// StartProjectTask starts a single cancellable project preparation task.
func (s *State) StartProjectTask(root string, action IndexAction, includeTestFiles bool, semanticConfig graphapp.SemanticConfig) (ProjectTaskStatus, error) {
	if strings.TrimSpace(root) == "" {
		return ProjectTaskStatus{}, errors.New("root is required")
	}
	if action != IndexActionLoad && action != IndexActionAuto && action != IndexActionRebuild {
		return ProjectTaskStatus{}, fmt.Errorf("unsupported index action %q", action)
	}
	if _, err := filepathAbs(root); err != nil {
		return ProjectTaskStatus{}, err
	}
	s.taskMu.Lock()
	defer s.taskMu.Unlock()
	if s.closing.Load() {
		return ProjectTaskStatus{}, ErrWorkspaceClosed
	}
	if s.activeTask != "" {
		if task := s.tasks[s.activeTask]; task != nil {
			state := task.Snapshot().State
			if state == "queued" || state == "running" || state == "cancelling" {
				return ProjectTaskStatus{}, ErrProjectTaskActive
			}
		}
	}
	id := fmt.Sprintf("project-%d", time.Now().UnixNano())
	ctx, cancel := context.WithTimeout(context.Background(), projectTaskTimeout)
	task := &projectTask{status: ProjectTaskStatus{ID: id, State: "queued", Root: root, Action: action, IncludeTestFiles: includeTestFiles, SemanticConfig: semanticConfig, StartedAt: time.Now().UTC()}, cancel: cancel, logger: s.logger, publicError: s.publicError}
	s.tasks[id] = task
	s.activeTask = id
	s.pruneProjectTasksLocked()
	if s.logger != nil {
		s.logger.Info("project task started", "task_id", id, "root", root, "action", action, "include_test_files", includeTestFiles, "enable_lsp", semanticConfig.EnableLSP, "enable_scip", semanticConfig.EnableSCIP, "enable_ts_types", semanticConfig.EnableTSTypes, "enable_go_analysis", semanticConfig.EnableGoAnalysis, "enable_stdlib_callable_fallback", semanticConfig.EnableStdlibCallableFallback)
	}
	s.taskWorkers.Add(1)
	go s.runProjectTask(ctx, task)
	return task.Snapshot(), nil
}

func (s *State) runProjectTask(ctx context.Context, task *projectTask) {
	defer s.taskWorkers.Done()
	defer task.cancel()
	status := task.Snapshot()
	if err := ctx.Err(); err != nil {
		task.finish("cancelled", "project task cancelled")
		s.releaseProjectTask(task)
		return
	}
	err := s.OpenProject(ctx, OpenOptions{Root: status.Root, Action: status.Action, IncludeTestFiles: status.IncludeTestFiles, SemanticConfig: status.SemanticConfig, Progress: task.setIndexProgress, task: task}, task.setStage)
	if err != nil {
		state, message := projectTaskFailure(err)
		task.finish(state, message)
	} else {
		task.finish("succeeded", "")
	}
	s.releaseProjectTask(task)
}

func projectTaskFailure(err error) (state, message string) {
	switch {
	case errors.Is(err, context.Canceled):
		return "cancelled", "project task cancelled"
	case errors.Is(err, indexprep.ErrIndexTimeout):
		return "failed", "index preparation exceeded its own time budget"
	case errors.Is(err, context.DeadlineExceeded):
		return "failed", "enclosing project task deadline exceeded"
	default:
		return "failed", err.Error()
	}
}

func (s *State) releaseProjectTask(task *projectTask) {
	s.taskMu.Lock()
	if s.activeTask == task.Snapshot().ID {
		s.activeTask = ""
	}
	s.taskMu.Unlock()
}

// ProjectTask returns the status of a retained project task.
func (s *State) ProjectTask(id string) (ProjectTaskStatus, bool) {
	s.taskMu.RLock()
	task := s.tasks[id]
	s.taskMu.RUnlock()
	if task == nil {
		return ProjectTaskStatus{}, false
	}
	return task.Snapshot(), true
}

// CancelProjectTask requests cancellation before the publish commit boundary.
func (s *State) CancelProjectTask(id string) (ProjectTaskStatus, bool) {
	s.taskMu.RLock()
	task := s.tasks[id]
	s.taskMu.RUnlock()
	if task == nil {
		return ProjectTaskStatus{}, false
	}
	task.publishMu.Lock()
	defer task.publishMu.Unlock()
	task.mu.Lock()
	requested := false
	if !task.publishStarted && (task.status.State == "queued" || task.status.State == "running") {
		task.status.State = "cancelling"
		now := time.Now().UTC()
		task.status.CancelRequestedAt = &now
		if task.status.Progress != nil {
			progress := *task.status.Progress
			progress.ETAMs = nil
			progress.ETAConfidence = ""
			task.status.Progress = &progress
		}
		requested = true
	}
	task.mu.Unlock()
	if requested {
		if task.cancel != nil {
			task.cancel()
		}
		if s.logger != nil {
			status := task.Snapshot()
			s.logger.Info("project task cancel requested", "task_id", status.ID, "root", status.Root, "action", status.Action, "stage", status.Stage)
		}
	}
	return task.Snapshot(), true
}

func (s *State) pruneProjectTasksLocked() {
	for len(s.tasks) > maxRetainedProjectTasks {
		candidates := make([]ProjectTaskStatus, 0, len(s.tasks))
		for _, task := range s.tasks {
			status := task.Snapshot()
			if status.State == "succeeded" || status.State == "failed" || status.State == "cancelled" {
				candidates = append(candidates, status)
			}
		}
		if len(candidates) == 0 {
			return
		}
		sort.SliceStable(candidates, func(i, j int) bool {
			return candidates[i].StartedAt.Before(candidates[j].StartedAt)
		})
		delete(s.tasks, candidates[0].ID)
	}
}

// CurrentProjectTask returns the currently active project task.
func (s *State) CurrentProjectTask() (ProjectTaskStatus, bool) {
	s.taskMu.RLock()
	id := s.activeTask
	s.taskMu.RUnlock()
	if id == "" {
		return ProjectTaskStatus{}, false
	}
	return s.ProjectTask(id)
}

// filepathAbs is kept small so task creation validates the user input without
// starting a goroutine for an obviously invalid path.
func filepathAbs(value string) (string, error) {
	if value == "" {
		return "", errors.New("root is required")
	}
	return filepath.Abs(value)
}
