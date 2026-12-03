package workspace

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/winezer0/codeindex/indexer"
	"github.com/winezer0/codeindex/indexprep"
	"github.com/winezer0/codeindex/indexprogress"
	"github.com/winezer0/codeindex/tools/toolscontract"

	"github.com/winezer0/codeindex/cmd/codeindexui/internal/webtest"
	graphapp "github.com/winezer0/codeindex/projectindex"
	"github.com/winezer0/codeindex/projectindex/indexpath"
)

type lockedLogBuffer struct {
	mu  sync.RWMutex
	buf bytes.Buffer
}

// Write appends log data while holding the buffer lock.
func (b *lockedLogBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

// String returns a consistent snapshot of the captured log data.
func (b *lockedLogBuffer) String() string {
	b.mu.RLock()
	defer b.mu.RUnlock()
	return b.buf.String()
}

func TestStartProjectTaskRejectsConcurrentTask(t *testing.T) {
	state := newTestWorkspaceState(t)
	state.tasks["running"] = &projectTask{status: ProjectTaskStatus{ID: "running", State: "running"}}
	state.activeTask = "running"
	if _, err := state.StartProjectTask(t.TempDir(), IndexActionLoad, false, graphapp.SemanticConfig{}); err != ErrProjectTaskActive {
		t.Fatalf("startProjectTask() error = %v, want %v", err, ErrProjectTaskActive)
	}
}

func TestStartProjectTaskRejectsCancellingTask(t *testing.T) {
	state := newTestWorkspaceState(t)
	state.tasks["cancelling"] = &projectTask{status: ProjectTaskStatus{ID: "cancelling", State: "cancelling"}}
	state.activeTask = "cancelling"
	if _, err := state.StartProjectTask(t.TempDir(), IndexActionLoad, false, graphapp.SemanticConfig{}); err != ErrProjectTaskActive {
		t.Fatalf("startProjectTask() error = %v, want %v", err, ErrProjectTaskActive)
	}
}

func TestStartProjectTaskAllowedAfterCancelledTask(t *testing.T) {
	state := newTestWorkspaceState(t)
	state.tasks["cancelled"] = &projectTask{status: ProjectTaskStatus{ID: "cancelled", State: "cancelled"}}
	state.activeTask = "cancelled"
	task, err := state.StartProjectTask(t.TempDir(), IndexActionLoad, false, graphapp.SemanticConfig{})
	if err != nil {
		t.Fatal(err)
	}
	state.CancelProjectTask(task.ID)
	deadline := time.Now().Add(5 * time.Second)
	for {
		current, ok := state.ProjectTask(task.ID)
		if ok && (current.State == "succeeded" || current.State == "failed" || current.State == "cancelled") {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("new project task did not reach a terminal state: %+v", current)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestProjectTaskSnapshotIncludesLifecycle(t *testing.T) {
	task := &projectTask{status: ProjectTaskStatus{ID: "task", State: "queued", StartedAt: time.Now().UTC()}}
	task.setStage("indexing")
	if got := task.Snapshot(); got.State != "running" || got.Stage != "indexing" {
		t.Fatalf("running task snapshot = %+v", got)
	}
	task.finish("failed", "index failed")
	got := task.Snapshot()
	if got.FinishedAt == nil || got.Error != "index failed" || got.State != "failed" {
		t.Fatalf("finished task snapshot = %+v", got)
	}
}

func TestProjectTaskProgressCalculatesPercentAndEta(t *testing.T) {
	task := &projectTask{status: ProjectTaskStatus{ID: "task", State: "running", StartedAt: time.Now().Add(-10 * time.Second)}}
	task.setIndexProgress(indexer.IndexProgress{Phase: "phase1_parse", Operation: "parse_source_files", Execution: 2,
		State: indexprogress.StateRunning, Completed: 50, Total: 100, Unit: "files", Workers: 4, Elapsed: 10 * time.Second})
	progress := task.Snapshot().Progress
	if progress == nil || progress.Phase != "phase1_parse" || progress.Operation != "parse_source_files" || progress.Execution != 2 || progress.State != "running" || progress.Unit != "files" {
		t.Fatalf("task progress = %+v", progress)
	}
	if progress.Percent == nil || *progress.Percent != 50 {
		t.Fatalf("task progress percent = %v, want operation-local 50%%", progress.Percent)
	}
	if progress.ETAMs == nil || *progress.ETAMs <= 0 {
		t.Fatalf("task progress ETA = %v, want a positive estimate", progress.ETAMs)
	}
	if progress.ETAConfidence != "medium" {
		t.Fatalf("task progress confidence = %q, want medium", progress.ETAConfidence)
	}
}

func TestProjectTaskSnapshotAdvancesElapsedDuringSilentOperation(t *testing.T) {
	started := time.Now().Add(-3 * time.Second)
	task := &projectTask{status: ProjectTaskStatus{
		ID: "task", State: "running", StartedAt: started,
		Progress: &taskProgress{Phase: "phase3_resolver", Operation: "resolve_cross_repo", Execution: 1,
			State: "started", OperationStartedAt: started, Total: 0},
	}}
	status := task.Snapshot()
	if status.Progress == nil || status.Progress.ElapsedMs < 2500 || status.Progress.OperationElapsedMs < 2500 {
		t.Fatalf("silent operation elapsed times did not advance: %+v", status.Progress)
	}
	if status.Progress.Percent != nil || status.Progress.Total != 0 {
		t.Fatalf("unknown operation total was presented as a percentage: %+v", status.Progress)
	}
}

func TestProjectTaskKeepsFinalOperationCancellationEvent(t *testing.T) {
	task := &projectTask{status: ProjectTaskStatus{ID: "task", State: "cancelling", StartedAt: time.Now().Add(-time.Second)}}
	task.setIndexProgress(indexer.IndexProgress{Phase: "phase3_resolver", Operation: "resolve_cross_repo", Execution: 1,
		State: indexprogress.StateCancelled, Unit: "facts", Elapsed: time.Second})
	progress := task.Snapshot().Progress
	if progress == nil || progress.State != string(indexprogress.StateCancelled) || progress.Operation != "resolve_cross_repo" {
		t.Fatalf("terminal operation cancellation event was dropped: %+v", progress)
	}
}

func TestProjectTaskFailureDistinguishesTimeoutSource(t *testing.T) {
	for _, test := range []struct {
		name, state, message string
		err                  error
	}{
		{"cancelled", "cancelled", "project task cancelled", context.Canceled},
		{"index budget", "failed", "index preparation exceeded its own time budget", errors.Join(indexprep.ErrIndexTimeout, context.DeadlineExceeded)},
		{"outer deadline", "failed", "enclosing project task deadline exceeded", context.DeadlineExceeded},
		{"execution failure", "failed", "graph write failed", errors.New("graph write failed")},
	} {
		t.Run(test.name, func(t *testing.T) {
			state, message := projectTaskFailure(test.err)
			if state != test.state || message != test.message {
				t.Fatalf("projectTaskFailure()=(%q,%q), want (%q,%q)", state, message, test.state, test.message)
			}
		})
	}
}

func TestCancelProjectTaskRecordsRequestAndClearsETA(t *testing.T) {
	startedAt := time.Now().Add(-2 * time.Second)
	percent := 20
	eta := int64(8 * time.Second)
	cancelled := make(chan struct{})
	state := newTestWorkspaceState(t)
	state.tasks["task"] = &projectTask{
		status: ProjectTaskStatus{
			ID: "task", State: "running", Root: t.TempDir(), Action: IndexActionRebuild,
			StartedAt: startedAt, Progress: &taskProgress{Phase: "phase1_parse", Percent: &percent, ETAMs: &eta},
		},
		cancel: func() { close(cancelled) },
	}
	state.activeTask = "task"

	status, ok := state.CancelProjectTask("task")
	if !ok || status.State != "cancelling" || status.CancelRequestedAt == nil {
		t.Fatalf("cancel status = %+v, ok = %v", status, ok)
	}
	if status.Progress == nil || status.Progress.ETAMs != nil {
		t.Fatalf("cancel status retained ETA: %+v", status.Progress)
	}
	select {
	case <-cancelled:
	default:
		t.Fatal("cancel function was not invoked")
	}
}

func TestProjectTaskPublishRejectsCancelledContextBeforeCommit(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	task := &projectTask{status: ProjectTaskStatus{ID: "task", State: "running"}}
	published := false

	err := task.publish(ctx, func() error {
		published = true
		return nil
	})

	if !errors.Is(err, context.Canceled) {
		t.Fatalf("publish error = %v, want context.Canceled", err)
	}
	if published || task.publishStarted {
		t.Fatalf("cancelled task entered publish boundary: published=%t started=%t", published, task.publishStarted)
	}
}

func TestProjectTaskCancellationDoesNotInterruptCommittedPublish(t *testing.T) {
	entered := make(chan struct{})
	release := make(chan struct{})
	cancelled := make(chan struct{})
	task := &projectTask{
		status: ProjectTaskStatus{ID: "task", State: "running"},
		cancel: func() { close(cancelled) },
	}
	state := newTestWorkspaceState(t)
	state.tasks[task.status.ID] = task
	state.activeTask = task.status.ID

	publishDone := make(chan error, 1)
	go func() {
		publishDone <- task.publish(context.Background(), func() error {
			close(entered)
			<-release
			return nil
		})
	}()
	<-entered

	cancelDone := make(chan ProjectTaskStatus, 1)
	go func() {
		status, _ := state.CancelProjectTask(task.status.ID)
		cancelDone <- status
	}()
	select {
	case <-cancelDone:
		t.Fatal("cancellation completed before publish commit finished")
	case <-time.After(50 * time.Millisecond):
	}
	close(release)
	if err := <-publishDone; err != nil {
		t.Fatal(err)
	}
	status := <-cancelDone
	if status.State != "running" {
		t.Fatalf("late cancellation state = %q, want running", status.State)
	}
	select {
	case <-cancelled:
		t.Fatal("late cancellation interrupted committed publish")
	default:
	}
}

func TestProjectTaskCancellationBecomesTerminalAndReportsElapsedTime(t *testing.T) {
	requestedAt := time.Now().Add(-2 * time.Second)
	percent := 20
	eta := int64(5 * time.Second)
	task := &projectTask{status: ProjectTaskStatus{
		ID: "task", State: "cancelling", StartedAt: requestedAt.Add(-time.Second), CancelRequestedAt: &requestedAt,
		Progress: &taskProgress{Phase: "phase1_parse", Percent: &percent, ETAMs: &eta, ETAConfidence: "medium"},
	}}
	task.finish("cancelled", "project task cancelled")
	status := task.Snapshot()
	if status.State != "cancelled" || status.FinishedAt == nil || status.CancelElapsedMs <= 0 {
		t.Fatalf("cancelled status = %+v", status)
	}
	if status.Progress == nil || status.Progress.ETAMs != nil || status.Progress.ETAConfidence != "" {
		t.Fatalf("cancelled progress retained ETA: %+v", status.Progress)
	}
}

func TestProjectTaskSnapshotMarksSlowCancellation(t *testing.T) {
	requestedAt := time.Now().Add(-cancelSlowAfter - time.Second)
	task := &projectTask{status: ProjectTaskStatus{ID: "task", State: "cancelling", CancelRequestedAt: &requestedAt}}
	status := task.Snapshot()
	if !status.CancelSlow || status.CancelElapsedMs < cancelSlowAfter.Milliseconds() {
		t.Fatalf("slow cancellation status = %+v", status)
	}
}

func TestProjectTaskCancellationSlowIsLogged(t *testing.T) {
	var logs lockedLogBuffer
	requestedAt := time.Now().Add(-cancelSlowAfter - time.Second)
	task := &projectTask{
		logger: slog.New(slog.NewTextHandler(&logs, nil)),
		status: ProjectTaskStatus{ID: "task", State: "cancelling", CancelRequestedAt: &requestedAt},
	}
	task.startCancellationMonitor()
	defer task.finish("cancelled", "project task cancelled")

	deadline := time.Now().Add(3 * time.Second)
	for !strings.Contains(logs.String(), "project task cancellation slow") {
		if time.Now().After(deadline) {
			t.Fatalf("slow cancellation log not emitted: %q", logs.String())
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestStartProjectTaskRecordsIndexOptions(t *testing.T) {
	state := newTestWorkspaceState(t)
	semanticConfig := graphapp.SemanticConfig{EnableTSTypes: true}
	task, err := state.StartProjectTask(t.TempDir(), IndexActionLoad, true, semanticConfig)
	if err != nil {
		t.Fatal(err)
	}
	if !task.IncludeTestFiles {
		t.Fatal("project task did not retain include-test-files option")
	}
	if task.SemanticConfig != semanticConfig {
		t.Fatalf("project task semantic config = %+v, want %+v", task.SemanticConfig, semanticConfig)
	}
	state.CancelProjectTask(task.ID)
	deadline := time.Now().Add(5 * time.Second)
	for {
		current, ok := state.ProjectTask(task.ID)
		if ok && (current.State == "succeeded" || current.State == "failed" || current.State == "cancelled") {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("project task did not reach a terminal state: %+v", current)
		}
		time.Sleep(10 * time.Millisecond)
	}
	if state.prepared != nil {
		_ = state.prepared.Close(nil)
	}
}

func TestWorkspaceStateUsesSeparateTestFileIndex(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping workspace index integration test in short mode")
	}
	root := t.TempDir()
	webtest.WriteMinimalWorkspaceIndex(t, root)

	withoutTests := newTestWorkspaceState(t)
	if err := withoutTests.Open(context.Background(), root, true, false); err != nil {
		t.Fatal(err)
	}
	if withoutTests.dbPath != indexpath.Path(root, false) {
		t.Fatalf("excluded index path = %q", withoutTests.dbPath)
	}
	withoutProvider := withoutTests.prepared
	nodes, err := workspaceTestNodes(t, withoutTests, toolscontract.NodeCatalogRequest{CatalogPage: toolscontract.CatalogPage{Limit: 1000}})
	if err != nil {
		t.Fatal(err)
	}
	for _, node := range nodes {
		if node.FilePath == "main_test.go" {
			t.Fatal("excluded index contains test file")
		}
	}
	if err := withoutProvider.Close(nil); err != nil {
		t.Fatal(err)
	}

	withTests := newTestWorkspaceState(t)
	if err := withTests.Open(context.Background(), root, true, true); err != nil {
		t.Fatal(err)
	}
	defer withTests.prepared.Close(nil)
	if withTests.dbPath != indexpath.Path(root, true) {
		t.Fatalf("included index path = %q", withTests.dbPath)
	}
	nodes, err = workspaceTestNodes(t, withTests, toolscontract.NodeCatalogRequest{CatalogPage: toolscontract.CatalogPage{Limit: 1000}})
	if err != nil {
		t.Fatal(err)
	}
	foundTest := false
	for _, node := range nodes {
		if node.FilePath == "main_test.go" {
			foundTest = true
		}
	}
	if !foundTest {
		t.Fatal("included index does not contain test file")
	}
}

func TestResetDatabaseRemovesStaleIndexBeforeRebuild(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping workspace index rebuild integration test in short mode")
	}
	root := t.TempDir()
	webtest.WriteMinimalWorkspaceIndex(t, root)
	dbPath := indexpath.Path(root, false)
	for path, content := range map[string]string{dbPath: "stale", dbPath + "-wal": "", dbPath + "-shm": "stale"} {
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	state := newTestWorkspaceState(t)
	var stages []string
	if err := state.OpenProject(context.Background(), OpenOptions{Root: root, Action: IndexActionRebuild}, func(stage string) { stages = append(stages, stage) }); err != nil {
		t.Fatal(err)
	}
	defer state.prepared.Close(nil)
	if state.dbPath != dbPath {
		t.Fatalf("database path = %q, want %q", state.dbPath, dbPath)
	}
	if info, err := os.Stat(dbPath); err != nil || info.Size() <= int64(len("stale")) {
		t.Fatalf("rebuilt database info = %+v, error = %v", info, err)
	}
	if got := strings.Join(stages, ","); got != "resolving,removing,indexing,publishing,opening,ready" {
		t.Fatalf("rebuild stages = %q", got)
	}
}

func TestRebuildPreservesActiveIndexWhenGenerationFails(t *testing.T) {
	root := t.TempDir()
	webtest.WriteMinimalWorkspaceIndex(t, root)
	dbPath := indexpath.Path(root, false)
	original := []byte("existing-index")
	if err := os.WriteFile(dbPath, original, 0o600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	state := newTestWorkspaceState(t)
	if err := state.OpenProject(ctx, OpenOptions{Root: root, Action: IndexActionRebuild}, nil); err == nil {
		t.Fatal("rebuild with canceled context unexpectedly succeeded")
	}
	got, err := os.ReadFile(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(original) {
		t.Fatalf("failed rebuild replaced active index: got %q, want %q", got, original)
	}
}

func TestProjectTaskCancellationBeforePublishRestoresActiveIndex(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping project cancellation publication integration test in short mode")
	}
	root := t.TempDir()
	webtest.WriteMinimalWorkspaceIndex(t, root)
	state := newTestWorkspaceState(t)
	if err := state.OpenProject(context.Background(), OpenOptions{Root: root, Action: IndexActionRebuild}, nil); err != nil {
		t.Fatalf("initial rebuild: %v", err)
	}
	defer func() {
		if state.prepared != nil {
			_ = state.prepared.Close(nil)
		}
	}()

	entered := make(chan struct{})
	release := make(chan struct{})
	state.beforeIndexPublish = func() {
		close(entered)
		<-release
	}
	task, err := state.StartProjectTask(root, IndexActionRebuild, false, graphapp.SemanticConfig{})
	if err != nil {
		t.Fatal(err)
	}
	select {
	case <-entered:
	case <-time.After(30 * time.Second):
		t.Fatal("rebuild did not reach the pre-publication barrier")
	}
	status, ok := state.CancelProjectTask(task.ID)
	if !ok || status.State != "cancelling" {
		t.Fatalf("cancel status = %+v, ok = %v", status, ok)
	}
	close(release)

	deadline := time.Now().Add(30 * time.Second)
	for {
		status, _ = state.ProjectTask(task.ID)
		if status.State == "cancelled" {
			break
		}
		if status.State == "failed" || time.Now().After(deadline) {
			t.Fatalf("cancelled rebuild final status = %+v", status)
		}
		time.Sleep(20 * time.Millisecond)
	}
	if state.prepared == nil {
		t.Fatal("cancelled rebuild did not restore the active provider")
	}
	nodes, err := workspaceTestNodes(t, state, toolscontract.NodeCatalogRequest{CatalogPage: toolscontract.CatalogPage{Limit: 1000}})
	if err != nil {
		t.Fatalf("query restored provider: %v", err)
	}
	if len(nodes) == 0 {
		t.Fatal("restored provider contains no nodes")
	}
}

func TestProjectTaskCancellationDuringIncrementalUpdatePreservesActiveIndex(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping incremental cancellation publication integration test in short mode")
	}
	root := t.TempDir()
	webtest.WriteMinimalWorkspaceIndex(t, root)
	state := newTestWorkspaceState(t)
	if err := state.OpenProject(context.Background(), OpenOptions{Root: root, Action: IndexActionRebuild}, nil); err != nil {
		t.Fatalf("initial rebuild: %v", err)
	}
	defer func() {
		if state.prepared != nil {
			_ = state.prepared.Close(nil)
		}
	}()

	dbPath := state.dbPath
	before, err := os.ReadFile(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	entered := make(chan struct{})
	release := make(chan struct{})
	state.beforeIndexPublish = func() {
		close(entered)
		<-release
	}
	task, err := state.StartProjectTask(root, IndexActionAuto, false, graphapp.SemanticConfig{})
	if err != nil {
		t.Fatal(err)
	}
	select {
	case <-entered:
	case <-time.After(30 * time.Second):
		t.Fatal("incremental update did not reach the pre-publication barrier")
	}
	status, ok := state.CancelProjectTask(task.ID)
	if !ok || status.State != "cancelling" {
		t.Fatalf("cancel status = %+v, ok = %v", status, ok)
	}
	close(release)

	deadline := time.Now().Add(30 * time.Second)
	for {
		status, _ = state.ProjectTask(task.ID)
		if status.State == "cancelled" {
			break
		}
		if status.State == "failed" || time.Now().After(deadline) {
			t.Fatalf("incremental cancellation terminal status = %+v", status)
		}
		time.Sleep(10 * time.Millisecond)
	}
	after, err := os.ReadFile(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(after, before) {
		t.Fatal("incremental cancellation replaced the active code index")
	}
	entries, err := os.ReadDir(filepath.Dir(dbPath))
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), "."+filepath.Base(dbPath)+".rebuild-") {
			t.Fatalf("staged rebuild file was not cleaned up: %s", entry.Name())
		}
	}
}
