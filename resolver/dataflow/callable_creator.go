package dataflow

import (
	"context"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/modelutils/graphcopy"
)

// inheritCallableCreator transfers creator identity only from the actual resolved invocation.
func inheritCallableCreator(ctx context.Context, graph graph_store.ContextReader, result *basetypes.Edge, callee string) error {
	caller, _ := result.Meta[basetypes.MetaCallerCallable].(string)
	if caller == "" {
		return nil
	}
	edges, err := graph_store.ReadOutEdgesStrict(ctx, graph, caller)
	if err != nil {
		return err
	}
	var selected basetypes.CallableCreator
	for _, call := range edges {
		if call.Kind != basetypes.EdgeCalls || call.To != callee || !sameCandidateCall(call, result) {
			continue
		}
		creator := basetypes.CallableCreatorFromEdge(call)
		if !creator.Valid() || (selected.Valid() && selected != creator) {
			return nil
		}
		selected = creator
	}
	if selected.Valid() {
		result.Meta = graphcopy.CloneMeta(result.Meta)
		selected.Apply(result)
	}
	return nil
}
