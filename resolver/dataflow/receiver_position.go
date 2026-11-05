package dataflow

import (
	"context"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// positionalArgumentTarget consults the exact indexed call before selecting its declaration slot.
func positionalArgumentTarget(ctx context.Context, graph graph_store.ContextGraphReader, argument *basetypes.Edge, position int) (string, error) {
	mode, err := argumentReceiverMode(ctx, graph, argument)
	if err != nil {
		return "", err
	}
	position, receiver := basetypes.ParameterPositionForCall(position, mode)
	edges, err := graph_store.ReadInEdgesStrict(ctx, graph, argument.To)
	if err != nil {
		return "", err
	}
	var receiverID string
	for _, edge := range edges {
		if edge.Kind != basetypes.EdgeParamOf {
			continue
		}
		node, err := graph_store.ReadNodeStrict(ctx, graph, edge.From)
		if err != nil {
			return "", err
		}
		if node != nil && node.Meta[basetypes.MetaParameterKind] == basetypes.ParameterReceiver {
			if receiverID != "" && receiverID != node.ID {
				return "", nil
			}
			receiverID = node.ID
		}
	}
	if receiver || receiverID != "" && mode == "" {
		if mode == "" {
			return "", nil
		}
		return receiverID, nil
	}
	return paramNodeAtPosition(ctx, graph, argument.To, position)
}

// argumentReceiverMode requires a single convention at the same concrete call occurrence.
func argumentReceiverMode(ctx context.Context, graph graph_store.ContextGraphReader, argument *basetypes.Edge) (string, error) {
	owner, err := graph_store.ReadNodeStrict(ctx, graph, argument.To)
	if err != nil {
		return "", err
	}
	if owner != nil && (owner.Meta[basetypes.MetaReceiverBinding] == basetypes.CallReceiverNone || owner.Meta[basetypes.MetaReceiverBinding] == basetypes.CallReceiverClass) {
		return basetypes.CallReceiverNone, nil
	}
	caller, _ := argument.Meta[basetypes.MetaCallerCallable].(string)
	if caller == "" || argument.SourceCol == 0 {
		return "", nil
	}
	edges, err := graph_store.ReadOutEdgesStrict(ctx, graph, caller)
	if err != nil {
		return "", err
	}
	var mode string
	seen := false
	for _, edge := range edges {
		if edge.Kind != basetypes.EdgeCalls || edge.To != argument.To || edge.SourceFile != argument.SourceFile || edge.Line != argument.Line || edge.SourceCol != argument.SourceCol {
			continue
		}
		observed, _ := edge.Meta[basetypes.MetaCallReceiverMode].(string)
		if seen && observed != mode {
			return "", nil
		}
		mode, seen = observed, true
	}
	return mode, nil
}
