package indexer

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"

	"github.com/winezer0/codeindex/indexer/buildidentity"
	"github.com/winezer0/codeindex/indexer/internal/dataflow"
	"github.com/winezer0/codeindex/indexer/internal/graphboundary"
	"github.com/winezer0/codeindex/indexer/internal/identity"
	"github.com/winezer0/codeindex/indexer/internal/importgraph"
	"github.com/winezer0/codeindex/indexer/internal/preparse"
	"github.com/winezer0/codeindex/indexprogress"
	"github.com/winezer0/codeindex/separser/resultfilter"
	"github.com/winezer0/codeindex/separser/synthesis"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/modelutils/callable"
	"github.com/winezer0/parser/modelutils/edgededup"
)

// parseFileBatch runs the concurrent parsing pipeline over a list of files.
func (idx *Indexer) parseFileBatch(ctx context.Context, absRoot string, relPaths []string, res *IndexResult) {
	if ctx == nil {
		ctx = context.Background()
	}
	idx.resetBuildIdentityProvider()
	idx.phase1Stats.reset()
	workers := workerCount(idx.config.MaxWorkers)
	if workers > len(relPaths) {
		workers = len(relPaths)
	}
	var completed atomic.Int64
	progress := idx.progress.Start(indexprogress.PhaseParse, indexprogress.OperationParseFiles, indexprogress.UnitFiles, len(relPaths), workers)
	defer func() { progress.Finish(ctx.Err(), int(completed.Load())) }()
	parseFile := func(relPath string) {
		idx.parseSingleFile(ctx, absRoot, relPath, res)
		progress.Progress(int(completed.Add(1)))
	}
	if workers <= 1 {
		for _, relPath := range relPaths {
			if ctx.Err() != nil {
				break
			}
			parseFile(relPath)
		}
		if len(relPaths) == 0 {
			progress.Finish(nil, 0)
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
			for {
				select {
				case <-ctx.Done():
					return
				case relPath, ok := <-jobs:
					if !ok {
						return
					}
					parseFile(relPath)
				}
			}
		}()
	}
	for _, relPath := range relPaths {
		select {
		case jobs <- relPath:
		case <-ctx.Done():
			close(jobs)
			wg.Wait()
			idx.phase1Stats.log(idx.logger)
			return
		}
	}
	close(jobs)
	wg.Wait()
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
		if idx.logger != nil {
			idx.logger.Error("source file read failed", "file", relPath, "error", err)
		}
		quality := failedFileQuality(relPath, "", basetypes.FileQualitySummary{}, basetypes.DiagnosticReadFailed, err)
		idx.updateIndexResult(func() {
			res.FailedFiles = append(res.FailedFiles, relPath)
			res.Errors = append(res.Errors, IndexError{FilePath: relPath, Error: err.Error()})
			res.Quality.AddFile(quality)
		})
		return
	}
	transforms := idx.transforms
	if transforms == nil {
		transforms = preparse.NewPipeline(idx.logger, idx.registry)
	}
	src = transforms.Run(ctx, relPath, src)
	languageStarted := time.Now()
	lang, _ := transforms.EffectiveLanguage(relPath, src)
	timing.language = time.Since(languageStarted)
	if lang == "" {
		quality := basetypes.NewFileQualitySummary(relPath, lang)
		quality.SetOverallStatus(basetypes.StageStatusUnsupported)
		quality.AddDiagnostic(basetypes.StageDiagnostic{
			Code: basetypes.DiagnosticLanguageUnsupported, Message: "no registered extractor supports this file", FilePath: relPath,
		})
		idx.updateIndexResult(func() {
			res.SkippedFiles++
			res.Quality.AddFile(quality)
		})
		return
	}
	extractStarted := time.Now()
	var result *basetypes.ExtractionResult
	if err := validateParserPrecontext(idx.prectx); err != nil {
		idx.recordParseFailure(res, relPath, lang, nil, err)
		return
	}
	pc, err := idx.buildParserContext(relPath, lang)
	if err != nil {
		idx.recordParseFailure(res, relPath, lang, nil, err)
		return
	}
	if preparse.IsContractOnlyLanguage(lang) {
		quality := basetypes.NewFileQualitySummary(relPath, lang)
		quality.Finalize()
		result = &basetypes.ExtractionResult{Quality: quality}
	} else if cr, pooled := idx.submitToParsePool(relPath, lang, src, pc); pooled {
		timing.poolWait = cr.PoolWait
		if cr.Crashed {
			if idx.logger != nil {
				idx.logger.Error("source file parser crashed", "file", relPath, "language", lang, "error", cr.Err)
			}
			if idx.parseQuar != nil {
				idx.parsePoolMu.RLock()
				idx.parseQuar.Add(relPath, cr.Err, 0)
				idx.parsePoolMu.RUnlock()
			}
			quality := failedFileQuality(relPath, lang, cr.Quality, basetypes.DiagnosticParserCrashed, fmt.Errorf("%s", cr.Err))
			idx.updateIndexResult(func() {
				res.QuarantinedFiles++
				res.Quality.AddFile(quality)
			})
			return
		}
		if cr.Panicked || cr.Err != "" {
			if idx.logger != nil {
				idx.logger.Error("source file parsing failed", "file", relPath, "language", lang, "error", cr.Err)
			}
			code := basetypes.DiagnosticExtractionFailed
			if cr.Panicked {
				code = basetypes.DiagnosticParserPanicked
			}
			quality := failedFileQuality(relPath, lang, cr.Quality, code, fmt.Errorf("%s", cr.Err))
			idx.updateIndexResult(func() {
				res.FailedFiles = append(res.FailedFiles, relPath)
				res.Errors = append(res.Errors, IndexError{FilePath: relPath, Error: cr.Err})
				res.Quality.AddFile(quality)
			})
			return
		}
		result = &basetypes.ExtractionResult{
			Nodes: cr.Nodes, Edges: cr.Edges, PendingDataflowFacts: cr.PendingDataflowFacts,
			ConstValues: cr.ConstValues, ImportBindingFacts: cr.ImportBindingFacts,
			Timing: cr.Timing, FullValueFlow: cr.FullValueFlow, Quality: cr.Quality,
		}
	} else {
		var extractErr error
		result, extractErr = idx.extractFile(relPath, lang, src, pc)
		if extractErr != nil {
			idx.recordParseFailure(res, relPath, lang, result, extractErr)
			return
		}
	}
	// Extractors and crash-pool transport may append raw edges directly. Run
	// parser normalization before scope rewriting; it must not create synthetic
	// nodes or detach dataflow edges.
	edgededup.Normalize(result)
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
	// Synthesis is the final syntax-tree consumer. Release native storage before
	// identity rewriting and graph insertion allocate their detached metadata.
	releaseResultTree(result)
	// Supplementary synthesis can append edges after the parser normalization
	// pass; normalize again before scope rewriting.
	edgededup.Normalize(result)
	projectID := idx.projectIDForRelPath(relPath)
	scopeID, err := idx.scopeIDForProject(projectID)
	if err != nil {
		idx.recordParseFailure(res, relPath, lang, result, err)
		return
	}
	repairs, identityIssues, err := identity.ApplyIdentityScope(ctx, identity.ApplyOptions{
		RepoPrefix: idx.prectx.Repo.RepoPrefix, WorkspaceID: idx.prectx.Repo.WorkspaceID,
		ProjectID: projectID, ScopeID: scopeID, RepositoryRoot: absRoot,
		ProjectRoot: idx.projectRootForID(projectID), BuildIdentityProvider: idx.config.BuildIdentityProvider,
		FriendProjects: idx.config.FriendProjects,
	}, result)
	if err != nil {
		idx.recordParseFailure(res, relPath, lang, result, err)
		return
	}
	addBuildIdentityResolutionDiagnostics(&result.Quality, result.Nodes, identityIssues, relPath)
	traceExtractionDiagnostics(ctx, idx.logger, relPath, result.Quality.Diagnostics)
	// Scoped identities are final for this extraction. Share immutable diagnostic
	// sequences before graph insertion creates detached snapshots.
	if err := basetypes.FreezeValueFlowDiagnostics(result.Nodes); err != nil {
		idx.recordParseFailure(res, relPath, lang, result, err)
		return
	}
	if repairs.Total() > 0 {
		idx.updateIndexResult(func() {
			res.ScopeRepairStats.Add(ScopeRepairStats{Nodes: repairs.Nodes, Edges: repairs.Edges, Targets: repairs.Targets, Paths: repairs.Paths})
		})
	}
	// Scope rewriting can reintroduce parser-only target extensions on edges
	// synthesized after the first normalization pass. Cross the persistence
	// boundary only after scope is complete: materialize the small approved
	// endpoint whitelist, then detach unresolved-source dataflow facts.
	edgededup.Normalize(result)
	if err := result.MaterializePersistedEndpoints(); err != nil {
		idx.recordParseFailure(res, relPath, lang, result, err)
		return
	}
	basetypes.CanonicalizeKnownNodeEndpoints(result)
	edgededup.DetachPendingDataflowFacts(result)
	dataflow.AnnotatePendingDataflowProducers(result)
	if err := idx.addPendingDataflowFacts(ctx, result.PendingDataflowFacts); err != nil {
		idx.recordParseFailure(res, relPath, lang, result, err)
		return
	}
	if err := graphboundary.ValidateBeforeAddBatch(result, pc); err != nil {
		quality := failedFileQuality(relPath, lang, result.Quality, basetypes.DiagnosticExtractionFailed, err)
		idx.updateIndexResult(func() {
			res.FailedFiles = append(res.FailedFiles, relPath)
			res.Errors = append(res.Errors, IndexError{FilePath: relPath, Error: err.Error()})
			res.Quality.AddFile(quality)
		})
		return
	}
	timing.postProcess = time.Since(postProcessStarted)
	graphWriteStarted := time.Now()
	if err := idx.graph.AddBatchContext(ctx, result.Nodes, result.Edges); err != nil {
		quality := failedFileQuality(relPath, lang, result.Quality, basetypes.DiagnosticGraphWriteFailed, err)
		idx.updateIndexResult(func() {
			res.FailedFiles = append(res.FailedFiles, relPath)
			res.Errors = append(res.Errors, IndexError{FilePath: relPath, Error: err.Error()})
			res.Quality.AddFile(quality)
		})
		return
	}
	timing.graphWrite = time.Since(graphWriteStarted)
	if err := graphboundary.PersistConstValues(ctx, idx.graph, scopeID, relPath, result.ConstValues); err != nil {
		idx.recordParseFailure(res, relPath, lang, result, fmt.Errorf("constant value persistence: %w", err))
		return
	}
	if err := importgraph.PersistParserImportBindings(ctx, idx.graph, relPath, lang, pc, result); err != nil {
		quality := failedFileQuality(relPath, lang, result.Quality, basetypes.DiagnosticBindingWriteFailed, err)
		idx.updateIndexResult(func() {
			res.FailedFiles = append(res.FailedFiles, relPath)
			res.Errors = append(res.Errors, IndexError{FilePath: relPath, Error: fmt.Sprintf("import binding persistence: %v", err)})
			res.Quality.AddFile(quality)
		})
		return
	}
	idx.updateIndexResult(func() {
		res.FileCount++
		res.NodeCount += len(result.Nodes)
		res.EdgeCount += len(result.Edges)
		result.Quality.FilePath = relPath
		result.Quality.Language = lang
		result.Quality.Finalize()
		res.Quality.AddFile(result.Quality)
		if parseErrs := result.Quality.DiagnosticCount(basetypes.DiagnosticParseError); parseErrs > 0 {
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

// addBuildIdentityDiagnostics records non-fatal missing build identities once per file.
func addBuildIdentityResolutionDiagnostics(quality *basetypes.FileQualitySummary, nodes []*basetypes.Node, issues []buildidentity.Resolution, filePath string) {
	if quality == nil {
		return
	}
	for _, issue := range issues {
		code := basetypes.DiagnosticBuildIdentityMissing
		switch issue.Status {
		case buildidentity.ResolutionAmbiguous:
			code = basetypes.DiagnosticBuildIdentityAmbiguous
		case buildidentity.ResolutionInvalid:
			code = basetypes.DiagnosticBuildIdentityInvalid
		}
		quality.AddDiagnostic(basetypes.StageDiagnostic{Code: code, Message: issue.Message, FilePath: filePath})
		quality.SetOverallStatus(basetypes.StageStatusPartial)
	}
	if len(issues) > 0 {
		return
	}
	for _, node := range nodes {
		if node == nil || node.AccessScopeState != basetypes.AccessScopeStateIncomplete {
			continue
		}
		for _, boundary := range callable.AccessScopes(node) {
			if (boundary.Scope == basetypes.AccessScopeAssembly || boundary.Scope == basetypes.AccessScopeCompilationModule) && boundary.Identity == "" {
				quality.AddDiagnostic(basetypes.StageDiagnostic{Code: basetypes.DiagnosticBuildIdentityMissing, Message: "build identity is unavailable for an access scope", FilePath: filePath})
				quality.SetOverallStatus(basetypes.StageStatusPartial)
				return
			}
		}
	}
}

func addBuildIdentityDiagnostics(quality *basetypes.FileQualitySummary, nodes []*basetypes.Node, filePath string) {
	addBuildIdentityResolutionDiagnostics(quality, nodes, nil, filePath)
}

// identityFailureDiagnostic maps typed provider failures to stable quality codes.
func identityFailureDiagnostic(err error) string {
	switch {
	case errors.Is(err, buildidentity.ErrManifestAmbiguous):
		return basetypes.DiagnosticBuildIdentityAmbiguous
	case errors.Is(err, buildidentity.ErrManifestInvalid), errors.Is(err, buildidentity.ErrIdentityInvalid):
		return basetypes.DiagnosticBuildIdentityInvalid
	default:
		return basetypes.DiagnosticExtractionFailed
	}
}
func failedFileQuality(relPath, language string, quality basetypes.FileQualitySummary, code string, err error) basetypes.FileQualitySummary {
	if quality.FilePath == "" {
		quality.FilePath = relPath
	}
	if quality.Language == "" {
		quality.Language = language
	}
	quality.SetOverallStatus(basetypes.StageStatusFailed)
	message := "file processing failed"
	if err != nil && err.Error() != "" {
		message = err.Error()
	}
	quality.AddDiagnostic(basetypes.StageDiagnostic{Code: code, Message: message, FilePath: relPath})
	return quality
}

// extractFile performs in-process parsing of a single file.
func (idx *Indexer) extractFile(relPath string, lang string, src []byte, pc *basetypes.ParserContext) (*basetypes.ExtractionResult, error) {
	ext, ok := idx.registry.GetByLanguage(lang)
	if !ok {
		return nil, fmt.Errorf("no extractor for language %q", lang)
	}
	return ext.Extract(relPath, src, pc)
}
