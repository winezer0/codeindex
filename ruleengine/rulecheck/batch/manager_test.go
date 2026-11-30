package batch

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/winezer0/codeindex/ruleengine/rule"
	"github.com/winezer0/codeindex/ruleengine/rulecheck"
)

func TestBatchKeepsSelectionOrderAndIndependentOutcomes(t *testing.T) {
	manager := NewManager(func(_ context.Context, current *rule.Rule) (rulecheck.TestReport, error) {
		if current.ID == "broken" {
			return rulecheck.TestReport{}, errors.New("fixture unavailable")
		}
		passed := current.ID == "good"
		return rulecheck.TestReport{RuleName: current.Name, Passed: passed, Cases: []rulecheck.TestCaseResult{{Name: "sample", Passed: passed}}}, nil
	})
	entries := []rule.CatalogEntry{
		batchEntry("good", "rev-good", true), batchEntry("bad", "rev-bad", true),
		batchEntry("broken", "rev-broken", true), batchEntry("empty", "rev-empty", false), batchEntry("stale", "current", true),
	}
	targets := []Target{{ID: "good", Revision: "rev-good"}, {ID: "empty", Revision: "rev-empty"}, {ID: "bad", Revision: "rev-bad"}, {ID: "broken", Revision: "rev-broken"}, {ID: "stale", Revision: "old"}, {ID: "bad-old", Revision: "old"}}
	started, err := manager.Start(entries, targets)
	if err != nil {
		t.Fatal(err)
	}
	finished := waitForBatch(t, manager, started.ID)
	if finished.Counts != (Counts{Total: 6, Completed: 6, Passed: 1, Failed: 1, Error: 3, Skipped: 1}) {
		t.Fatalf("counts = %+v", finished.Counts)
	}
	want := []string{StatusPassed, StatusSkipped, StatusFailed, StatusError, StatusError, StatusError}
	for index, result := range finished.Results {
		if result.Status != want[index] || result.ID != targets[index].ID {
			t.Fatalf("result %d = %+v", index, result)
		}
	}
	if finished.Results[0].Report == nil || finished.Results[2].Report == nil || finished.Results[4].Error == "" || finished.Results[5].Error == "" {
		t.Fatalf("missing report or error: %+v", finished.Results)
	}
}

func TestBatchCancelStopsCurrentAndPendingRules(t *testing.T) {
	startedRule := make(chan struct{})
	var startedOnce sync.Once
	manager := NewManager(func(ctx context.Context, _ *rule.Rule) (rulecheck.TestReport, error) {
		startedOnce.Do(func() { close(startedRule) })
		<-ctx.Done()
		return rulecheck.TestReport{}, ctx.Err()
	})
	manager.workers = 2
	entries := []rule.CatalogEntry{batchEntry("first", "one", true), batchEntry("second", "two", true), batchEntry("third", "three", true)}
	targets := []Target{{ID: "first", Revision: "one"}, {ID: "second", Revision: "two"}, {ID: "third", Revision: "three"}}
	started, err := manager.Start(entries, targets)
	if err != nil {
		t.Fatal(err)
	}
	select {
	case <-startedRule:
	case <-time.After(2 * time.Second):
		t.Fatal("first rule did not start")
	}
	if _, err := manager.Start(entries, targets); !errors.Is(err, ErrActive) {
		t.Fatalf("concurrent start error = %v", err)
	}
	if _, ok := manager.Cancel(started.ID); !ok {
		t.Fatal("cancel did not find the run")
	}
	finished := waitForBatch(t, manager, started.ID)
	if finished.State != StatusCanceled || finished.Counts.Canceled != 3 {
		t.Fatalf("cancelled run = %+v", finished)
	}
}

// TestBatchEstimatesTotalFromCompletedWork verifies progress excludes preclassified rules.
func TestBatchEstimatesTotalFromCompletedWork(t *testing.T) {
	release := make(chan struct{})
	manager := NewManager(func(_ context.Context, current *rule.Rule) (rulecheck.TestReport, error) {
		if current.ID != "first" {
			<-release
		} else {
			time.Sleep(10 * time.Millisecond)
		}
		return rulecheck.TestReport{Passed: true}, nil
	})
	manager.workers = 1
	entries := []rule.CatalogEntry{batchEntry("missing-case", "none", false), batchEntry("first", "one", true), batchEntry("second", "two", true), batchEntry("third", "three", true)}
	targets := []Target{{ID: "missing-case", Revision: "none"}, {ID: "first", Revision: "one"}, {ID: "second", Revision: "two"}, {ID: "third", Revision: "three"}}
	started, err := manager.Start(entries, targets)
	if err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		progress, ok := manager.Get(started.ID)
		if !ok {
			t.Fatal("batch run disappeared")
		}
		if progress.Counts.Passed == 1 {
			if progress.EstimatedTotalMS <= progress.ElapsedMS || progress.Counts.Completed != 2 {
				t.Fatalf("progress estimate = %+v", progress)
			}
			close(release)
			waitForBatch(t, manager, started.ID)
			return
		}
		time.Sleep(time.Millisecond)
	}
	close(release)
	t.Fatal("first runnable rule did not complete")
}

// TestBatchBoundsConcurrentWork verifies CPU work is bounded and results keep selection order.
func TestBatchBoundsConcurrentWork(t *testing.T) {
	started := make(chan string, 4)
	release := make(chan struct{})
	var active, peak atomic.Int32
	manager := NewManager(func(_ context.Context, current *rule.Rule) (rulecheck.TestReport, error) {
		count := active.Add(1)
		for previous := peak.Load(); count > previous && !peak.CompareAndSwap(previous, count); previous = peak.Load() {
		}
		started <- current.ID
		<-release
		active.Add(-1)
		return rulecheck.TestReport{Passed: true}, nil
	})
	manager.workers = 2
	entries := []rule.CatalogEntry{batchEntry("one", "r1", true), batchEntry("two", "r2", true), batchEntry("three", "r3", true), batchEntry("four", "r4", true)}
	targets := []Target{{ID: "one", Revision: "r1"}, {ID: "two", Revision: "r2"}, {ID: "three", Revision: "r3"}, {ID: "four", Revision: "r4"}}
	run, err := manager.Start(entries, targets)
	if err != nil {
		t.Fatal(err)
	}
	for range 2 {
		select {
		case <-started:
		case <-time.After(2 * time.Second):
			t.Fatal("two workers did not start")
		}
	}
	select {
	case id := <-started:
		t.Fatalf("third rule started before a worker became free: %s", id)
	case <-time.After(30 * time.Millisecond):
	}
	close(release)
	finished := waitForBatch(t, manager, run.ID)
	if peak.Load() != 2 || finished.Workers != 2 || finished.Counts.Passed != 4 {
		t.Fatalf("concurrent run = %+v, peak = %d", finished, peak.Load())
	}
	if finished.EstimatedTotalMS != finished.ElapsedMS {
		t.Fatalf("completed estimate = %d, elapsed = %d", finished.EstimatedTotalMS, finished.ElapsedMS)
	}
	for index, result := range finished.Results {
		if result.ID != targets[index].ID || result.Status != StatusPassed {
			t.Fatalf("result %d = %+v", index, result)
		}
	}
}

// TestBatchIndexesIndependentMemoryGraphs verifies parallel syntax fixtures remain isolated.
func TestBatchIndexesIndependentMemoryGraphs(t *testing.T) {
	manager := NewManager(nil)
	manager.workers = 2
	entries := make([]rule.CatalogEntry, 0, 2)
	targets := make([]Target, 0, 2)
	for _, id := range []string{"first", "second"} {
		current := rule.Rule{ConfirmationKind: "data",
			ID: id, Name: id, Description: "call path fixture", Severity: rule.SeverityHigh,
			Category: rule.CategoryCommandInjection, Mode: rule.ModeCF, Locate: rule.LocateNode,
			Languages: []string{"go"}, Sources: []string{"source"}, Sinks: []string{"sink"},
			TestCases: []rule.RuleTestCase{{Name: "connected", Expect: rule.TestExpectMatch, Files: []rule.RuleTestFile{{Path: "main.go", Content: "package main\nfunc source() { sink() }\nfunc sink() {}\n"}}}},
		}
		entries = append(entries, rule.CatalogEntry{Rule: current, Revision: id})
		targets = append(targets, Target{ID: id, Revision: id})
	}
	started, err := manager.Start(entries, targets)
	if err != nil {
		t.Fatal(err)
	}
	finished := waitForBatch(t, manager, started.ID)
	if finished.Counts.Passed != 2 {
		t.Fatalf("parallel fixture results = %+v", finished)
	}
}

func batchEntry(id, revision string, hasCase bool) rule.CatalogEntry {
	current := rule.Rule{Description: "Fixture audit guidance", Locate: "NODE", ConfirmationKind: "data", Mode: "call", ID: id, Name: id}
	if hasCase {
		current.TestCases = []rule.RuleTestCase{{Name: "sample"}}
	}
	return rule.CatalogEntry{Rule: current, Revision: revision}
}

func waitForBatch(t *testing.T, manager *Manager, id string) Run {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		run, ok := manager.Get(id)
		if !ok {
			t.Fatal("batch run disappeared")
		}
		if run.State == "completed" || run.State == StatusCanceled {
			return run
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("batch run did not finish")
	return Run{}
}
