package indexer

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"

	"github.com/winezer0/codeindex/separser/entrypoints"
	"github.com/winezer0/codeindex/separser/resultfilter"
	"github.com/winezer0/codeindex/separser/synthesis"
	"github.com/winezer0/parser/basetypes"
)

// parseFileBatch runs the concurrent parsing pipeline over a list of files.
func (idx *Indexer) parseFileBatch(ctx context.Context, absRoot string, relPaths []string, res *IndexResult) {
	idx.phase1Stats.reset()
	workers := workerCount(idx.config.MaxWorkers)
	if workers > len(relPaths) {
		workers = len(relPaths)
	}
	started := time.Now()
	idx.reportProgress(IndexProgress{Phase: "phase1_parse", Total: len(relPaths), Workers: workers})
	var completed atomic.Int64
	parseFile := func(relPath string) {
		idx.parseSingleFile(ctx, absRoot, relPath, res)
		idx.reportProgress(IndexProgress{
			Phase:     "phase1_parse",
			Completed: int(completed.Add(1)),
			Total:     len(relPaths),
			Workers:   workers,
			Elapsed:   time.Since(started),
		})
	}

	if workers <= 1 {
		for _, relPath := range relPaths {
			parseFile(relPath)
		}
		if len(relPaths) == 0 {
			idx.reportProgress(IndexProgress{
				Phase:   "phase1_parse",
				Total:   0,
				Elapsed: time.Since(started),
			})
		}
		idx.phase1Stats.log(idx.logger)
		return
	}

	jobs := make(chan string)
	var wg sync.WaitGroup
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for relPath := range jobs {
				parseFile(relPath)
			}
		}()
	}
	for _, relPath := range relPaths {
		jobs <- relPath
	}
	close(jobs)
	wg.Wait()
	if len(relPaths) == 0 {
		idx.reportProgress(IndexProgress{
			Phase:   "phase1_parse",
			Total:   0,
			Workers: workers,
			Elapsed: time.Since(started),
		})
	}
	idx.phase1Stats.log(idx.logger)
}

// parseSingleFile parses a single file: transform, extract, coverage domain filtering, repo prefix tagging, graph write.
func (idx *Indexer) parseSingleFile(ctx context.Context, absRoot, relPath string, res *IndexResult) {
	if ctx == nil || ctx.Err() != nil {
		return
	}
	started := time.Now()
	timing := fileTiming{path: relPath}
	defer func() {
		timing.total = time.Since(started)
		idx.phase1Stats.add(timing)
	}()
	fullPath := filepath.Join(absRoot, relPath)

	readStarted := time.Now()
	src, err := os.ReadFile(fullPath)
	timing.read = time.Since(readStarted)
	if err != nil {
		idx.updateIndexResult(func() { res.FailedFiles = append(res.FailedFiles, relPath) })
		return
	}

	if idx.transforms != nil {
		src = idx.transforms.run(ctx, relPath, src)
	}

	languageStarted := time.Now()
	lang, _ := idx.effectiveLanguage(relPath, src)
	timing.language = time.Since(languageStarted)
	if lang == "" {
		idx.updateIndexResult(func() { res.SkippedFiles++ })
		return
	}

	extractStarted := time.Now()
	var result *basetypes.ExtractionResult
	var parseErrs int
	if err := validateParserPrecontext(idx.prectx); err != nil {
		idx.recordParseFailure(res, relPath, err)
		return
	}
	pc, err := idx.buildParserContext(relPath, lang)
	if err != nil {
		idx.recordParseFailure(res, relPath, err)
		return
	}

	if isContractOnlyLanguage(lang) {
		result = &basetypes.ExtractionResult{}
	} else if cr, pooled := idx.submitToParsePool(relPath, lang, src, pc); pooled {
		timing.poolWait = cr.PoolWait

		if cr.Crashed {
			if idx.parseQuar != nil {
				idx.parsePoolMu.RLock()
				idx.parseQuar.Add(relPath, cr.Err, 0)
				idx.parsePoolMu.RUnlock()
			}
			idx.updateIndexResult(func() { res.QuarantinedFiles++ })
			return
		}
		if cr.Panicked || cr.Err != "" {
			idx.updateIndexResult(func() { res.FailedFiles = append(res.FailedFiles, relPath) })
			return
		}
		result = &basetypes.ExtractionResult{Nodes: cr.Nodes, Edges: cr.Edges, PendingDataflowFacts: cr.PendingDataflowFacts, Timing: cr.Timing}
		if cr.HasParseErr {
			parseErrs++
		}
	} else {
		var err error
		result, err = idx.extractFile(relPath, lang, src, pc)
		if err != nil {
			idx.updateIndexResult(func() { res.FailedFiles = append(res.FailedFiles, relPath) })
			return
		}
	}
	// Extractors and crash-pool transport may append raw edges directly. Run
	// parser normalization before scope rewriting; it must not create synthetic
	// nodes or detach dataflow edges.
	result.NormalizeEdges()
	timing.extract = time.Since(extractStarted)
	timing.parser = result.Timing
	defer releaseResultTree(result)

	postProcessStarted := time.Now()
	// Per-file post-processing
	resultfilter.Apply(relPath, resultfilter.Config{
		EnableFuncShape:   idx.config.EnableFuncShape,
		EnableTypeShape:   idx.config.EnableTypeShape,
		EnableConstants:   idx.config.EnableConstants,
		EnableConcurrency: idx.config.EnableConcurrency,
		EnablePubSub:      idx.config.EnablePubSub,
	}, result)

	synthesis.AppendFile(ctx, relPath, lang, src, result, pc)
	// Supplementary synthesis can append edges after the parser normalization
	// pass; normalize again before scope rewriting.
	result.NormalizeEdges()

	entryPointCount := idx.detectEntrypoints(relPath, lang, src, result)

	repairs, err := idx.applyIdentityScope(absRoot, relPath, result)
	if err != nil {
		idx.recordParseFailure(res, relPath, err)
		return
	}
	if repairs.Total() > 0 {
		idx.updateIndexResult(func() {
			res.ScopeRepairCount += repairs.Total()
			res.ScopeRepairStats.Add(repairs)
		})
	}
	// Scope rewriting can reintroduce parser-only target extensions on edges
	// synthesized after the first normalization pass. Cross the persistence
	// boundary only after scope is complete: materialize the small approved
	// endpoint whitelist, then detach unresolved-source dataflow facts.
	result.NormalizeEdges()
	result.MaterializePersistedEndpoints()
	basetypes.CanonicalizeKnownNodeEndpoints(result)
	result.DetachPendingDataflowFacts()
	if err := idx.addPendingDataflowFacts(ctx, result.PendingDataflowFacts); err != nil {
		idx.recordParseFailure(res, relPath, err)
		return
	}
	if err := beforeAddBatchScopeCheck(result, pc); err != nil {
		idx.updateIndexResult(func() {
			res.FailedFiles = append(res.FailedFiles, relPath)
			res.Errors = append(res.Errors, IndexError{FilePath: relPath, Error: err.Error()})
		})
		return
	}
	timing.postProcess = time.Since(postProcessStarted)

	graphWriteStarted := time.Now()
	if err := idx.graph.AddBatchContext(ctx, result.Nodes, result.Edges); err != nil {
		idx.updateIndexResult(func() {
			res.Errors = append(res.Errors, IndexError{FilePath: relPath, Error: err.Error()})
		})
		return
	}
	timing.graphWrite = time.Since(graphWriteStarted)
	if err := idx.persistParserImportBindings(ctx, relPath, lang, pc, result); err != nil {
		idx.updateIndexResult(func() {
			res.FailedFiles = append(res.FailedFiles, relPath)
			res.Errors = append(res.Errors, IndexError{FilePath: relPath, Error: fmt.Sprintf("import binding persistence: %v", err)})
		})
		return
	}

	idx.updateIndexResult(func() {
		res.FileCount++
		res.NodeCount += len(result.Nodes)
		res.EdgeCount += len(result.Edges)
		res.EntryPointCount += entryPointCount
		if parseErrs > 0 {
			res.Errors = append(res.Errors, IndexError{
				FilePath: relPath,
				Error:    fmt.Sprintf("%d parse error(s)", parseErrs),
			})
		}
	})
}

func releaseResultTree(result *basetypes.ExtractionResult) {
	if result == nil || result.Tree == nil {
		return
	}
	result.Tree.Release()
	result.Tree = nil
}

// recordParseFailure records a production parsing precondition failure.
func (idx *Indexer) recordParseFailure(res *IndexResult, relPath string, err error) {
	if res == nil || err == nil {
		return
	}
	idx.updateIndexResult(func() {
		res.FailedFiles = append(res.FailedFiles, relPath)
		res.Errors = append(res.Errors, IndexError{FilePath: relPath, Error: err.Error()})
	})
}

// updateIndexResult serially merges indexing statistics from parallel file tasks.
func (idx *Indexer) updateIndexResult(update func()) {
	idx.resultMu.Lock()
	defer idx.resultMu.Unlock()
	update()
}

// extractFile performs in-process parsing of a single file.
func (idx *Indexer) extractFile(relPath string, lang string, src []byte, pc *basetypes.ParserContext) (*basetypes.ExtractionResult, error) {
	ext, ok := idx.registry.GetByLanguage(lang)
	if !ok {
		return nil, fmt.Errorf("no extractor for language %q", lang)
	}
	return ext.Extract(relPath, src, pc)
}

// detectEntrypoints marks framework entry point nodes for dead-code analysis.
func (idx *Indexer) detectEntrypoints(relPath, lang string, src []byte, result *basetypes.ExtractionResult) int {
	if result == nil {
		return 0
	}
	return entrypoints.Detect(relPath, lang, src, result)
}
