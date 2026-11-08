package valueendpoint

import (
	"context"
	"sort"

	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

const endpointSlotTraversalDepth = 1

// DiscoverReturnIndexes derives source return slots from returns_to edges.
func DiscoverReturnIndexes(ctx context.Context, provider Source, nodeID string) ([]int, error) {
	return discoverEndpointSlots(ctx, provider, slotQuery{nodeID: nodeID, direction: toolscontract.GraphContextForward, edgeKind: basetypes.EdgeReturnsTo, returns: true})
}

// DiscoverArgumentIndexes derives sink argument slots from arg_of edges.
func DiscoverArgumentIndexes(ctx context.Context, provider Source, nodeID string) ([]int, error) {
	return discoverEndpointSlots(ctx, provider, slotQuery{nodeID: nodeID, direction: toolscontract.GraphContextBackward, edgeKind: basetypes.EdgeArgOf})
}

type slotQuery struct {
	nodeID    string
	direction toolscontract.GraphContextDirection
	edgeKind  basetypes.EdgeKind
	returns   bool
}

// discoverEndpointSlots reads explicit slot evidence without inventing missing indexes.
func discoverEndpointSlots(ctx context.Context, provider Source, query slotQuery) ([]int, error) {
	nodeID, direction, edgeKind, returns := query.nodeID, query.direction, query.edgeKind, query.returns
	if provider == nil || nodeID == "" {
		return nil, nil
	}
	subgraph, err := readContext(ctx, provider, toolscontract.GraphContextRequest{
		RootID:             nodeID,
		Direction:          direction,
		EdgeKinds:          []basetypes.EdgeKind{edgeKind},
		Budget:             toolscontract.FlowQueryBudget{MaxNodes: 256, MaxEdges: 1024, MaxDepth: endpointSlotTraversalDepth},
		IncludeProjections: false,
	})
	if err != nil && !completeIncidentSlots(err) {
		return nil, err
	}
	seen := make(map[int]struct{})
	if subgraph == nil {
		return nil, nil
	}
	for _, edge := range subgraph.Edges {
		if edge.Kind != edgeKind {
			continue
		}
		if returns && edge.From == nodeID && edge.HasReturnPosition {
			seen[edge.ReturnPosition] = struct{}{}
		}
		if !returns && edge.To == nodeID && edge.HasArgIndex {
			seen[edge.ArgIndex] = struct{}{}
		}
	}
	result := make([]int, 0, len(seen))
	for index := range seen {
		result = append(result, index)
	}
	sort.Ints(result)
	return result, nil
}

// completeIncidentSlots distinguishes complete root adjacency from deeper context.
// Native BFS finishes the root layer before probing the depth frontier. A depth-only
// boundary at one hop cannot hide another incident slot; any work-loss reason still fails.
func completeIncidentSlots(err error) bool {
	incomplete, ok := err.(*IncompleteContextError)
	if !ok || incomplete.Cause != nil || incomplete.Result.Truncation.Depth != endpointSlotTraversalDepth || len(incomplete.Result.Truncation.Reasons) == 0 {
		return false
	}
	for _, reason := range incomplete.Result.Truncation.Reasons {
		if reason != toolscontract.TruncationReasonMaxDepth {
			return false
		}
	}
	return true
}
