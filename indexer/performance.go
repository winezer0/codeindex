package indexer

import (
	"log/slog"
	"sort"
	"sync"
	"time"

	"github.com/winezer0/parser/basetypes"
)

const slowFileLimit = 20

type fileTiming struct {
	path        string
	total       time.Duration
	read        time.Duration
	language    time.Duration
	extract     time.Duration
	postProcess time.Duration
	graphWrite  time.Duration
	poolWait    time.Duration
	parser      basetypes.ExtractionTiming
}
type phase1Profile struct {
	mu          sync.Mutex
	read        time.Duration
	language    time.Duration
	extract     time.Duration
	postProcess time.Duration
	graphWrite  time.Duration
	poolWait    time.Duration
	parserTotal time.Duration
	stages      map[basetypes.StageID]time.Duration
	files       []fileTiming
	fileCount   int
}

// reset releases all retained timing details and aggregate counters.
func (p *phase1Profile) reset() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.read = 0
	p.language = 0
	p.extract = 0
	p.postProcess = 0
	p.graphWrite = 0
	p.poolWait = 0
	p.parserTotal = 0
	p.stages = nil
	p.files = nil
	p.fileCount = 0
}

// add aggregates every file while retaining only the slowest file details.
func (p *phase1Profile) add(timing fileTiming) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.read += timing.read
	p.language += timing.language
	p.extract += timing.extract
	p.postProcess += timing.postProcess
	p.graphWrite += timing.graphWrite
	p.poolWait += timing.poolWait
	p.parserTotal += timing.parser.Total
	for _, stage := range timing.parser.Stages {
		if p.stages == nil {
			p.stages = make(map[basetypes.StageID]time.Duration)
		}
		p.stages[stage.ID] += stage.Elapsed
	}
	p.fileCount++
	position := sort.Search(len(p.files), func(i int) bool {
		return slowerFile(timing, p.files[i])
	})
	if position >= slowFileLimit {
		return
	}
	timing.parser.Stages = append([]basetypes.StageTiming(nil), timing.parser.Stages...)
	if p.files == nil {
		p.files = make([]fileTiming, 0, slowFileLimit)
	}
	if len(p.files) < slowFileLimit {
		p.files = append(p.files, fileTiming{})
	}
	copy(p.files[position+1:], p.files[position:len(p.files)-1])
	p.files[position] = timing
}

// slowerFile orders slow-file details by descending duration and then path.
func slowerFile(left, right fileTiming) bool {
	if left.total != right.total {
		return left.total > right.total
	}
	return left.path < right.path
}

// log emits aggregate counters and a bounded snapshot of slow-file details.
func (p *phase1Profile) log(logger *slog.Logger) {
	if logger == nil {
		return
	}
	p.mu.Lock()
	read, language, extract := p.read, p.language, p.extract
	postProcess, graphWrite, poolWait := p.postProcess, p.graphWrite, p.poolWait
	parserTotal := p.parserTotal
	fileCount := p.fileCount
	stages := cloneStageTimings(p.stages)
	files := append([]fileTiming(nil), p.files...)
	p.mu.Unlock()
	ipc := extract - poolWait - parserTotal
	if ipc < 0 {
		ipc = 0
	}
	logger.Info("indexer phase1 breakdown",
		slog.Int("files", fileCount),
		slog.Int64("read_ms", read.Milliseconds()),
		slog.Int64("language_ms", language.Milliseconds()),
		slog.Int64("extract_ms", extract.Milliseconds()),
		slog.Int64("post_process_ms", postProcess.Milliseconds()),
		slog.Int64("graph_write_ms", graphWrite.Milliseconds()),
		slog.Int64("pool_wait_ms", poolWait.Milliseconds()),
		slog.Int64("ipc_ms", ipc.Milliseconds()),
		slog.Int64("parser_cpu_ms", parserTotal.Milliseconds()),
		slog.Int64("parser_total_ms", parserTotal.Milliseconds()),
		slog.Any("parser_stage_ms", stageTotalsMilliseconds(stages)),
	)
	for _, file := range files {
		ipc := file.extract - file.poolWait - file.parser.Total
		if ipc < 0 {
			ipc = 0
		}
		logger.Info("indexer phase1 slow file",
			slog.String("file", file.path),
			slog.Int64("total_ms", file.total.Milliseconds()),
			slog.Int64("read_ms", file.read.Milliseconds()),
			slog.Int64("language_ms", file.language.Milliseconds()),
			slog.Int64("extract_ms", file.extract.Milliseconds()),
			slog.Int64("post_process_ms", file.postProcess.Milliseconds()),
			slog.Int64("graph_write_ms", file.graphWrite.Milliseconds()),
			slog.Int64("pool_wait_ms", file.poolWait.Milliseconds()),
			slog.Int64("ipc_ms", ipc.Milliseconds()),
			slog.Int64("parser_cpu_ms", file.parser.Total.Milliseconds()),
			slog.Int64("parser_total_ms", file.parser.Total.Milliseconds()),
			slog.Any("parser_stage_ms", stageTimingsMilliseconds(file.parser.Stages)),
		)
	}
}
func cloneStageTimings(source map[basetypes.StageID]time.Duration) map[basetypes.StageID]time.Duration {
	cloned := make(map[basetypes.StageID]time.Duration, len(source))
	for id, elapsed := range source {
		cloned[id] = elapsed
	}
	return cloned
}
func stageTotalsMilliseconds(stages map[basetypes.StageID]time.Duration) map[string]int64 {
	result := make(map[string]int64)
	for id, elapsed := range stages {
		result[string(id)] = elapsed.Milliseconds()
	}
	return result
}
func stageTimingsMilliseconds(stages []basetypes.StageTiming) map[string]int64 {
	result := make(map[string]int64, len(stages))
	for _, stage := range stages {
		result[string(stage.ID)] += stage.Elapsed.Milliseconds()
	}
	return result
}
