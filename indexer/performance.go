package indexer

import (
	"sort"
	"sync"
	"time"

	"go.uber.org/zap"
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
}

type phase1Profile struct {
	mu          sync.Mutex
	read        time.Duration
	language    time.Duration
	extract     time.Duration
	postProcess time.Duration
	graphWrite  time.Duration
	files       []fileTiming
}

func (p *phase1Profile) reset() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.read = 0
	p.language = 0
	p.extract = 0
	p.postProcess = 0
	p.graphWrite = 0
	p.files = nil
}

func (p *phase1Profile) add(timing fileTiming) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.read += timing.read
	p.language += timing.language
	p.extract += timing.extract
	p.postProcess += timing.postProcess
	p.graphWrite += timing.graphWrite
	p.files = append(p.files, timing)
}

func (p *phase1Profile) log(logger *zap.Logger) {
	if logger == nil {
		return
	}
	p.mu.Lock()
	read, language, extract := p.read, p.language, p.extract
	postProcess, graphWrite := p.postProcess, p.graphWrite
	files := append([]fileTiming(nil), p.files...)
	p.mu.Unlock()

	sort.Slice(files, func(i, j int) bool { return files[i].total > files[j].total })
	if len(files) > slowFileLimit {
		files = files[:slowFileLimit]
	}
	logger.Info("indexer phase1 breakdown",
		zap.Int("files", len(p.files)),
		zap.Int64("read_ms", read.Milliseconds()),
		zap.Int64("language_ms", language.Milliseconds()),
		zap.Int64("extract_ms", extract.Milliseconds()),
		zap.Int64("post_process_ms", postProcess.Milliseconds()),
		zap.Int64("graph_write_ms", graphWrite.Milliseconds()),
	)
	for _, file := range files {
		logger.Info("indexer phase1 slow file",
			zap.String("file", file.path),
			zap.Int64("total_ms", file.total.Milliseconds()),
			zap.Int64("read_ms", file.read.Milliseconds()),
			zap.Int64("language_ms", file.language.Milliseconds()),
			zap.Int64("extract_ms", file.extract.Milliseconds()),
			zap.Int64("post_process_ms", file.postProcess.Milliseconds()),
			zap.Int64("graph_write_ms", file.graphWrite.Milliseconds()),
		)
	}
}
