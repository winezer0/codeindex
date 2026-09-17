package traverse

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graphquery"
	querypolicy "github.com/winezer0/codeindex/graph/graphquery/policy"
	"github.com/winezer0/parser/basetypes"
)

func TestQueryRejectsEmptyRelationFamilyWithoutBroadening(t *testing.T) {
	graph := graph_memory.New()
	graph.AddEdgeContext(context.Background(), &basetypes.Edge{From: "source", To: "sink", Kind: basetypes.EdgeCalls})
	result := mustQueryContext(t, newEngine(graph), context.Background(), QueryRequest{
		Starts: []string{"source"}, Direction: querypolicy.DirectionForward,
		Policy: Policy{AllowedFamilies: []basetypes.RelationFamily{basetypes.RelationFamily("unknown")}},
	})
	require.Empty(t, result.Paths)
	require.Contains(t, result.Diagnostics, QueryDiagnostic{
		Code: DiagnosticUnknownFamily, Family: basetypes.RelationFamily("unknown"),
		Message: `relation family "unknown" is not supported`, Count: 1,
	})
	require.Contains(t, result.Diagnostics, QueryDiagnostic{
		Code: DiagnosticEmptyFamily, Message: "relation family selection expanded to no edge kinds", Count: 1,
	})
}
func TestQueryPreservesUnresolvedEdgeAndReportsIt(t *testing.T) {
	graph := graph_memory.New()
	edge := &basetypes.Edge{
		From: "source", To: basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "external", IsResolved: false}.ToNodeID(), Kind: basetypes.EdgeCalls,
		Origin: basetypes.OriginASTInferred, SourceFile: "main.go", Line: 12,
	}
	graph.AddEdgeContext(context.Background(), edge)
	result := mustQueryContext(t, newEngine(graph), context.Background(), QueryRequest{
		Starts: []string{"source"}, Direction: querypolicy.DirectionForward,
		Policy: Policy{Budget: Budget{MaxDepth: 2}, AllowedKinds: []basetypes.EdgeKind{basetypes.EdgeCalls}},
	})
	require.Len(t, result.Paths, 1)
	require.Same(t, edge, result.Paths[0].Edges[0])
	require.True(t, result.Paths[0].RelationContexts[0].IsUnresolved)
	require.Equal(t, 1, result.Stats.UnresolvedEdges)
}
func TestQueryReportsStateBudgetTruncation(t *testing.T) {
	graph := graph_memory.New()
	for _, id := range []string{"source", "middle", "sink"} {
		graph.AddNodeContext(context.Background(), &basetypes.Node{ID: id, Kind: basetypes.KindFunction, Name: id})
	}
	graph.AddEdgeContext(context.Background(), &basetypes.Edge{From: "source", To: "middle", Kind: basetypes.EdgeCalls})
	graph.AddEdgeContext(context.Background(), &basetypes.Edge{From: "middle", To: "sink", Kind: basetypes.EdgeCalls})
	result := mustQueryContext(t, newEngine(graph), context.Background(), QueryRequest{
		Starts: []string{"source"}, Direction: querypolicy.DirectionForward,
		Policy: Policy{AllowedKinds: []basetypes.EdgeKind{basetypes.EdgeCalls}, Budget: Budget{MaxStates: 1}},
	})
	require.True(t, result.Truncated)
	require.Contains(t, result.Diagnostics, QueryDiagnostic{Code: graphquery.TruncationStateBudget, Message: "query state budget was exhausted", Count: 1})
	require.Contains(t, result.Stats.TruncationReasons, graphquery.TruncationStateBudget)
	require.True(t, result.Truncation.Truncated)
	require.Contains(t, result.Truncation.Reasons, graphquery.TruncationStateBudget)
}
