package modulelink

import (
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

type bindingDependencyGraph interface {
	BindingDependencyReader
	graph_store.ContextEdgeQueryReader
	graph_store.MutationWriter
}

func ProjectBindingDependencies(input BindingDependencyInput) (int, error) {
	graph, ok := input.Graph.(bindingDependencyGraph)
	if !ok || graph == nil {
		return 0, nil
	}
	desired, err := BuildBindingDependencies(input)
	if err != nil {
		return 0, err
	}
	current, err := graph.QueryEdgesContext(input.Context, graph_store.EdgeQuery{Kinds: []basetypes.EdgeKind{basetypes.EdgeDependsOnModule}})
	if err != nil {
		return 0, err
	}
	result, err := ReconcileBindingDependencies(input.Context, graph, current, desired)
	return result.Added + result.Updated + result.Removed, err
}
