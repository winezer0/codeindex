package main

import (
	"context"
	"log/slog"
	"time"

	"github.com/winezer0/codeindex/indexer"
	"github.com/winezer0/codeindex/indexprogress"
	"github.com/winezer0/codeindex/internal/logging"
)

type progressMode string

const (
	progressAuto   progressMode = "auto"
	progressTime   progressMode = "time"
	progressDetail progressMode = "detail"
	progressOff    progressMode = "off"
)

type progressLogger struct {
	mode   progressMode
	logger *slog.Logger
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
	return &progressLogger{mode: mode, logger: logging.Normalize(logger)}
}

// Report writes phase progress without producing one line per indexed file.
func (l *progressLogger) Report(progress indexer.IndexProgress) {
	if l.mode == progressOff {
		return
	}
	if !l.shouldLog(progress) {
		return
	}
	if l.mode == progressTime && progress.State == indexprogress.StateRunning {
		return
	}
	level := slog.LevelInfo
	message := "index operation progress"
	if progress.State == indexprogress.StateFailed {
		level, message = slog.LevelError, "index operation failed"
	} else if progress.State == indexprogress.StateCancelled {
		level, message = slog.LevelWarn, "index operation cancelled"
	} else if progress.State == indexprogress.StateStarted {
		message = "index operation started"
	} else if progress.State == indexprogress.StateCompleted {
		message = "index operation completed"
	}
	if l.mode == progressDetail {
		level = slog.LevelDebug
	}
	attrs := []slog.Attr{
		slog.String("phase", progress.Phase), slog.String("operation", progress.Operation),
		slog.Int("execution", progress.Execution), slog.String("state", string(progress.State)),
		slog.Int("completed", progress.Completed), slog.Int("total", progress.Total),
		slog.String("unit", progress.Unit), slog.Int("workers", progress.Workers),
		slog.Int64("elapsed_ms", progress.Elapsed.Milliseconds()),
	}
	if l.mode == progressDetail {
		eta, etaKnown := estimateETA(progress)
		attrs = append(attrs, slog.Int64("eta_ms", eta.Milliseconds()), slog.Bool("eta_known", etaKnown))
	}
	l.logger.LogAttrs(context.Background(), level, message, attrs...)
}

// shouldLog keeps start, completion, and periodic updates visible.
func (l *progressLogger) shouldLog(progress indexer.IndexProgress) bool {
	return progress.State == indexprogress.StateStarted || progress.State == indexprogress.StateRunning ||
		progress.State == indexprogress.StateCompleted || progress.State == indexprogress.StateFailed ||
		progress.State == indexprogress.StateCancelled
}

// estimateETA estimates the remaining duration from the current phase rate.
func estimateETA(progress indexer.IndexProgress) (time.Duration, bool) {
	if progress.State != indexprogress.StateRunning || progress.Completed <= 0 || progress.Total <= progress.Completed || progress.Elapsed <= 0 {
		return 0, false
	}
	remaining := progress.Total - progress.Completed
	return time.Duration(float64(progress.Elapsed) * float64(remaining) / float64(progress.Completed)), true
}
