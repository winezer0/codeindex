package workspace

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"

	"github.com/winezer0/codeindex/indexer"
	"github.com/winezer0/codeindex/indexprogress"

	graphapp "github.com/winezer0/codeindex/projectindex"
)

// ErrProjectTaskActive rejects replacement while another project task is active.
var ErrProjectTaskActive = errors.New("a project task is already running")

const cancelSlowAfter = 30 * time.Second

const (
	cancelWaitingAfter = 5 * time.Second
	cancelWarningAfter = 60 * time.Second
)

// ProjectTaskStatus captures the browser-visible project task lifecycle.
type ProjectTaskStatus struct {
	ID                string                  `json:"id"`
	State             string                  `json:"state"`
	Stage             string                  `json:"stage,omitempty"`
	Root              string                  `json:"root"`
	Action            IndexAction             `json:"action"`
	IncludeTestFiles  bool                    `json:"include_test_files"`
	SemanticConfig    graphapp.SemanticConfig `json:"semantic_config"`
	StartedAt         time.Time               `json:"started_at"`
	FinishedAt        *time.Time              `json:"finished_at,omitempty"`
	CancelRequestedAt *time.Time              `json:"cancel_requested_at,omitempty"`
	LastProgressAt    *time.Time              `json:"last_progress_at,omitempty"`
	LastProgressPhase string                  `json:"last_progress_phase,omitempty"`
	CancelElapsedMs   int64                   `json:"cancel_elapsed_ms,omitempty"`
	CancelSlow        bool                    `json:"cancel_slow,omitempty"`
	Error             string                  `json:"error,omitempty"`
	Progress          *taskProgress           `json:"progress,omitempty"`
}

type taskProgress struct {
	Phase              string    `json:"phase,omitempty"`
	Operation          string    `json:"operation,omitempty"`
	Execution          int       `json:"execution,omitempty"`
	State              string    `json:"state,omitempty"`
	Completed          int       `json:"completed"`
	Total              int       `json:"total"`
	Unit               string    `json:"unit,omitempty"`
	Percent            *int      `json:"percent,omitempty"`
	ElapsedMs          int64     `json:"elapsed_ms"`
	OperationElapsedMs int64     `json:"operation_elapsed_ms"`
	OperationStartedAt time.Time `json:"-"`
	ETAMs              *int64    `json:"eta_ms,omitempty"`
	ETAConfidence      string    `json:"eta_confidence,omitempty"`
	Workers            int       `json:"workers,omitempty"`
}

type projectTask struct {
	mu                sync.RWMutex
	status            ProjectTaskStatus
	cancel            context.CancelFunc
	logger            *slog.Logger
	cancelSlowLogged  bool
	cancelWaitLogged  bool
	cancelWarnLogged  bool
	cancelMonitorDone chan struct{}
	publicError       func(string) string
	publishMu         sync.Mutex
	publishStarted    bool
}

func (t *projectTask) publish(ctx context.Context, publish func() error) error {
	t.publishMu.Lock()
	defer t.publishMu.Unlock()
	if err := ctx.Err(); err != nil {
		return err
	}
	t.mu.Lock()
	t.publishStarted = true
	t.mu.Unlock()
	return publish()
}

func (t *projectTask) startCancellationMonitor() {
	t.mu.Lock()
	if t.cancelMonitorDone != nil {
		t.mu.Unlock()
		return
	}
	done := make(chan struct{})
	t.cancelMonitorDone = done
	t.mu.Unlock()
	go func() {
		check := func() bool {
			status := t.Snapshot()
			if status.State != "cancelling" || status.CancelRequestedAt == nil {
				return false
			}
			elapsed := time.Since(*status.CancelRequestedAt)
			if elapsed >= cancelWaitingAfter && !t.markCancelWaitLogged() {
				t.logCancellation("project task cancellation waiting", status)
			}
			if elapsed >= cancelSlowAfter && !t.markCancelSlowLogged() {
				t.logCancellation("project task cancellation slow", status)
			}
			if elapsed >= cancelWarningAfter && !t.markCancelWarnLogged() {
				t.logCancellation("project task cancellation warning", status)
			}
			return true
		}
		// Evaluate overdue cancellation immediately instead of waiting for the first tick.
		if !check() {
			return
		}
		ticker := time.NewTicker(time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-done:
				return
			case <-ticker.C:
				if !check() {
					return
				}
			}
		}
	}()
}

func (t *projectTask) markCancelWaitLogged() bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.cancelWaitLogged {
		return true
	}
	t.cancelWaitLogged = true
	return false
}

func (t *projectTask) markCancelWarnLogged() bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.cancelWarnLogged {
		return true
	}
	t.cancelWarnLogged = true
	return false
}

func (t *projectTask) markCancelSlowLogged() bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.cancelSlowLogged {
		return true
	}
	t.cancelSlowLogged = true
	return false
}

func (t *projectTask) logCancellation(message string, status ProjectTaskStatus) {
	if t.logger == nil {
		return
	}
	t.logger.Warn(message,
		"task_id", status.ID,
		"root", status.Root,
		"action", status.Action,
		"stage", status.Stage,
		"phase", status.LastProgressPhase,
		"cancel_requested_at", status.CancelRequestedAt,
		"last_progress_at", status.LastProgressAt,
		"cancel_elapsed_ms", status.CancelElapsedMs,
		"state", status.State,
	)
}

// Snapshot returns the current project resources without constructing another query owner.
func (t *projectTask) Snapshot() ProjectTaskStatus {
	t.mu.Lock()
	status := t.status
	now := time.Now().UTC()
	if status.CancelRequestedAt != nil {
		end := now
		if status.FinishedAt != nil {
			end = *status.FinishedAt
		}
		status.CancelElapsedMs = end.Sub(*status.CancelRequestedAt).Milliseconds()
		status.CancelSlow = status.State == "cancelling" && end.Sub(*status.CancelRequestedAt) >= cancelSlowAfter
	}
	if status.FinishedAt == nil && status.Progress != nil && (status.Progress.State == string(indexprogress.StateStarted) || status.Progress.State == string(indexprogress.StateRunning)) {
		progress := *status.Progress
		progress.ElapsedMs = now.Sub(status.StartedAt).Milliseconds()
		if !progress.OperationStartedAt.IsZero() {
			progress.OperationElapsedMs = now.Sub(progress.OperationStartedAt).Milliseconds()
		}
		status.Progress = &progress
	}
	t.mu.Unlock()
	if t.publicError != nil {
		status.Error = t.publicError(status.Error)
	}
	return status
}

func (t *projectTask) setStage(stage string) {
	t.mu.Lock()
	if t.status.State == "cancelling" || t.status.State == "cancelled" || t.status.State == "succeeded" || t.status.State == "failed" {
		t.mu.Unlock()
		return
	}
	previousStage := t.status.Stage
	if t.status.State == "queued" {
		t.status.State = "running"
	}
	t.status.Stage = stage
	now := time.Now().UTC()
	t.status.LastProgressAt = &now
	t.status.LastProgressPhase = stage
	if stage == "opening" || stage == "ready" {
		t.status.Progress = &taskProgress{Phase: stage, ElapsedMs: time.Since(t.status.StartedAt).Milliseconds()}
	}
	id := t.status.ID
	t.mu.Unlock()
	if previousStage != stage && t.logger != nil {
		t.logger.Info("project task stage changed", "task_id", id, "stage", stage)
	}
}

// setIndexProgress records the current operation without combining unrelated phase counts.
func (t *projectTask) setIndexProgress(progress indexer.IndexProgress) {
	t.mu.Lock()
	terminalEvent := progress.State == indexprogress.StateCompleted || progress.State == indexprogress.StateFailed || progress.State == indexprogress.StateCancelled
	if t.status.State == "cancelled" || t.status.State == "succeeded" || t.status.State == "failed" || (t.status.State == "cancelling" && !terminalEvent) {
		t.mu.Unlock()
		return
	}
	previousOperation := ""
	previousExecution := 0
	operationStartedAt := time.Time{}
	if t.status.Progress != nil {
		previousOperation = t.status.Progress.Operation
		previousExecution = t.status.Progress.Execution
		operationStartedAt = t.status.Progress.OperationStartedAt
	}
	now := time.Now().UTC()
	if progress.State == indexprogress.StateStarted || previousOperation != progress.Operation || previousExecution != progress.Execution || operationStartedAt.IsZero() {
		operationStartedAt = now.Add(-progress.Elapsed)
	}
	if t.status.State == "queued" {
		t.status.State = "running"
	}
	t.status.Stage = taskStageForPhase(progress.Phase)
	t.status.LastProgressAt = &now
	t.status.LastProgressPhase = progress.Phase
	elapsed := time.Since(t.status.StartedAt)
	var etaMs *int64
	confidence := "low"
	percent := taskProgressPercent(progress)
	if progress.State == indexprogress.StateRunning && progress.Completed > 0 && progress.Total > progress.Completed && progress.Elapsed > 0 {
		eta := progress.Elapsed.Milliseconds() * int64(progress.Total-progress.Completed) / int64(progress.Completed)
		etaMs = &eta
		if progress.Total > 0 && progress.Completed*2 >= progress.Total {
			confidence = "medium"
		}
	}
	t.status.Progress = &taskProgress{
		Phase: progress.Phase, Operation: progress.Operation, Execution: progress.Execution, State: string(progress.State),
		Completed: progress.Completed, Total: progress.Total, Unit: progress.Unit, Percent: percent,
		ElapsedMs: elapsed.Milliseconds(), OperationElapsedMs: progress.Elapsed.Milliseconds(), ETAMs: etaMs,
		OperationStartedAt: operationStartedAt, ETAConfidence: confidence, Workers: progress.Workers,
	}
	id := t.status.ID
	t.mu.Unlock()
	if previousOperation != progress.Operation && t.logger != nil {
		t.logger.Info("project task index operation changed", "task_id", id, "phase", progress.Phase, "operation", progress.Operation, "execution", progress.Execution, "completed", progress.Completed, "total", progress.Total, "unit", progress.Unit, "workers", progress.Workers)
	}
}

func taskStageForPhase(phase string) string {
	if phase == indexprogress.PhaseDiscovery || phase == indexprogress.PhaseContext || phase == indexprogress.PhasePreparation {
		return "resolving"
	}
	if phase == indexprogress.PhasePublish {
		return "indexing"
	}
	return "indexing"
}

func taskProgressPercent(progress indexer.IndexProgress) *int {
	if progress.Total <= 0 {
		return nil
	}
	if progress.State == indexprogress.StateStarted {
		zero := 0
		return &zero
	}
	if progress.State == indexprogress.StateCompleted {
		full := 100
		return &full
	}
	if progress.State != indexprogress.StateRunning {
		return nil
	}
	value := progress.Completed * 100 / progress.Total
	if value > 99 {
		value = 99
	}
	return &value
}

func (t *projectTask) finish(state, message string) {
	t.mu.Lock()
	now := time.Now().UTC()
	t.status.State = state
	t.status.FinishedAt = &now
	t.status.Error = message
	if t.status.CancelRequestedAt != nil {
		t.status.CancelElapsedMs = now.Sub(*t.status.CancelRequestedAt).Milliseconds()
		t.status.CancelSlow = false
	}
	if t.cancelMonitorDone != nil {
		close(t.cancelMonitorDone)
		t.cancelMonitorDone = nil
	}
	if state == "cancelled" && t.status.Progress != nil {
		progress := *t.status.Progress
		progress.ETAMs = nil
		progress.ETAConfidence = ""
		t.status.Progress = &progress
	}
	id := t.status.ID
	startedAt := t.status.StartedAt
	stage := t.status.Stage
	t.mu.Unlock()
	if t.logger != nil {
		attrs := []any{"task_id", id, "state", state, "stage", stage, "duration_ms", time.Since(startedAt).Milliseconds()}
		finished := t.Snapshot()
		if finished.CancelRequestedAt != nil {
			attrs = append(attrs,
				"cancel_requested_at", finished.CancelRequestedAt,
				"finished_at", finished.FinishedAt,
				"cancel_elapsed_ms", finished.CancelElapsedMs,
				"last_progress_at", finished.LastProgressAt,
				"last_progress_phase", finished.LastProgressPhase,
			)
		}
		if message != "" {
			attrs = append(attrs, "error", message)
		}
		t.logger.Info("project task finished", attrs...)
	}
}
