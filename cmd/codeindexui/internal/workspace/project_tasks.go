package workspace

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"

	"github.com/winezer0/codeindex/indexer"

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
	Phase          string `json:"phase,omitempty"`
	Completed      int    `json:"completed"`
	Total          int    `json:"total"`
	Unit           string `json:"unit,omitempty"`
	Percent        *int   `json:"percent,omitempty"`
	ElapsedMs      int64  `json:"elapsed_ms"`
	PhaseElapsedMs int64  `json:"phase_elapsed_ms,omitempty"`
	ETAMs          *int64 `json:"eta_ms,omitempty"`
	ETAConfidence  string `json:"eta_confidence,omitempty"`
	Workers        int    `json:"workers,omitempty"`
}

type taskPhaseWeight struct {
	base   int
	weight int
}

const indexedProgressLimit = 95

var taskPhaseWeights = map[string]taskPhaseWeight{
	"phase0_pre_scan": {base: 0, weight: 3},
	"phase0_prepare":  {base: 3, weight: 2},
	"phase1_walk":     {base: 5, weight: 5},
	"phase1_parse":    {base: 10, weight: 60},
	"phase2_enrich":   {base: 70, weight: 10},
	"phase3_resolver": {base: 80, weight: 12},
	"drain_shadow":    {base: 92, weight: 8},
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
	if status.CancelRequestedAt != nil {
		end := time.Now().UTC()
		if status.FinishedAt != nil {
			end = *status.FinishedAt
		}
		status.CancelElapsedMs = end.Sub(*status.CancelRequestedAt).Milliseconds()
		status.CancelSlow = status.State == "cancelling" && end.Sub(*status.CancelRequestedAt) >= cancelSlowAfter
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
		percent := 98
		if stage == "ready" {
			percent = 100
		}
		t.status.Progress = &taskProgress{Phase: stage, Percent: &percent, ElapsedMs: time.Since(t.status.StartedAt).Milliseconds()}
	}
	id := t.status.ID
	t.mu.Unlock()
	if previousStage != stage && t.logger != nil {
		t.logger.Info("project task stage changed", "task_id", id, "stage", stage)
	}
}

// setIndexProgress records an indexer event and derives a weighted overall estimate.
func (t *projectTask) setIndexProgress(progress indexer.IndexProgress) {
	t.mu.Lock()
	if t.status.State == "cancelling" || t.status.State == "cancelled" || t.status.State == "succeeded" || t.status.State == "failed" {
		t.mu.Unlock()
		return
	}
	previousPhase := ""
	if t.status.Progress != nil {
		previousPhase = t.status.Progress.Phase
	}
	if t.status.State == "queued" {
		t.status.State = "running"
	}
	t.status.Stage = taskStageForPhase(progress.Phase)
	now := time.Now().UTC()
	t.status.LastProgressAt = &now
	t.status.LastProgressPhase = progress.Phase
	percent := taskProgressPercent(progress)
	elapsed := time.Since(t.status.StartedAt)
	var etaMs *int64
	confidence := "low"
	if percent != nil && *percent > 0 && elapsed >= time.Second {
		eta := elapsed.Milliseconds() * int64(100-*percent) / int64(*percent)
		etaMs = &eta
		if progress.Total > 0 && progress.Completed*2 >= progress.Total {
			confidence = "medium"
		}
	}
	unit := "steps"
	if progress.Phase == "phase1_parse" {
		unit = "files"
	}
	t.status.Progress = &taskProgress{
		Phase: progress.Phase, Completed: progress.Completed, Total: progress.Total,
		Unit: unit, Percent: percent, ElapsedMs: elapsed.Milliseconds(), PhaseElapsedMs: progress.Elapsed.Milliseconds(), ETAMs: etaMs,
		ETAConfidence: confidence, Workers: progress.Workers,
	}
	id := t.status.ID
	t.mu.Unlock()
	if previousPhase != progress.Phase && t.logger != nil {
		t.logger.Info("project task index phase changed", "task_id", id, "phase", progress.Phase, "completed", progress.Completed, "total", progress.Total, "workers", progress.Workers)
	}
}

func taskStageForPhase(phase string) string {
	if phase == "phase0_pre_scan" || phase == "phase0_prepare" {
		return "resolving"
	}
	return "indexing"
}

func taskProgressPercent(progress indexer.IndexProgress) *int {
	weight, ok := taskPhaseWeights[progress.Phase]
	if !ok {
		return nil
	}
	fraction := 0
	if progress.Total > 0 {
		fraction = progress.Completed * weight.weight / progress.Total
		if fraction > weight.weight {
			fraction = weight.weight
		}
	}
	value := (weight.base + fraction) * indexedProgressLimit / 100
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
