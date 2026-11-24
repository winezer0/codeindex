package main

import (
	"log/slog"
	"sync"
	"time"

	"github.com/winezer0/codeindex/indexer"
	"github.com/winezer0/codeindex/internal/logging"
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
	logger  *slog.Logger
}

// newProgressLogger creates a rate-limited CLI progress reporter.
func newProgressLogger(mode progressMode, loggers ...*slog.Logger) *progressLogger {
	if mode == "" || mode == progressAuto {
		mode = progressTime
	}
	var logger *slog.Logger
	if len(loggers) > 0 {
		logger = loggers[0]
	}
	return &progressLogger{lastLog: make(map[string]time.Time), mode: mode, logger: logging.Normalize(logger)}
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
		if progress.Completed == 0 && (progress.Total > 0 || progress.Elapsed == 0) {
			l.logger.Info("index phase started", slog.String("phase", progress.Phase), slog.Int("total", progress.Total), slog.Int("workers", progress.Workers))
			return
		}
		if progress.Completed != progress.Total {
			return
		}
		l.logger.Info("index phase complete", slog.String("phase", progress.Phase), slog.Int64("elapsed_ms", progress.Elapsed.Milliseconds()))
		return
	}
	eta, etaKnown := estimateETA(progress)
	l.logger.Debug("index progress",
		slog.String("phase", progress.Phase),
		slog.Int("completed", progress.Completed),
		slog.Int("total", progress.Total),
		slog.Int("workers", progress.Workers),
		slog.Int64("elapsed_ms", progress.Elapsed.Milliseconds()),
		slog.Int64("eta_ms", eta.Milliseconds()),
		slog.Bool("eta_known", etaKnown),
	)
}

// shouldLog keeps start, completion, and periodic updates visible.
func (l *progressLogger) shouldLog(progress indexer.IndexProgress) bool {
	if l.mode == progressTime {
		started := progress.Completed == 0 && (progress.Total > 0 || progress.Elapsed == 0)
		completed := progress.Completed == progress.Total && (progress.Total > 0 || progress.Elapsed > 0)
		return started || completed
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
