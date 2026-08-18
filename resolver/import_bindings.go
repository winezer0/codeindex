package resolver

import (
	"context"
	"strings"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// applyImportBinding replaces a local import identifier with its persisted module path.
func (r *Resolver) applyImportBinding(edge *basetypes.Edge, target *basetypes.ToNode) error {
	if r == nil || edge == nil || target == nil || target.PkgName == "" || strings.Contains(target.PkgName, "/") {
		return nil
	}
	reader, ok := r.graph.(graph_store.ImportBindingReader)
	if !ok {
		return nil
	}
	caller, err := graph_store.ReadNodeStrict(context.Background(), r.graph, edge.From)
	if err != nil {
		return err
	}
	if caller == nil || caller.FilePath == "" {
		return nil
	}
	bindings, err := reader.ListImportBindings(caller.RepoPrefix, caller.ProjectID, caller.FilePath)
	if err != nil {
		return err
	}
	for _, binding := range bindings {
		if binding.LocalName == target.PkgName && binding.ImportPath != "" {
			target.PkgName = binding.ImportPath
			return nil
		}
	}
	return nil
}
