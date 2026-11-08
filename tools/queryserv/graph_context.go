package queryserv

import (
	"context"

	querypolicy "github.com/winezer0/codeindex/graph/graphquery/policy"
	"github.com/winezer0/codeindex/graph/graphquery/traverse"
	"github.com/winezer0/codeindex/tools/queryprojection"
	"github.com/winezer0/codeindex/tools/toolscontract"
)

var _ toolscontract.GraphContextService = (*Service)(nil)

// QueryGraphContext exposes the existing native traversal under the active snapshot lease.
func (s *Service) QueryGraphContext(ctx context.Context, request toolscontract.GraphContextRequest) (toolscontract.GraphContextResult, error) {
	identity, err := s.querySnapshotIdentity(ctx, request.ExpectedSnapshotIdentity)
	if err != nil {
		return toolscontract.GraphContextResult{}, err
	}
	projection := querypolicy.ProjectionPersistedOnly
	if request.IncludeProjections {
		projection = querypolicy.ProjectionEnabled
	}
	budget := request.Budget
	native, err := traverse.TraverseContext(ctx, s.store, traverse.Request{
		StartID: request.RootID, Direction: traverse.TraversalDirection(request.Direction), EdgeKinds: request.EdgeKinds,
		Budget: querypolicy.Budget{MaxNodes: budget.MaxNodes, MaxEdges: budget.MaxEdges, MaxDepth: budget.MaxDepth,
			MaxPaths: budget.MaxPaths, MaxStates: budget.MaxStates, MaxFanout: budget.MaxFanout, MaxCandidates: budget.MaxCandidates},
		Confidence: toGraphQueryConfidence(request.Confidence), ProjectionMode: projection,
	})
	if err != nil {
		return toolscontract.GraphContextResult{}, err
	}
	result := toolscontract.GraphContextResult{SnapshotIdentity: identity, Truncation: toolscontract.QueryTruncation{
		Truncated: native.Truncation.Truncated, Reasons: append([]string(nil), native.Truncation.Reasons...),
		ScannedNodes: native.Truncation.ScannedNodes, ScannedEdges: native.Truncation.ScannedEdges, Depth: native.Truncation.Depth,
	}}
	for _, node := range native.Nodes {
		result.Nodes = append(result.Nodes, queryprojection.EvidenceNodeInfoFromNode(node))
	}
	for _, edge := range native.Edges {
		result.Edges = append(result.Edges, queryprojection.EdgeInfoFromEdge(edge))
	}
	return result, ctx.Err()
}
