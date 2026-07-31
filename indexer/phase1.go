package indexer

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sync"

	"github.com/winezer0/codeindex/separser/entrypoints"
	"github.com/winezer0/codeindex/separser/resutlfilter"
	"github.com/winezer0/codeindex/separser/synthesis"
	"github.com/winezer0/parser/basetypes"
)

// parseFileBatch runs the concurrent parsing pipeline over a list of files.
func (idx *Indexer) parseFileBatch(absRoot string, relPaths []string, res *IndexResult) {
	workers := idx.config.MaxWorkers
	if workers <= 0 {
		workers = runtime.NumCPU()
	}
	if workers > len(relPaths) {
		workers = len(relPaths)
	}

	if workers <= 1 {
		for _, relPath := range relPaths {
			idx.parseSingleFile(absRoot, relPath, res)
		}
		return
	}

	chunkSize := (len(relPaths) + workers - 1) / workers
	var wg sync.WaitGroup
	for w := 0; w < workers; w++ {
		start := w * chunkSize
		end := start + chunkSize
		if end > len(relPaths) {
			end = len(relPaths)
		}
		if start >= end {
			break
		}

		wg.Add(1)
		go func(chunk []string) {
			defer wg.Done()
			for _, relPath := range chunk {
				idx.parseSingleFile(absRoot, relPath, res)
			}
		}(relPaths[start:end])
	}
	wg.Wait()
}

// parseSingleFile parses a single file: transform, extract, coverage domain filtering, repo prefix tagging, graph write.
func (idx *Indexer) parseSingleFile(absRoot, relPath string, res *IndexResult) {
	fullPath := filepath.Join(absRoot, relPath)

	src, err := os.ReadFile(fullPath)
	if err != nil {
		idx.updateIndexResult(func() { res.FailedFiles = append(res.FailedFiles, relPath) })
		return
	}

	if idx.transforms != nil {
		src = idx.transforms.run(relPath, src)
	}

	lang, _ := idx.effectiveLanguage(relPath, src)
	if lang == "" {
		idx.updateIndexResult(func() { res.SkippedFiles++ })
		return
	}

	var result *basetypes.ExtractionResult
	var parseErrs int
	pc := idx.buildParserContext(relPath, lang)

	if isContractOnlyLanguage(lang) {
		result = &basetypes.ExtractionResult{}
	} else if idx.parsePool != nil {
		idx.parsePoolMu.Lock()
		cr := idx.parsePool.Submit(relPath, lang, src, pc)
		idx.parsePoolMu.Unlock()

		if cr.Crashed {
			if idx.parseQuar != nil {
				idx.parsePoolMu.Lock()
				idx.parseQuar.Add(relPath, cr.Err, 0)
				idx.parsePoolMu.Unlock()
			}
			idx.updateIndexResult(func() { res.QuarantinedFiles++ })
			return
		}
		if cr.Panicked || cr.Err != "" {
			idx.updateIndexResult(func() { res.FailedFiles = append(res.FailedFiles, relPath) })
			return
		}
		result = &basetypes.ExtractionResult{Nodes: cr.Nodes, Edges: cr.Edges}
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
	// Per-file post-processing
	resutlfilter.Apply(relPath, resutlfilter.Config{
		EnableFuncShape:   idx.config.EnableFuncShape,
		EnableTypeShape:   idx.config.EnableTypeShape,
		EnableConstants:   idx.config.EnableConstants,
		EnableConcurrency: idx.config.EnableConcurrency,
		EnablePubSub:      idx.config.EnablePubSub,
	}, result)

	synthesis.AppendFile(relPath, lang, src, result, pc)

	entryPointCount := idx.detectEntrypoints(relPath, lang, src, result)

	idx.applyIdentityScope(absRoot, relPath, result)
	if err := beforeAddBatchScopeCheck(result, pc); err != nil {
		idx.updateIndexResult(func() {
			res.FailedFiles = append(res.FailedFiles, relPath)
			res.Errors = append(res.Errors, IndexError{FilePath: relPath, Error: err.Error()})
		})
		return
	}

	idx.graph.AddBatch(result.Nodes, result.Edges)
	if err := idx.persistParserImportBindings(relPath, lang, pc, result); err != nil {
		idx.updateIndexResult(func() { res.Errors = append(res.Errors, IndexError{FilePath: relPath, Error: err.Error()}) })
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
