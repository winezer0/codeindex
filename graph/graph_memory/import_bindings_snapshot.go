package graph_memory

import (
	"context"
	"sort"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/scope"
)

var _ graph_store.ScopedImportBindingSnapshotReader = (*Graph)(nil)

// ListAllImportBindingsInScopeContext returns a stable copy of every binding
// in a project scope for reverse-dependency analysis.
func (g *Graph) ListAllImportBindingsInScopeContext(ctx context.Context, codeScope scope.CodeScope) ([]graph_store.ImportBinding, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := scope.ValidateCodeScope(codeScope); err != nil {
		return nil, err
	}
	if _, err := g.requireRegisteredScope(codeScope.ScopeID); err != nil {
		return nil, err
	}
	g.importBindingsMu.RLock()
	defer g.importBindingsMu.RUnlock()
	bindings := make([]graph_store.ImportBinding, 0)
	for _, rows := range g.importBindings {
		for _, binding := range rows {
			if binding.ScopeID == codeScope.ScopeID && binding.ProjectID == codeScope.ProjectID {
				bindings = append(bindings, binding)
			}
		}
	}
	sort.Slice(bindings, func(i, j int) bool {
		if bindings[i].FilePath != bindings[j].FilePath {
			return bindings[i].FilePath < bindings[j].FilePath
		}
		if bindings[i].StartLine != bindings[j].StartLine {
			return bindings[i].StartLine < bindings[j].StartLine
		}
		return bindings[i].BindingOrdinal < bindings[j].BindingOrdinal
	})
	return bindings, nil
}
