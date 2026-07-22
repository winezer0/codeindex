package indexer

import (
	"go.uber.org/zap"

	"github.com/winezer0/codeindex/enrich"
	resolverpipeline "github.com/winezer0/codeindex/resolver/pipeline"
)

func (idx *Indexer) shouldRunSemanticEnrichment() bool {
	return idx.semanticMgr != nil && !idx.config.DisableSemanticEnrichment
}

// Phase2EnrichGraph performs deterministic graph enhancement without resolving UNRS semantic placeholders.
func (idx *Indexer) Phase2EnrichGraph() {
	if idx == nil || idx.graph == nil {
		return
	}
	ctx := idx.prectx
	enrich.Run(enrich.Input{
		Graph:        idx.graph,
		Specs:        ctx.Manifests,
		Workspace:    ctx.Workspace,
		Members:      ctx.Members,
		PackageIndex: ctx.PackageIndex,
		TSAliasCache: ctx.TSAliasCache,
		RepoPrefix:   ctx.Repo.RepoPrefix,
		RootPath:     ctx.Repo.RootPath,
		Logger:       idx.logger,
	})
}

// Phase3ResolveGraph performs cross-file graph-level resolution and resolver semantic enhancement.
func (idx *Indexer) Phase3ResolveGraph() {
	if idx == nil || idx.graph == nil {
		return
	}
	var lspHelper any
	repo := idx.prectx.Repo
	if idx.config.EnableLSP && idx.semanticMgr != nil {
		lspHelper = idx.semanticMgr.BuildLSPHelper(repo.RootPath, repo.RepoPrefix)
	}

	res := resolverpipeline.Run(resolverpipeline.Input{
		Graph:               idx.graph,
		Resolver:            idx.resolver,
		WorkspaceMembership: idx.workspaceFn,
		LSPHelper:           lspHelper,
	})
	idx.resolver = res.Resolver

	if idx.shouldRunSemanticEnrichment() {
		roots := map[string]string{repo.RepoPrefix: repo.RootPath}
		if results, err := idx.semanticMgr.EnrichAll(idx.graph, roots); err != nil {
			idx.logger.Warn("semantic enrichment failed", zap.Error(err))
		} else if len(results) > 0 {
			idx.logger.Info("semantic enrichment completed", zap.Int("providers", len(results)))
		}
	}

	resolverpipeline.ResolveContracts(resolverpipeline.ContractInput{
		Graph:      idx.graph,
		RepoPrefix: repo.RepoPrefix,
		RootPath:   repo.RootPath,
	})
}
