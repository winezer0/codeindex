package projectindex

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/winezer0/codeindex/indexprogress"
	graphdomain "github.com/winezer0/codeindex/projectindex/domain"
)

func TestProjectServiceSerializesIndexJobsAndReleasesSlot(t *testing.T) {
	root := t.TempDir()
	var active, maximum atomic.Int32
	started := make(chan struct{}, 2)
	release := make(chan struct{})
	service := newAdmissionTestService(t, 1, func(context.Context, ProjectBuild) (graphdomain.PreparationDiagnostics, error) {
		current := active.Add(1)
		defer active.Add(-1)
		for observed := maximum.Load(); current > observed && !maximum.CompareAndSwap(observed, current); observed = maximum.Load() {
		}
		started <- struct{}{}
		<-release
		return graphdomain.PreparationDiagnostics{}, nil
	})

	var eventsMu sync.Mutex
	var secondEvents []indexprogress.Event
	second := make(chan error, 1)
	go func() {
		_, err := service.PrepareProject(context.Background(), ProjectRequest{InputPath: root, Mode: ProjectModeRebuild,
			IndexProgress: func(event indexprogress.Event) {
				eventsMu.Lock()
				secondEvents = append(secondEvents, event)
				eventsMu.Unlock()
			}})
		second <- err
	}()
	<-started
	first := make(chan error, 1)
	go func() {
		_, err := service.PrepareProject(context.Background(), ProjectRequest{InputPath: root, Mode: ProjectModeRebuild})
		first <- err
	}()

	select {
	case <-started:
		t.Fatal("second index job started before the first released its slot")
	case <-time.After(40 * time.Millisecond):
	}
	close(release)
	if err := <-second; err != nil {
		t.Fatal(err)
	}
	if err := <-first; err != nil {
		t.Fatal(err)
	}
	if got := maximum.Load(); got != 1 {
		t.Fatalf("maximum concurrent index jobs = %d, want 1", got)
	}
	eventsMu.Lock()
	defer eventsMu.Unlock()
	admissionEvents := selectAdmissionEvents(secondEvents)
	if len(admissionEvents) != 2 || admissionEvents[0].State != indexprogress.StateStarted || admissionEvents[1].State != indexprogress.StateCompleted {
		t.Fatalf("slot admission lifecycle = %#v", secondEvents)
	}
}

func TestProjectServiceQueuedIndexJobCanBeCancelled(t *testing.T) {
	root := t.TempDir()
	started := make(chan struct{}, 1)
	release := make(chan struct{})
	var generated atomic.Int32
	service := newAdmissionTestService(t, 1, func(context.Context, ProjectBuild) (graphdomain.PreparationDiagnostics, error) {
		generated.Add(1)
		started <- struct{}{}
		<-release
		return graphdomain.PreparationDiagnostics{}, nil
	})
	first := make(chan error, 1)
	go func() {
		_, err := service.PrepareProject(context.Background(), ProjectRequest{InputPath: root, Mode: ProjectModeRebuild})
		first <- err
	}()
	<-started

	ctx, cancel := context.WithCancel(context.Background())
	var mu sync.Mutex
	var events []indexprogress.Event
	second := make(chan error, 1)
	go func() {
		_, err := service.PrepareProject(ctx, ProjectRequest{InputPath: root, Mode: ProjectModeRebuild,
			IndexProgress: func(event indexprogress.Event) {
				mu.Lock()
				events = append(events, event)
				mu.Unlock()
			}})
		second <- err
	}()
	cancel()
	if err := <-second; !errors.Is(err, context.Canceled) {
		t.Fatalf("queued job error = %v, want context cancellation", err)
	}
	close(release)
	if err := <-first; err != nil {
		t.Fatal(err)
	}
	if got := generated.Load(); got != 1 {
		t.Fatalf("generated jobs = %d, want only the admitted job", got)
	}
	mu.Lock()
	defer mu.Unlock()
	admissionEvents := selectAdmissionEvents(events)
	if len(admissionEvents) != 2 || admissionEvents[0].State != indexprogress.StateStarted || admissionEvents[1].State != indexprogress.StateCancelled {
		t.Fatalf("cancelled admission events = %#v", events)
	}
}

func selectAdmissionEvents(events []indexprogress.Event) []indexprogress.Event {
	selected := make([]indexprogress.Event, 0, 2)
	for _, event := range events {
		if event.Operation == indexprogress.OperationAcquireIndexSlot {
			selected = append(selected, event)
		}
	}
	return selected
}

func newAdmissionTestService(t *testing.T, limit int, generate func(context.Context, ProjectBuild) (graphdomain.PreparationDiagnostics, error)) *ProjectService {
	t.Helper()
	service, err := NewProjectService(ProjectDependencies{
		ValidateReady: func(context.Context, string) error { return nil },
		Stat:          os.Stat,
		Validate:      func(context.Context, string) error { return nil },
		StagedPath: func(indexPath string) (string, func(), error) {
			file, err := os.CreateTemp(filepath.Dir(indexPath), ".admission-*.sqlite")
			if err != nil {
				return "", nil, err
			}
			path := file.Name()
			_ = file.Close()
			return path, func() { _ = os.Remove(path) }, nil
		},
		Generate:               generate,
		Update:                 generate,
		Publish:                func(context.Context, string, string) error { return nil },
		MaxConcurrentIndexJobs: limit,
	})
	if err != nil {
		t.Fatal(err)
	}
	return service
}
