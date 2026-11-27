package main

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/winezer0/codeindex/indexer"
	"github.com/winezer0/codeindex/indexprogress"
)

func TestEstimateETA(t *testing.T) {
	cases := []struct {
		name      string
		progress  indexer.IndexProgress
		want      time.Duration
		wantKnown bool
	}{
		{
			name:      "zero completed is unknown",
			progress:  indexer.IndexProgress{State: indexprogress.StateRunning, Completed: 0, Total: 10, Elapsed: time.Second},
			wantKnown: false,
		},
		{
			name:      "completed phase is unknown",
			progress:  indexer.IndexProgress{State: indexprogress.StateCompleted, Completed: 10, Total: 10, Elapsed: time.Second},
			wantKnown: false,
		},
		{
			name:      "remaining duration uses current rate",
			progress:  indexer.IndexProgress{State: indexprogress.StateRunning, Completed: 2, Total: 10, Elapsed: 4 * time.Second},
			want:      16 * time.Second,
			wantKnown: true,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, known := estimateETA(tc.progress)
			assert.Equal(t, tc.want, got)
			assert.Equal(t, tc.wantKnown, known)
		})
	}
}
func TestNewProgressLoggerModes(t *testing.T) {
	assert.Equal(t, progressTime, newProgressLogger(progressAuto).mode)
	assert.Equal(t, progressOff, newProgressLogger(progressOff).mode)
}
func TestProgressLoggerTimeModeLogsStartAndCompletion(t *testing.T) {
	logger := newProgressLogger(progressTime)
	assert.True(t, logger.shouldLog(indexer.IndexProgress{State: indexprogress.StateStarted}))
	assert.True(t, logger.shouldLog(indexer.IndexProgress{State: indexprogress.StateRunning}))
	assert.True(t, logger.shouldLog(indexer.IndexProgress{State: indexprogress.StateCompleted}))
}
