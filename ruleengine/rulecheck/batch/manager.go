// Package batch runs saved rule fixtures as cancellable, in-memory jobs.
package batch

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"runtime"
	"sync"
	"time"

	"github.com/winezer0/codeindex/ruleengine/rule"
	"github.com/winezer0/codeindex/ruleengine/rulecheck"
)

const (
	retention      = 30 * time.Minute
	perRuleTimeout = 2 * time.Minute
)

const (
	StatusPending  = "pending"
	StatusRunning  = "running"
	StatusPassed   = "passed"
	StatusFailed   = "failed"
	StatusError    = "error"
	StatusSkipped  = "skipped"
	StatusCanceled = "canceled"
)

var ErrActive = errors.New("a rule batch test is already running")

// ErrClosed rejects new jobs after shutdown begins.
var ErrClosed = errors.New("rule batch manager is shutting down")

// Target identifies the exact saved revision selected from the rule list.
type Target struct {
	ID       string `json:"id"`
	Revision string `json:"revision"`
}

// Result is one rule's test outcome.
type Result struct {
	ID       string                `json:"id"`
	Name     string                `json:"name"`
	Revision string                `json:"revision"`
	Status   string                `json:"status"`
	Error    string                `json:"error,omitempty"`
	Report   *rulecheck.TestReport `json:"report,omitempty"`
}

// Counts summarizes rule-level outcomes, including rules still in progress.
type Counts struct {
	Total     int `json:"total"`
	Completed int `json:"completed"`
	Passed    int `json:"passed"`
	Failed    int `json:"failed"`
	Error     int `json:"error"`
	Skipped   int `json:"skipped"`
	Canceled  int `json:"canceled"`
}

// Run is a stable snapshot returned to HTTP clients.
type Run struct {
	ID               string     `json:"id"`
	State            string     `json:"state"`
	StartedAt        time.Time  `json:"started_at"`
	FinishedAt       *time.Time `json:"finished_at,omitempty"`
	Workers          int        `json:"workers"`
	ElapsedMS        int64      `json:"elapsed_ms"`
	EstimatedTotalMS int64      `json:"estimated_total_ms"`
	Counts           Counts     `json:"counts"`
	Results          []Result   `json:"results"`
}

// Runner executes the existing single-rule fixture contract.
type Runner func(context.Context, *rule.Rule) (rulecheck.TestReport, error)

type job struct {
	run    Run
	rules  []*rule.Rule
	cancel context.CancelFunc
}

// Manager holds recent jobs and permits one resource-intensive batch at a time.
type Manager struct {
	mu           sync.Mutex
	jobs         map[string]*job
	active       string
	runner       Runner
	workers      int
	closed       bool
	running      sync.WaitGroup
	shutdownDone chan struct{}
}

// NewManager creates a batch manager with a CPU-bounded worker pool.
func NewManager(runner Runner) *Manager {
	if runner == nil {
		runner = rulecheck.ValidateTestCases
	}
	workers := min(runtime.NumCPU(), runtime.GOMAXPROCS(0), 4)
	if workers < 1 {
		workers = 1
	}
	return &Manager{jobs: make(map[string]*job), runner: runner, workers: workers}
}

// Start snapshots the selected catalog revisions and begins a background run.
func (m *Manager) Start(entries []rule.CatalogEntry, targets []Target) (Run, error) {
	if len(targets) == 0 {
		return Run{}, errors.New("batch requires at least one rule")
	}
	seen := make(map[string]bool, len(targets))
	for _, target := range targets {
		if target.ID == "" || seen[target.ID] {
			return Run{}, errors.New("batch rule IDs must be nonempty and unique")
		}
		seen[target.ID] = true
	}
	byID := make(map[string]rule.CatalogEntry, len(entries))
	for _, entry := range entries {
		byID[entry.Rule.ID] = entry
	}
	var token [16]byte
	if _, err := rand.Read(token[:]); err != nil {
		return Run{}, fmt.Errorf("create batch ID: %w", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	current := &job{run: Run{ID: hex.EncodeToString(token[:]), State: StatusRunning, StartedAt: time.Now().UTC(), Workers: m.workers, Results: make([]Result, 0, len(targets))}, rules: make([]*rule.Rule, 0, len(targets)), cancel: cancel}
	for _, target := range targets {
		entry, exists := byID[target.ID]
		result := Result{ID: target.ID, Revision: target.Revision, Status: StatusPending}
		var selected *rule.Rule
		switch {
		case !exists:
			result.Name, result.Status, result.Error = target.ID, StatusError, "rule no longer exists"
		case target.Revision == "" || entry.Revision != target.Revision:
			result.Name, result.Status, result.Error = entry.Rule.Name, StatusError, "rule revision changed; refresh the rule list"
		case len(entry.Rule.TestCases) == 0:
			result.Name, result.Status = entry.Rule.Name, StatusSkipped
		default:
			copy := entry.Rule
			selected = &copy
			result.Name = copy.Name
		}
		current.run.Results = append(current.run.Results, result)
		current.rules = append(current.rules, selected)
	}
	current.run.Workers = min(m.workers, countRunnable(current.rules))
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		cancel()
		return Run{}, ErrClosed
	}
	m.pruneLocked()
	if m.active != "" {
		cancel()
		return Run{}, ErrActive
	}
	if !hasPending(current.run.Results) {
		current.run.State = "completed"
		now := time.Now().UTC()
		current.run.FinishedAt = &now
		cancel()
	} else {
		m.active = current.run.ID
		m.running.Add(1)
		go m.execute(ctx, current)
	}
	m.jobs[current.run.ID] = current
	return snapshot(current), nil
}

func hasPending(results []Result) bool {
	for _, result := range results {
		if result.Status == StatusPending {
			return true
		}
	}
	return false
}

// countRunnable counts rules with executable test cases.
func countRunnable(rules []*rule.Rule) int {
	count := 0
	for _, current := range rules {
		if current != nil {
			count++
		}
	}
	return count
}

func (m *Manager) execute(ctx context.Context, current *job) {
	defer m.running.Done()
	defer current.cancel()
	work := make(chan int)
	var workers sync.WaitGroup
	for range current.run.Workers {
		workers.Add(1)
		go func() {
			defer workers.Done()
			for index := range work {
				if ctx.Err() != nil {
					return
				}
				m.executeRule(ctx, current, index)
			}
		}()
	}
dispatch:
	for index, selected := range current.rules {
		if selected == nil {
			continue
		}
		select {
		case <-ctx.Done():
			break dispatch
		case work <- index:
		}
	}
	close(work)
	workers.Wait()
	m.mu.Lock()
	for index := range current.run.Results {
		if current.run.Results[index].Status == StatusPending {
			current.run.Results[index].Status = StatusCanceled
		}
	}
	current.run.State = "completed"
	if ctx.Err() != nil {
		current.run.State = StatusCanceled
	}
	now := time.Now().UTC()
	current.run.FinishedAt = &now
	if m.active == current.run.ID {
		m.active = ""
	}
	m.mu.Unlock()
}

// executeRule runs one selected rule and publishes its terminal result.
func (m *Manager) executeRule(ctx context.Context, current *job, index int) {
	selected := current.rules[index]
	m.mu.Lock()
	current.run.Results[index].Status = StatusRunning
	m.mu.Unlock()
	ruleCtx, cancel := context.WithTimeout(ctx, perRuleTimeout)
	report, err := m.runner(ruleCtx, selected)
	cancel()
	m.mu.Lock()
	result := &current.run.Results[index]
	switch {
	case ctx.Err() != nil:
		result.Status = StatusCanceled
	case err != nil:
		result.Status, result.Error = StatusError, err.Error()
	default:
		result.Report = &report
		result.Status = StatusPassed
		if !report.Passed {
			result.Status = StatusFailed
		}
		for _, testCase := range report.Cases {
			if testCase.Error != "" {
				result.Status = StatusError
				result.Error = "one or more test cases could not execute"
				break
			}
		}
	}
	m.mu.Unlock()
}

func (m *Manager) Get(id string) (Run, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.pruneLocked()
	current := m.jobs[id]
	if current == nil {
		return Run{}, false
	}
	return snapshot(current), true
}

func (m *Manager) Cancel(id string) (Run, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	current := m.jobs[id]
	if current == nil {
		return Run{}, false
	}
	if current.run.State == StatusRunning {
		current.run.State = "cancelling"
		current.cancel()
	}
	return snapshot(current), true
}

func (m *Manager) pruneLocked() {
	for id, current := range m.jobs {
		if current.run.FinishedAt != nil && time.Since(*current.run.FinishedAt) > retention {
			delete(m.jobs, id)
		}
	}
}

func snapshot(current *job) Run {
	copy := current.run
	copy.Results = append([]Result(nil), current.run.Results...)
	end := time.Now()
	if copy.FinishedAt != nil {
		end = *copy.FinishedAt
	}
	copy.ElapsedMS = end.Sub(copy.StartedAt).Milliseconds()
	var runnableTotal, runnableCompleted int64
	for index, selected := range current.rules {
		if selected == nil {
			continue
		}
		runnableTotal++
		if status := copy.Results[index].Status; status != StatusPending && status != StatusRunning {
			runnableCompleted++
		}
	}
	if copy.FinishedAt != nil {
		copy.EstimatedTotalMS = copy.ElapsedMS
	} else if runnableCompleted > 0 && copy.State == StatusRunning {
		copy.EstimatedTotalMS = copy.ElapsedMS * runnableTotal / runnableCompleted
	}
	copy.Counts = Counts{Total: len(copy.Results)}
	for _, result := range copy.Results {
		switch result.Status {
		case StatusPassed:
			copy.Counts.Passed++
		case StatusFailed:
			copy.Counts.Failed++
		case StatusError:
			copy.Counts.Error++
		case StatusSkipped:
			copy.Counts.Skipped++
		case StatusCanceled:
			copy.Counts.Canceled++
		}
	}
	copy.Counts.Completed = copy.Counts.Passed + copy.Counts.Failed + copy.Counts.Error + copy.Counts.Skipped + copy.Counts.Canceled
	return copy
}
