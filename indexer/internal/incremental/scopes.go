package incremental

import (
	"context"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/scope"
)

// ListScopes returns persisted scopes when the graph supports scope lookup,
// otherwise it returns the caller-provided precontext fallback.
func ListScopes(ctx context.Context, reader graph_store.ContextReader, filter scope.ScopeFilter, fallback []scope.CodeScope) ([]scope.CodeScope, error) {
	if ctx == nil {
		return nil, graph_store.ErrNilContext
	}
	if registry, ok := reader.(graph_store.ScopeRegistry); ok {
		values, err := registry.ListScopesContext(ctx, filter)
		if err != nil {
			return nil, err
		}
		if len(values) > 0 {
			return values, nil
		}
	}
	return fallback, nil
}
