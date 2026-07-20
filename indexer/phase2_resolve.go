package indexer

import (
	"go.uber.org/zap"

	"github.com/winezer0/codeindex/enrich/importlink"
	"github.com/winezer0/codeindex/resolver"
	"github.com/winezer0/codeindex/resolver/crossrepo"
	"github.com/winezer0/codeindex/resolver/passes"
)

func (idx *Indexer) shouldRunSemanticEnrichment() bool {
	return idx.semanticMgr != nil && !idx.config.DisableSemanticEnrichment
}

// Phase2EnrichGraph 执行确定性图增强，不解析 UNRS 语义占位符。
func (idx *Indexer) Phase2EnrichGraph() {
	if idx == nil || idx.graph == nil {
		return
	}
	idx.materializeModuleContext()
	idx.resolveTypeScriptAliases()
	importlink.ResolveRelativeImports(idx.graph)
	importlink.ResolveFileImports(idx.graph)
	importlink.ResolveNPMImports(idx.graph)
	importlink.ResolveWorkspaceImports(idx.graph)
	importlink.ResolveGoModuleImports(idx.graph)
	importlink.ResolveProjectInternalImports(idx.graph, idx.packageIndex)
	importlink.ResolveExternalImports(idx.graph)
}

// Phase3ResolveGraph 执行跨文件图级解析与 resolver 语义增强。
func (idx *Indexer) Phase3ResolveGraph() {
	if idx == nil || idx.graph == nil {
		return
	}
	if idx.resolver == nil {
		idx.resolver = resolver.New(idx.graph)
	}

	if idx.config.EnableLSP && idx.semanticMgr != nil {
		if lspHelper := idx.semanticMgr.BuildLSPHelper(idx.rootPath, idx.repoPrefix); lspHelper != nil {
			idx.resolver.SetLSPHelper(lspHelper)
		}
	}

	idx.resolver.ResolveAll()
	idx.materializeDataflowParams()
	idx.resolver.InferImplements()
	idx.resolver.InferOverrides()
	idx.resolver.BindBareNames()
	idx.resolver.RebindReceivers()
	idx.resolver.SynthesizeExternalCalls()
	passes.ResolveLanguageBuiltins(idx.resolver.Graph())

	if idx.resolver != nil && idx.resolver.Graph() != nil {
		cr := crossrepo.NewCrossRepoResolver(idx.resolver.Graph())
		if idx.workspaceFn != nil {
			cr.SetWorkspaceMembership(idx.workspaceFn)
		}
		cr.ResolveAll()
	}

	idx.resolver.ResolveSpeculativeDispatch()
	passes.GuardCrossPackageCalls(idx.resolver.Graph())

	if idx.shouldRunSemanticEnrichment() {
		roots := map[string]string{idx.config.RepoPrefix: idx.rootPath}
		if results, err := idx.semanticMgr.EnrichAll(idx.graph, roots); err != nil {
			idx.logger.Warn("semantic enrichment failed", zap.Error(err))
		} else if len(results) > 0 {
			idx.logger.Info("semantic enrichment completed", zap.Int("providers", len(results)))
		}
	}

	idx.resolveContracts()
}
