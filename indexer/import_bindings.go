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
	bindings := parserImportBindings(relPath, lang, pc, result.Edges)
	return scopedWriter.ReplaceImportBindingsInScopeContext(ctx, scope.CodeScope{WorkspaceID: pc.Workspace.WorkspaceID, RepositoryID: pc.Workspace.RepositoryID, RepoPrefix: pc.Workspace.RepoPrefix, ProjectID: pc.Workspace.ProjectID, ScopeID: pc.Workspace.ScopeID}, relPath, bindings)
}

func parserImportBindings(relPath, lang string, pc *basetypes.ParserContext, edges []*basetypes.Edge) []graph_store.ImportBinding {
	bindings := make([]graph_store.ImportBinding, 0)
	seen := make(map[string]struct{})
	ordinals := make(map[int]int)
	for _, group := range importEdgeGroups(edges) {
		for _, binding := range bindingsFromImportGroup(relPath, lang, pc, group, ordinals) {
			key := bindingKey(binding)
			if _, exists := seen[key]; !exists {
				seen[key] = struct{}{}
				bindings = append(bindings, binding)
			}
		}
	}
	return bindings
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
	if edge := structuredImportEdge(group); edge != nil {
		path, _ := importEdgeTarget(edge)
		mapped, _ := importBindingMap(edge)
		return mappedBindings(relPath, lang, pc, edge, path, mapped, ordinals)
	}
	members := importMemberEdges(group)
	if len(members) > 0 {
		return bindingsFromImportEdges(relPath, lang, pc, members, ordinals)
	}
	return bindingsFromImportEdges(relPath, lang, pc, group[:1], ordinals)
}

func structuredImportEdge(group []*basetypes.Edge) *basetypes.Edge {
	for _, edge := range group {
		if _, ok := importBindingMap(edge); ok {
			return edge
		}
	}
	return nil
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
	if mapped, ok := importBindingMap(edge); ok {
		return mappedBindings(relPath, lang, pc, edge, path, mapped, ordinals)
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

func importBindingMap(edge *basetypes.Edge) (map[string]string, bool) {
	if edge.Meta == nil {
		return nil, false
	}
	bindings, ok := edge.Meta[basetypes.MetaImportBindings].(map[string]string)
	return bindings, ok && len(bindings) > 0
}

func mappedBindings(relPath, lang string, pc *basetypes.ParserContext, edge *basetypes.Edge, path string, names map[string]string, ordinals map[int]int) []graph_store.ImportBinding {
	out := make([]graph_store.ImportBinding, 0, len(names))
	locals := make([]string, 0, len(names))
	for local := range names {
		locals = append(locals, local)
	}
	sort.Strings(locals)
	for _, local := range locals {
		out = append(out, newParserBinding(relPath, lang, pc, edge, path, local, names[local], ordinals))
	}
	return out
}

func newParserBinding(relPath, lang string, pc *basetypes.ParserContext, edge *basetypes.Edge, path, local, imported string, ordinals map[int]int) graph_store.ImportBinding {
	col, source, confidence, kind := parserBindingMeta(edge)
	if col == 0 {
		ordinals[edge.Line]++
		col = ordinals[edge.Line]
	}
	return graph_store.ImportBinding{WorkspaceID: pc.Workspace.WorkspaceID, RepositoryID: pc.Workspace.RepositoryID, ScopeID: pc.Workspace.ScopeID, RepoPrefix: pc.Workspace.RepoPrefix, ProjectID: pc.Workspace.ProjectID, FilePath: relPath, Language: lang, ImportPath: path, LocalName: local, ImportedName: imported, DeclaredPackageName: imported, StartLine: edge.Line, StartCol: col, BindingKind: kind, ResolutionSource: source, Confidence: confidence}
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
	return binding.ImportPath + "\x00" + binding.LocalName + "\x00" + binding.ImportedName
}
