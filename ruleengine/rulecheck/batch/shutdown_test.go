package batch

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/winezer0/codeindex/ruleengine/rule"
	"github.com/winezer0/codeindex/ruleengine/rulecheck"
)

// TestShutdownCancelsAndRejectsNewBatches verifies admission and worker cleanup together.
func TestShutdownCancelsAndRejectsNewBatches(t *testing.T) {
	started := make(chan struct{})
	manager := NewManager(func(ctx context.Context, _ *rule.Rule) (rulecheck.TestReport, error) {
		close(started)
		<-ctx.Done()
		return rulecheck.TestReport{}, ctx.Err()
	})
	entries := []rule.CatalogEntry{batchEntry("one", "rev", true)}
	targets := []Target{{ID: "one", Revision: "rev"}}
	run, err := manager.Start(entries, targets)
	if err != nil {
		t.Fatal(err)
	}
	<-started
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	if err := manager.Shutdown(ctx); err != nil {
		t.Fatal(err)
	}
	finished, ok := manager.Get(run.ID)
	if !ok || finished.State != StatusCanceled || finished.Results[0].Status != StatusCanceled {
		t.Fatalf("shutdown result = %+v, %v", finished, ok)
	}
	if _, err := manager.Start(entries, targets); !errors.Is(err, ErrClosed) {
		t.Fatalf("start after shutdown = %v", err)
	}
	if err := manager.Shutdown(ctx); err != nil {
		t.Fatal(err)
	}
}

// TestShutdownTimeoutCanBeRetried verifies a timeout does not imply workers have stopped.
func TestShutdownTimeoutCanBeRetried(t *testing.T) {
	release := make(chan struct{})
	started := make(chan struct{})
	manager := NewManager(func(context.Context, *rule.Rule) (rulecheck.TestReport, error) {
		close(started)
		<-release
		return rulecheck.TestReport{}, nil
	})
	_, err := manager.Start([]rule.CatalogEntry{batchEntry("one", "rev", true)}, []Target{{ID: "one", Revision: "rev"}})
	if err != nil {
		t.Fatal(err)
	}
	<-started
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := manager.Shutdown(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("shutdown timeout = %v", err)
	}
	close(release)
	wait, stop := context.WithTimeout(t.Context(), time.Second)
	defer stop()
	if err := manager.Shutdown(wait); err != nil {
		t.Fatal(err)
	}
}

// TestShutdownIdleManager verifies shutdown before any jobs permanently closes admission.
func TestShutdownIdleManager(t *testing.T) {
	manager := NewManager(nil)
	if err := manager.Shutdown(t.Context()); err != nil {
		t.Fatal(err)
	}
	if _, err := manager.Start([]rule.CatalogEntry{batchEntry("one", "rev", true)}, []Target{{ID: "one", Revision: "rev"}}); !errors.Is(err, ErrClosed) {
		t.Fatalf("start after idle shutdown = %v", err)
	}
}
