package importgraph

import (
	"context"
	"fmt"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/parser/basetypes"
	langimports "github.com/winezer0/parser/languages/langutils/imports"
)

// PersistParserImportBindings materializes syntax-level import facts for every language.
func PersistParserImportBindings(ctx context.Context, graph graph_store.ContextGraphWriter, relPath, lang string, pc *basetypes.ParserContext, result *basetypes.ExtractionResult) error {
	scopedWriter, ok := graph.(graph_store.ScopedImportBindingWriter)
	if !ok || result == nil || pc == nil || pc.Workspace == nil {
		return nil
	}
	if pc.Workspace.ScopeID == "" {
		return fmt.Errorf("parser workspace scope_id is required for import bindings")
	}
	facts, err := langimports.NormalizeImportBindingFacts(relPath, result.ImportBindingFacts)
	if err != nil {
		return fmt.Errorf("import binding facts for %s: %w", relPath, err)
	}
	result.ImportBindingFacts = facts
	bindings := importBindingFacts(relPath, lang, pc, facts)
	return scopedWriter.ReplaceImportBindingsInScopeContext(ctx, scope.CodeScope{WorkspaceID: pc.Workspace.WorkspaceID, RepoPrefix: pc.Workspace.RepoPrefix, ProjectID: pc.Workspace.ProjectID, ScopeID: pc.Workspace.ScopeID}, relPath, bindings)
}
func importBindingFacts(relPath, lang string, pc *basetypes.ParserContext, facts []basetypes.ImportBindingFact) []graph_store.ImportBinding {
	bindings := make([]graph_store.ImportBinding, 0, len(facts))
	for _, fact := range facts {
		moduleClass := fact.ModuleClass
		if moduleClass == basetypes.ModuleUnknown {
			moduleClass = langimports.ClassifyImportModule(pc, lang, fact.ImportPath)
		}
		resolutionState := fact.ResolutionState
		if resolutionState == basetypes.ResolutionUnspecified {
			resolutionState = basetypes.ImportTargetClassification(moduleClass).State
		}
		bindings = append(bindings, graph_store.ImportBinding{
			WorkspaceID: pc.Workspace.WorkspaceID, ScopeID: pc.Workspace.ScopeID,
			RepoPrefix: pc.Workspace.RepoPrefix, ProjectID: pc.Workspace.ProjectID,
			FilePath: relPath, Language: lang, ImportSiteID: fact.ImportSiteID, RawImportPath: fact.RawImportPath,
			ImportPath: fact.ImportPath,
			LocalName:  fact.LocalName, ImportedName: fact.ImportedName,
			ExportedName: fact.ExportedName, DeclaredPackageName: fact.DeclaredPackageName,
			UnitHint: fact.UnitHint, StartLine: fact.StartLine,
			StartCol: fact.StartCol, BindingOrdinal: fact.BindingOrdinal,
			BindingKind: fact.BindingKind, ResolutionSource: fact.ResolutionSource,
			Origin: fact.Origin, ModuleClass: moduleClass,
			ResolutionState: resolutionState,
		})
	}
	return bindings
}

// ImportBindingFacts converts parser facts into scoped graph bindings.
func ImportBindingFacts(relPath, lang string, pc *basetypes.ParserContext, facts []basetypes.ImportBindingFact) []graph_store.ImportBinding {
	return importBindingFacts(relPath, lang, pc, facts)
}
