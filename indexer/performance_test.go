package indexer

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"sort"
	"sync"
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
	assert.Zero(t, profile.fileCount)
}

// TestPhase1ProfileTopFiles compares bounded selection with a full-sort oracle.
func TestPhase1ProfileTopFiles(t *testing.T) {
	for _, count := range []int{0, 3, 20, 21, 200} {
		t.Run(fmt.Sprint(count), func(t *testing.T) {
			var profile phase1Profile
			var all []fileTiming
			for i := 0; i < count; i++ {
				timing := fileTiming{path: fmt.Sprintf("%04d.go", count-i), total: time.Duration(i % 29), read: time.Millisecond,
					language: time.Millisecond, extract: time.Millisecond, postProcess: time.Millisecond,
					graphWrite: time.Millisecond, poolWait: time.Millisecond,
					parser: basetypes.ExtractionTiming{Total: time.Millisecond, Stages: []basetypes.StageTiming{{ID: basetypes.StageParse, Elapsed: time.Millisecond}}}}
				all = append(all, timing)
				profile.add(timing)
			}
			sort.Slice(all, func(i, j int) bool {
				if all[i].total == all[j].total {
					return all[i].path < all[j].path
				}
				return all[i].total > all[j].total
			})
			if len(all) > slowFileLimit {
				all = all[:slowFileLimit]
			}
			assert.Equal(t, all, profile.files)
			assert.LessOrEqual(t, cap(profile.files), slowFileLimit)
			assert.Equal(t, count, profile.fileCount)
			for _, total := range []time.Duration{profile.read, profile.language, profile.extract, profile.postProcess, profile.graphWrite, profile.poolWait, profile.parserTotal, profile.stages[basetypes.StageParse]} {
				assert.Equal(t, time.Duration(count)*time.Millisecond, total)
			}
		})
	}
}

// TestPhase1ProfileOwnsStages verifies that caller mutations cannot alter retained details.
func TestPhase1ProfileOwnsStages(t *testing.T) {
	var profile phase1Profile
	stages := []basetypes.StageTiming{{ID: basetypes.StageParse, Elapsed: time.Millisecond}}
	profile.add(fileTiming{path: "a.go", parser: basetypes.ExtractionTiming{Stages: stages}})
	stages[0].Elapsed = time.Hour
	assert.Equal(t, time.Millisecond, profile.files[0].parser.Stages[0].Elapsed)
	assert.Equal(t, time.Millisecond, profile.stages[basetypes.StageParse])
}

// TestPhase1ProfileLog preserves counts, aggregate fields, and deterministic detail order.
func TestPhase1ProfileLog(t *testing.T) {
	var profile phase1Profile
	profile.log(nil)
	var output bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&output, nil))
	profile.log(logger)
	var empty map[string]any
	assert.NoError(t, json.Unmarshal(bytes.TrimSpace(output.Bytes()), &empty))
	assert.Equal(t, float64(0), empty["files"])
	output.Reset()
	for i := 24; i >= 0; i-- {
		profile.add(fileTiming{path: fmt.Sprintf("%02d.go", i), total: time.Millisecond, read: time.Millisecond})
	}
	profile.log(logger)
	lines := bytes.Split(bytes.TrimSpace(output.Bytes()), []byte("\n"))
	assert.Len(t, lines, slowFileLimit+1)
	for i, line := range lines {
		var entry map[string]any
		assert.NoError(t, json.Unmarshal(line, &entry))
		if i == 0 {
			assert.Equal(t, float64(25), entry["files"])
			assert.Equal(t, float64(25), entry["read_ms"])
			continue
		}
		assert.Equal(t, fmt.Sprintf("%02d.go", i-1), entry["file"])
	}
}

// TestPhase1ProfileConcurrent exercises bounded selection during concurrent logging.
func TestPhase1ProfileConcurrent(t *testing.T) {
	var profile phase1Profile
	logger := slog.New(slog.NewJSONHandler(io.Discard, nil))
	var group sync.WaitGroup
	for worker := 0; worker < 4; worker++ {
		group.Add(1)
		go func(worker int) {
			defer group.Done()
			for i := 0; i < 100; i++ {
				profile.add(fileTiming{path: fmt.Sprintf("%d-%d.go", worker, i), total: time.Duration(i)})
				profile.log(logger)
			}
		}(worker)
	}
	group.Wait()
	assert.Equal(t, 400, profile.fileCount)
	assert.Len(t, profile.files, slowFileLimit)
}
