package main

import (
	"sync"
	"time"

	"github.com/winezer0/codeindex/indexer"
	"github.com/winezer0/zaplogs"
)

const progressLogInterval = 2 * time.Second

type progressMode string

const (
	progressAuto   progressMode = "auto"
	progressTime   progressMode = "time"
	progressDetail progressMode = "detail"
	progressOff    progressMode = "off"
)

type progressLogger struct {
	mu      sync.Mutex
	lastLog map[string]time.Time
	mode    progressMode
}

// newProgressLogger creates a rate-limited CLI progress reporter.
func newProgressLogger(mode progressMode) *progressLogger {
	if mode == "" || mode == progressAuto {
		mode = progressTime
	}
	return &progressLogger{lastLog: make(map[string]time.Time), mode: mode}
}

// Report writes phase progress without producing one line per indexed file.
func (l *progressLogger) Report(progress indexer.IndexProgress) {
	if l.mode == progressOff {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if !l.shouldLog(progress) {
		return
	}
	l.lastLog[progress.Phase] = time.Now()
	if l.mode == progressTime {
		if progress.Completed != progress.Total {
			return
		}
		zaplogs.Infof(
			"index phase complete phase=%s elapsed_ms=%d",
			progress.Phase,
			progress.Elapsed.Milliseconds(),
		)
		return
	}

	eta, etaKnown := estimateETA(progress)
	zaplogs.Infof(
		"index progress phase=%s completed=%d total=%d workers=%d elapsed_ms=%d eta_ms=%d eta_known=%t",
		progress.Phase,
		progress.Completed,
		progress.Total,
		progress.Workers,
		progress.Elapsed.Milliseconds(),
		eta.Milliseconds(),
		etaKnown,
	)
}

// shouldLog keeps start, completion, and periodic updates visible.
func (l *progressLogger) shouldLog(progress indexer.IndexProgress) bool {
	if l.mode == progressTime {
		return progress.Completed == progress.Total && (progress.Total > 0 || progress.Elapsed > 0)
	}
	if progress.Completed == 0 || progress.Completed == progress.Total {
		return true
	}
	return time.Since(l.lastLog[progress.Phase]) >= progressLogInterval
}

// estimateETA estimates the remaining duration from the current phase rate.
func estimateETA(progress indexer.IndexProgress) (time.Duration, bool) {
	if progress.Completed <= 0 || progress.Total <= progress.Completed || progress.Elapsed <= 0 {
		return 0, false
	}
	remaining := progress.Total - progress.Completed
	return time.Duration(float64(progress.Elapsed) * float64(remaining) / float64(progress.Completed)), true
}
