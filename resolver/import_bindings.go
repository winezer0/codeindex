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
	localName := strings.TrimSpace(target.PkgName)
	if localName == "" || localName == "*" {
		if receiverType, _ := edge.Meta[basetypes.MetaReceiverType].(string); receiverType != "" {
			localName = simpleTypeName(receiverType)
		}
	}
	if localName == "" || localName == "*" || strings.Contains(localName, "/") {
		return nil
	}
	if imported, ok := ctx.importedSymbolForEdge(edge, localName); ok && imported.importPath != "" {
		target.PkgName = imported.importPath
		applyReceiverImportBinding(edge, localName, imported.importPath)
		return nil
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
		if binding.LocalName == localName && binding.ImportPath != "" {
			target.PkgName = binding.ImportPath
			applyReceiverImportBinding(edge, localName, binding.ImportPath)
			return nil
		}
	}
	return nil
}

func applyReceiverImportBinding(edge *basetypes.Edge, localName, importPath string) {
	if edge == nil || edge.Meta == nil || localName == "" || importPath == "" {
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
