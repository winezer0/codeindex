package indexer

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/winezer0/parser/basetypes"
)

func TestPhase1ProfileReset(t *testing.T) {
	profile := phase1Profile{}
	profile.add(fileTiming{
		path:       "slow.go",
		read:       time.Millisecond,
		language:   2 * time.Millisecond,
		extract:    3 * time.Millisecond,
		graphWrite: 4 * time.Millisecond,
		poolWait:   5 * time.Millisecond,
		parser: basetypes.ExtractionTiming{
			Total:  5 * time.Millisecond,
			Stages: []basetypes.StageTiming{{ID: basetypes.StageParse, Elapsed: time.Millisecond}},
		},
	})

	profile.reset()
	profile.mu.Lock()
	defer profile.mu.Unlock()
	assert.Zero(t, profile.read)
	assert.Zero(t, profile.language)
	assert.Zero(t, profile.extract)
	assert.Zero(t, profile.graphWrite)
	assert.Zero(t, profile.poolWait)
	assert.Zero(t, profile.parserTotal)
	assert.Empty(t, profile.stages)
	assert.Empty(t, profile.files)
}
