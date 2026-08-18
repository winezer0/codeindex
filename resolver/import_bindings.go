package resolver

import (
	"context"
	"strings"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// applyImportBinding replaces a local import identifier with its persisted module path.
func (r *Resolver) applyImportBinding(edge *basetypes.Edge, target *basetypes.ToNode) {
	if r == nil || edge == nil || target == nil || target.PkgName == "" || strings.Contains(target.PkgName, "/") {
		return
	}
	reader, ok := r.graph.(graph_store.ImportBindingReader)
	if !ok {
		return
	}
	caller := graph_store.ReadNodeOrZero(context.Background(), r.graph, edge.From)
	if caller == nil || caller.FilePath == "" {
		return
	}
	bindings, err := reader.ListImportBindings(caller.RepoPrefix, caller.ProjectID, caller.FilePath)
	if err != nil {
		return
	}
	for _, binding := range bindings {
		if binding.LocalName == target.PkgName && binding.ImportPath != "" {
			target.PkgName = binding.ImportPath
			return
		}
	}
}
