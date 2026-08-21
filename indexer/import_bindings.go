package indexer

import (
	"context"
	"fmt"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/parser/basetypes"
)

// persistParserImportBindings materializes syntax-level import facts for every language.
func (idx *Indexer) persistParserImportBindings(ctx context.Context, relPath, lang string, pc *basetypes.ParserContext, result *basetypes.ExtractionResult) error {
	scopedWriter, ok := idx.graph.(graph_store.ScopedImportBindingWriter)
	if !ok || result == nil || pc == nil || pc.Workspace == nil {
		return nil
	}
	if pc.Workspace.ScopeID == "" {
		return fmt.Errorf("parser workspace scope_id is required for import bindings")
	}
	facts, err := basetypes.BuildImportBindingFacts(result.Edges, result.ImportBindingFacts)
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
		bindings = append(bindings, graph_store.ImportBinding{
			WorkspaceID: pc.Workspace.WorkspaceID, ScopeID: pc.Workspace.ScopeID,
			RepoPrefix: pc.Workspace.RepoPrefix, ProjectID: pc.Workspace.ProjectID,
			FilePath: relPath, Language: lang, ImportPath: fact.ImportPath,
			LocalName: fact.LocalName, ImportedName: fact.ImportedName,
			DeclaredPackageName: fact.ImportedName, StartLine: fact.StartLine,
			StartCol: fact.StartCol, BindingOrdinal: fact.BindingOrdinal,
			BindingKind: fact.BindingKind, ResolutionSource: fact.ResolutionSource,
			Confidence: fact.Confidence,
		})
	}
	return bindings
}

func parserImportBindings(relPath, lang string, pc *basetypes.ParserContext, edges []*basetypes.Edge) []graph_store.ImportBinding {
	bindings, _ := parserImportBindingsWithError(relPath, lang, pc, edges)
	return bindings
}

func parserImportBindingsWithError(relPath, lang string, pc *basetypes.ParserContext, edges []*basetypes.Edge) ([]graph_store.ImportBinding, error) {
	facts, err := basetypes.BuildImportBindingFacts(edges, nil)
	if err != nil {
		return nil, err
	}
	return importBindingFacts(relPath, lang, pc, facts), nil
}

func importEdgeGroups(edges []*basetypes.Edge) [][]*basetypes.Edge {
	groups := make(map[string][]*basetypes.Edge)
	keys := make([]string, 0)
	for _, edge := range edges {
		if edge == nil || edge.Kind != basetypes.EdgeImports {
			continue
		}
		path, _ := importEdgeTarget(edge)
		if path == "" {
			continue
		}
		key := importEdgeGroupKey(edge, path)
		if _, exists := groups[key]; !exists {
			keys = append(keys, key)
		}
		groups[key] = append(groups[key], edge)
	}
	sort.Strings(keys)
	out := make([][]*basetypes.Edge, 0, len(keys))
	for _, key := range keys {
		out = append(out, groups[key])
	}
	return out
}

func importEdgeGroupKey(edge *basetypes.Edge, path string) string {
	return edge.SourceFile + "\x00" + strconv.Itoa(edge.Line) + "\x00" + path
}

func bindingsFromImportGroup(relPath, lang string, pc *basetypes.ParserContext, group []*basetypes.Edge, ordinals map[int]int) []graph_store.ImportBinding {
	members := importMemberEdges(group)
	if len(members) > 0 {
		return bindingsFromImportEdges(relPath, lang, pc, members, ordinals)
	}
	return bindingsFromImportEdges(relPath, lang, pc, group[:1], ordinals)
}

func importMemberEdges(group []*basetypes.Edge) []*basetypes.Edge {
	members := make([]*basetypes.Edge, 0, len(group))
	for _, edge := range group {
		path, imported := importEdgeTarget(edge)
		if edge.Alias != "" || imported != path {
			members = append(members, edge)
		}
	}
	return members
}

func bindingsFromImportEdges(relPath, lang string, pc *basetypes.ParserContext, edges []*basetypes.Edge, ordinals map[int]int) []graph_store.ImportBinding {
	bindings := make([]graph_store.ImportBinding, 0, len(edges))
	for _, edge := range edges {
		bindings = append(bindings, bindingsFromImportEdge(relPath, lang, pc, edge, ordinals)...)
	}
	return bindings
}

func bindingsFromImportEdge(relPath, lang string, pc *basetypes.ParserContext, edge *basetypes.Edge, ordinals map[int]int) []graph_store.ImportBinding {
	if edge == nil || edge.Kind != basetypes.EdgeImports {
		return nil
	}
	path, imported := importEdgeTarget(edge)
	if path == "" {
		return nil
	}
	local := edge.Alias
	if local == "" {
		local = imported
	}
	if local == "" || local == path {
		local = importPathLeaf(path)
	}
	return []graph_store.ImportBinding{newParserBinding(relPath, lang, pc, edge, path, local, imported, ordinals)}
}

func importEdgeTarget(edge *basetypes.Edge) (string, string) {
	to := basetypes.ParseToNode(edge.To)
	path, imported := to.PkgName, to.Name
	if edge.Meta == nil {
		return path, imported
	}
	if value, ok := edge.Meta[basetypes.MetaImportPath].(string); ok && value != "" {
		path = value
	}
	if value, ok := edge.Meta[basetypes.MetaImportedName].(string); ok && value != "" {
		imported = value
	}
	return path, imported
}

func newParserBinding(relPath, lang string, pc *basetypes.ParserContext, edge *basetypes.Edge, path, local, imported string, ordinals map[int]int) graph_store.ImportBinding {
	col, source, confidence, kind := parserBindingMeta(edge)
	locationKey := edge.Line*100000 + col
	ordinal := ordinals[locationKey]
	ordinals[locationKey] = ordinal + 1
	return graph_store.ImportBinding{WorkspaceID: pc.Workspace.WorkspaceID, ScopeID: pc.Workspace.ScopeID, RepoPrefix: pc.Workspace.RepoPrefix, ProjectID: pc.Workspace.ProjectID, FilePath: relPath, Language: lang, ImportPath: path, LocalName: local, ImportedName: imported, DeclaredPackageName: imported, StartLine: edge.Line, StartCol: col, BindingOrdinal: ordinal, BindingKind: kind, ResolutionSource: source, Confidence: confidence}
}

func parserBindingMeta(edge *basetypes.Edge) (int, string, string, string) {
	if edge.Meta == nil {
		return 0, basetypes.ImportBindingSourceParserHeuristic, basetypes.ImportBindingConfidenceExact, basetypes.ImportBindingKindParser
	}
	col, _ := edge.Meta[basetypes.MetaImportStartCol].(int)
	source, _ := edge.Meta[basetypes.MetaBindingSource].(string)
	confidence, _ := edge.Meta[basetypes.MetaBindingConfidence].(string)
	kind, _ := edge.Meta[basetypes.MetaBindingKind].(string)
	if source == "" {
		source = basetypes.ImportBindingSourceParserHeuristic
	}
	if confidence == "" {
		confidence = basetypes.ImportBindingConfidenceExact
	}
	if kind == "" {
		kind = basetypes.ImportBindingKindParser
	}
	return col, source, confidence, kind
}

func importPathLeaf(path string) string {
	return strings.TrimSuffix(filepath.Base(strings.ReplaceAll(path, ".", "/")), filepath.Ext(path))
}

func bindingKey(binding graph_store.ImportBinding) string {
	return strings.Join([]string{
		binding.ScopeID, binding.ProjectID, binding.FilePath,
		binding.ImportPath, binding.LocalName, binding.ImportedName,
		strconv.Itoa(binding.StartLine), strconv.Itoa(binding.StartCol),
		strconv.Itoa(binding.BindingOrdinal),
	}, "\x00")
}
