package typecandidate

import (
	"context"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

const (
	ReceiverFlowMaxDepth = 16
	ReceiverFlowMaxNodes = 512
)

// ValueFlowResolution contains bounded receiver type evidence and truncation diagnostics.
type ValueFlowResolution struct {
	Resolution Resolution
	Visited    int
	Depth      int
	Truncated  bool
	Reason     basetypes.TypeDecisionReason
}

type valueFlowState struct {
	id    string
	depth int
}

// ResolveReceiverValueFlow traces assignment, argument, and return bindings backwards.
func ResolveReceiverValueFlow(ctx context.Context, reader graph_store.ContextGraphReader, sourceID string) (ValueFlowResolution, error) {
	queue := []valueFlowState{{id: sourceID}}
	visited := map[string]struct{}{sourceID: {}}
	result := ValueFlowResolution{}
	var candidates []Candidate
	for len(queue) > 0 {
		state := queue[0]
		queue = queue[1:]
		result.Visited++
		if state.depth > result.Depth {
			result.Depth = state.depth
		}
		node, err := reader.GetNodeContext(ctx, state.id)
		if err != nil {
			return ValueFlowResolution{}, err
		}
		var current []Candidate
		if node != nil && (node.Kind == basetypes.KindFunction || node.Kind == basetypes.KindMethod || node.Kind == basetypes.KindClosure) {
			current, err = ListReturnTypeCandidates(ctx, reader, state.id)
		} else {
			current, err = ListTypeCandidates(ctx, reader, state.id)
		}
		if err != nil {
			return ValueFlowResolution{}, err
		}
		candidates = append(candidates, current...)
		edges, err := graph_store.ReadInEdgesStrict(ctx, reader, state.id)
		if err != nil {
			return ValueFlowResolution{}, err
		}
		for _, edge := range edges {
			if edge == nil || (edge.Kind != basetypes.EdgeValueFlow && edge.Kind != basetypes.EdgeArgOf && edge.Kind != basetypes.EdgeReturnsTo) {
				continue
			}
			// An argument's type does not define the result type of its callee.
			if edge.Kind == basetypes.EdgeArgOf && node != nil && (node.Kind == basetypes.KindFunction || node.Kind == basetypes.KindMethod || node.Kind == basetypes.KindClosure) {
				continue
			}
			if _, seen := visited[edge.From]; seen {
				continue
			}
			if state.depth >= ReceiverFlowMaxDepth || len(visited) >= ReceiverFlowMaxNodes {
				result.Truncated = true
				result.Reason = basetypes.TypeDecisionValueFlowLimit
				continue
			}
			visited[edge.From] = struct{}{}
			queue = append(queue, valueFlowState{id: edge.From, depth: state.depth + 1})
		}
	}
	result.Resolution = ResolveCandidateSet(candidates, nil)
	return result, nil
}
