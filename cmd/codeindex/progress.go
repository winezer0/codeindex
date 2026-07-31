package main

import (
	"sync"
	"time"

	"github.com/winezer0/codeindex/indexer"
	"github.com/winezer0/zaplogs"
)

const progressLogInterval = 2 * time.Second

type progressLogger struct {
	mu      sync.Mutex
	lastLog map[string]time.Time
}

// newProgressLogger creates a rate-limited CLI progress reporter.
func newProgressLogger() *progressLogger {
	return &progressLogger{lastLog: make(map[string]time.Time)}
}

// Report writes phase progress without producing one line per indexed file.
func (l *progressLogger) Report(progress indexer.IndexProgress) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if !l.shouldLog(progress) {
		return
	}
	l.lastLog[progress.Phase] = time.Now()
	zaplogs.Infof(
		"index progress phase=%s completed=%d total=%d workers=%d elapsed_ms=%d",
		progress.Phase,
		progress.Completed,
		progress.Total,
		progress.Workers,
		progress.Elapsed.Milliseconds(),
	)
}

// shouldLog keeps start, completion, and periodic updates visible.
func (l *progressLogger) shouldLog(progress indexer.IndexProgress) bool {
	if progress.Completed == 0 || progress.Completed == progress.Total {
		return true
	}
	return time.Since(l.lastLog[progress.Phase]) >= progressLogInterval
}
