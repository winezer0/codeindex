package indexer3

import (
	"go.uber.org/zap"

	"github.com/winezer0/codeindex/resolver3"
	"github.com/winezer0/codeindex/resolver3/crossrepo"
	"github.com/winezer0/codeindex/resolver3/imports"
	"github.com/winezer0/codeindex/resolver3/passes"
)

func (idx *Indexer3) shouldRunSemanticEnrichment() bool {
	return idx.semanticMgr != nil && !idx.config.DisableSemanticEnrichment
}

// Phase2ResolveEdges resolves UNRS placeholder edges to concrete graph nodes.
// Runs after all files are parsed. Includes imports, dataflow materialization,
// type inference, bare-name binding, and cross-repo resolution.
func (idx *Indexer3) Phase2ResolveEdges() {
	if idx.resolver == nil {
		idx.resolver = resolver3.New(idx.graph)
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
	idx.resolveTypeScriptAliases()

	if idx.resolver != nil && idx.resolver.Graph() != nil {
		cr := crossrepo.NewCrossRepoResolver(idx.resolver.Graph())
		if idx.workspaceFn != nil {
			cr.SetWorkspaceMembership(idx.workspaceFn)
		}
		cr.ResolveAll()
	}

	if idx.packageIndex != nil {
		imports.SetPackageIndex(idx.packageIndex)
	}

	imports.ResolveRelativeImports(idx.resolver.Graph())
	imports.ResolveNPMImports(idx.resolver.Graph())
	imports.ResolveWorkspaceImports(idx.resolver.Graph())
	imports.ResolveGoModuleImports(idx.resolver.Graph())
	imports.ResolveProjectInternalImports(idx.resolver.Graph())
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
}
