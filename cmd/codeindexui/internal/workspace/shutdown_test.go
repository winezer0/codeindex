package workspace

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/winezer0/codeindex/graph/graph_memory"
	graphapp "github.com/winezer0/codeindex/projectindex"
	codequery "github.com/winezer0/codeindex/tools/queryserv"
)

func TestShutdownWaitsForBorrowedIndexAndCanBeRetried(t *testing.T) {
	state := queryState(t, graph_memory.New())
	owner := state.prepared.Queries
	_, unlock, err := state.PinProjectQueries(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	var once sync.Once
	release := func() { once.Do(unlock) }
	defer release()
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Millisecond)
	defer cancel()
	if err := state.Shutdown(ctx); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("shutdown with pinned owner = %v", err)
	}
	if _, _, err := state.PinProjectQueries(t.Context()); !errors.Is(err, ErrWorkspaceClosed) {
		t.Fatalf("new query after shutdown = %v", err)
	}
	if _, err := state.StartProjectTask(t.TempDir(), IndexActionLoad, false, graphapp.SemanticConfig{}); !errors.Is(err, ErrWorkspaceClosed) {
		t.Fatalf("new task after shutdown = %v", err)
	}

	if err := state.CloseProject(); !errors.Is(err, ErrWorkspaceClosed) {
		t.Fatalf("project mutation after shutdown = %v", err)
	}
	release()
	ctx2, cancel2 := context.WithTimeout(t.Context(), time.Second)
	defer cancel2()
	if err := state.Shutdown(ctx2); err != nil {
		t.Fatal(err)
	}
	state.mu.RLock()
	if err := owner.WithService(t.Context(), func(*codequery.Service) error { return nil }); err == nil {
		t.Error("shutdown left the query session usable")
	}
	if state.prepared != nil || state.root != "" {
		t.Error("shutdown retained project resources")
	}
	state.mu.RUnlock()
	if err := state.Shutdown(ctx2); err != nil {
		t.Fatal(err)
	}
}

type waitingProjectService struct{ started chan struct{} }

func (s waitingProjectService) PrepareProject(ctx context.Context, _ graphapp.ProjectRequest) (graphapp.ProjectResult, error) {
	close(s.started)
	<-ctx.Done()
	return graphapp.ProjectResult{}, ctx.Err()
}

func TestShutdownCancelsProjectTask(t *testing.T) {
	state := newTestWorkspaceState(t)
	started := make(chan struct{})
	state.projectIndexes = waitingProjectService{started: started}
	task, err := state.StartProjectTask(t.TempDir(), IndexActionLoad, false, graphapp.SemanticConfig{})
	if err != nil {
		t.Fatal(err)
	}
	deadline, stop := context.WithTimeout(t.Context(), time.Second)
	defer stop()
	select {
	case <-started:
	case <-deadline.Done():
		t.Fatal("task did not start")
	}
	if err := state.Shutdown(deadline); err != nil {
		t.Fatal(err)
	}
	status, ok := state.ProjectTask(task.ID)
	if !ok || status.State != "cancelled" {
		t.Fatalf("shutdown task = %+v", status)
	}
}
