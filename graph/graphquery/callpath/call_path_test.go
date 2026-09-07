package callpath

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graphquery"
	querypolicy "github.com/winezer0/codeindex/graph/graphquery/policy"
	"github.com/winezer0/codeindex/graph/graphquery/traverse"
	"github.com/winezer0/parser/basetypes"
)

type countingTraversal struct {
	graphquery.TraversalQuery
	queries int
}

func (c *countingTraversal) QueryContext(ctx context.Context, request graphquery.QueryRequest) (graphquery.QueryResult, error) {
	c.queries++
	return c.TraversalQuery.QueryContext(ctx, request)
}

func TestTraceToTargetsUsesOneCanonicalQuery(t *testing.T) {
	ctx := context.Background()
	graph := graph_memory.New()
	require.NoError(t, graph.AddBatchContext(ctx, []*basetypes.Node{
		{ID: "source"}, {ID: "middle"}, {ID: "sink-a"}, {ID: "sink-b"},
	}, []*basetypes.Edge{
		{From: "source", To: "middle", Kind: basetypes.EdgeCalls},
		{From: "middle", To: "sink-a", Kind: basetypes.EdgeCalls},
		{From: "middle", To: "sink-b", Kind: basetypes.EdgeCalls},
	}))
	engine, err := traverse.NewEngine(ctx, graph)
	require.NoError(t, err)
	counting := &countingTraversal{TraversalQuery: engine}
	result, err := NewTracer(counting).TraceToTargets(ctx, "source", []string{"sink-a", "sink-b"}, querypolicy.Policy{Budget: querypolicy.Budget{MaxPaths: 1}})
	require.NoError(t, err)
	require.Equal(t, 1, counting.queries)
	require.Len(t, result.Paths["sink-a"], 1)
	require.Len(t, result.Paths["sink-b"], 1)
}

func TestEnhancePreservesUnresolvedBoundaryEvidence(t *testing.T) {
	edge := &basetypes.Edge{From: "source", To: basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "external", IsResolved: false}.ToNodeID(), Kind: basetypes.EdgeCalls, Origin: basetypes.OriginASTInferred}
	result := Enhance(graphquery.QueryResult{BoundaryPaths: []graphquery.Path{{Nodes: []string{"source", edge.To}, Edges: []*basetypes.Edge{edge}}}}, "sink", querypolicy.Policy{IncludeEvidenceEdges: true})
	require.Len(t, result.PotentialPaths, 1)
	require.Len(t, result.Gaps, 1)
	require.Same(t, edge, result.Gaps[0].EvidenceEdges[0])
}
