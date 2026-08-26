package resolver

import (
	"strings"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/parser/basetypes"
)

// applyImportBinding replaces a local import identifier with its persisted module path.
func (r *Resolver) applyImportBinding(ctx *ResolverContext, edge *basetypes.Edge, target *basetypes.ToNode) error {
	if r == nil || edge == nil || target == nil {
		return nil
	}
	aliases := importBindingAliases(edge, target)
	if len(aliases) == 0 {
		return nil
	}
	for _, alias := range aliases {
		if imported, ok := ctx.importedSymbolForEdge(edge, alias); ok && imported.importPath != "" {
			target.PkgName = imported.importPath
			markResolvedImportPath(edge, imported.importPath)
			applyReceiverImportBinding(edge, alias, imported.importPath)
			return nil
		}
		imported, ok, err := r.importedSymbolFromGraph(ctx, edge, alias)
		if err != nil {
			return err
		}
		if ok {
			target.PkgName = imported.importPath
			markResolvedImportPath(edge, imported.importPath)
			applyReceiverImportBinding(edge, alias, imported.importPath)
			return nil
		}
	}
	scopedReader, ok := r.graph.(graph_store.ScopedImportBindingReader)
	if !ok {
		return nil
	}
	caller, err := graph_store.ReadNodeStrict(ctx.context, r.graph, edge.From)
	if err != nil {
		return err
	}
	if caller == nil || caller.FilePath == "" {
		return nil
	}
	if caller.ScopeID == "" {
		return nil
	}
	bindings, err := scopedReader.ListImportBindingsInScopeContext(ctx.context, scope.CodeScope{WorkspaceID: caller.WorkspaceID, RepoPrefix: caller.RepoPrefix, ProjectID: caller.ProjectID, ScopeID: caller.ScopeID}, caller.FilePath)
	if err != nil {
		return err
	}
	for _, binding := range bindings {
		if containsString(aliases, binding.LocalName) && binding.ImportPath != "" {
			target.PkgName = binding.ImportPath
			markResolvedImportPath(edge, binding.ImportPath)
			applyReceiverImportBinding(edge, binding.LocalName, binding.ImportPath)
			return nil
		}
	}
	return nil
}

// markResolvedImportPath carries an exact resolver import binding to later enrichment stages.
func markResolvedImportPath(edge *basetypes.Edge, importPath string) {
	if edge == nil || importPath == "" {
		return
	}
	if edge.Meta == nil {
		edge.Meta = make(map[string]any)
	}
	edge.Meta[basetypes.MetaImportPath] = importPath
}

// importedSymbolFromGraph reads exact import-edge metadata when the resolver context lacks a binding row.
func (r *Resolver) importedSymbolFromGraph(ctx *ResolverContext, edge *basetypes.Edge, alias string) (importedSymbol, bool, error) {
	if r == nil || r.graph == nil || ctx == nil || edge == nil || alias == "" {
		return importedSymbol{}, false, nil
	}
	edges, err := graph_store.ReadEdgesByKindStrict(ctx.context, r.graph, basetypes.EdgeImports)
	if err != nil {
		return importedSymbol{}, false, err
	}
	caller := ctx.nodeByID[edge.From]
	for candidate := range edges {
		if candidate == nil || canonicalGraphPath(candidate.SourceFile) != canonicalGraphPath(edge.SourceFile) {
			continue
		}
		if caller != nil {
			importer := ctx.nodeByID[candidate.From]
			if importer != nil && importer.ScopeID != caller.ScopeID {
				continue
			}
		}
		importPath := ""
		if candidate.Meta != nil {
			importPath, _ = candidate.Meta[basetypes.MetaImportPath].(string)
		}
		if importPath == "" {
			importPath = basetypes.ParseUnifiedNodeID(candidate.To).PkgName
		}
		candidateAlias := candidate.Alias
		if candidateAlias == "" {
			candidateAlias = lastPathComp(canonicalGraphPath(importPath))
		}
		if candidateAlias != alias || importPath == "" {
			continue
		}
		return importedSymbol{importPath: importPath, moduleClass: candidate.TargetModuleClass, targetFileID: candidate.To}, true, nil
	}
	return importedSymbol{}, false, nil
}

// importBindingAliases returns only parser-proven local aliases for a target or qualified receiver.
func importBindingAliases(edge *basetypes.Edge, target *basetypes.ToNode) []string {
	if edge == nil || target == nil {
		return nil
	}
	var aliases []string
	add := func(value string) {
		value = strings.TrimSpace(value)
		if value == "" || value == "*" || strings.Contains(value, "/") || containsString(aliases, value) {
			return
		}
		aliases = append(aliases, value)
	}
	add(target.PkgName)
	if edge.Meta != nil {
		if receiverType, ok := edge.Meta[basetypes.MetaReceiverType].(string); ok {
			add(qualifiedReceiverPackage(receiverType))
			add(simpleTypeName(receiverType))
		}
	}
	return aliases
}

// containsString reports whether a string is already present in a small alias list.
func containsString(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}

func applyReceiverImportBinding(edge *basetypes.Edge, localName, importPath string) {
	if edge == nil || edge.Meta == nil || localName == "" || importPath == "" {
		return
	}
	if strings.HasPrefix(strings.TrimSpace(importPath), ".") {
		return
	}
	receiverType, _ := edge.Meta[basetypes.MetaReceiverType].(string)
	if simpleTypeName(receiverType) != localName {
		return
	}
	qualified := strings.ReplaceAll(strings.TrimSpace(importPath), "/", ".")
	if qualified != "" && qualified != localName {
		edge.Meta[basetypes.MetaReceiverType] = qualified
	}
}

func applyReceiverImportPath(edge *basetypes.Edge, importPath string) {
	path := strings.TrimSuffix(strings.TrimSpace(importPath), "/")
	if path == "" {
		return
	}
	localName := path
	if index := strings.LastIndexAny(localName, "/."); index >= 0 && index+1 < len(localName) {
		localName = localName[index+1:]
	}
	applyReceiverImportBinding(edge, localName, path)
}
