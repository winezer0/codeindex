package queryserv

import (
	"context"

	"github.com/winezer0/codeindex/graph/graphquery/dataflow"
	querypolicy "github.com/winezer0/codeindex/graph/graphquery/policy"
	"github.com/winezer0/codeindex/tools/queryprojection"
	"github.com/winezer0/codeindex/tools/toolscontract"
)

// QueryLocalDataFlow exposes native local context on the same graph/overlay lease as flow searches.
func (s *Service) QueryLocalDataFlow(ctx context.Context, request toolscontract.LocalDataFlowRequest) (toolscontract.LocalDataFlowResult, error) {
	identity, err := s.querySnapshotIdentity(ctx, request.ExpectedSnapshotIdentity)
	if err != nil {
		return toolscontract.LocalDataFlowResult{}, err
	}
	if request.NodeID == "" || request.MaxEdges < 0 {
		return toolscontract.LocalDataFlowResult{}, toolscontract.ErrInvalidFlowQuery
	}
	node, err := s.store.GetNodeContext(ctx, request.NodeID)
	if err != nil {
		return toolscontract.LocalDataFlowResult{}, err
	}
	if !nodeMatchesScopeFilter(node, request.Scope) {
		return toolscontract.LocalDataFlowResult{}, toolscontract.ErrNodeNotFound
	}
	native, err := dataflow.OutEdges(ctx, s.store, request.NodeID, querypolicy.Budget{MaxEdges: request.MaxEdges})
	if err != nil {
		return toolscontract.LocalDataFlowResult{}, err
	}
	edges, err := filterEdgesByScope(ctx, s.store, native.Edges, request.Scope)
	if err != nil {
		return toolscontract.LocalDataFlowResult{}, err
	}
	result := toolscontract.LocalDataFlowResult{SnapshotIdentity: identity,
		Edges: make([]toolscontract.EdgeInfo, 0, len(edges)), Truncation: queryprojection.TruncationFromNative(native.Truncation)}
	for _, edge := range edges {
		result.Edges = append(result.Edges, queryprojection.EdgeInfoFromEdge(edge))
	}
	return result, ctx.Err()
}
