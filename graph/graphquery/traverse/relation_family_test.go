package traverse

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_memory"
	querypolicy "github.com/winezer0/codeindex/graph/graphquery/policy"
	"github.com/winezer0/parser/basetypes"
)

func TestQueryFamilyFilterUsesAtomicKindsAndReportsUnknownFamily(t *testing.T) {
	graph := graph_memory.New()
	for _, id := range []string{"source", "call", "write"} {
		graph.AddNodeContext(context.Background(), &basetypes.Node{ID: id, Kind: basetypes.KindFunction, Name: id})
	}
	graph.AddEdgeContext(context.Background(), &basetypes.Edge{From: "source", To: "call", Kind: basetypes.EdgeCalls, Origin: basetypes.OriginASTResolved})
	graph.AddEdgeContext(context.Background(), &basetypes.Edge{From: "source", To: "write", Kind: basetypes.EdgeWrites, Origin: basetypes.OriginASTResolved})
	result := mustQueryContext(t, newEngine(graph), context.Background(), QueryRequest{
		Starts: []string{"source"}, Direction: querypolicy.DirectionForward,
		Policy: Policy{
			AllowedKinds:    []basetypes.EdgeKind{basetypes.EdgeCalls},
			AllowedFamilies: []basetypes.RelationFamily{basetypes.RelationAccess, basetypes.RelationFamily("typo")},
		},
	})
	require.Len(t, result.Paths, 2)
	require.Equal(t, basetypes.EdgeCalls, result.Paths[0].Edges[0].Kind)
	descriptor, ok := basetypes.DescribeRelation(result.Paths[1].Edges[0].Kind)
	require.True(t, ok)
	require.Equal(t, descriptor.Family, result.Paths[1].RelationContexts[0].Relation.Family)
	require.Equal(t, basetypes.RelationLayerFact, result.Paths[0].RelationContexts[0].Relation.Layer)
	require.Contains(t, result.Diagnostics, QueryDiagnostic{Code: DiagnosticUnknownFamily, Family: basetypes.RelationFamily("typo"), Message: `relation family "typo" is not supported`, Count: 1})
}
func TestQueryReversePreservesEdgesAndRelationContext(t *testing.T) {
	graph := graph_memory.New()
	graph.AddNodeContext(context.Background(), &basetypes.Node{ID: "source", Kind: basetypes.KindFunction, Name: "source"})
	graph.AddNodeContext(context.Background(), &basetypes.Node{ID: "sink", Kind: basetypes.KindFunction, Name: "sink"})
	edge := &basetypes.Edge{From: "source", To: "sink", Kind: basetypes.EdgeCalls, Origin: basetypes.OriginASTResolved, SourceFile: "main.go", Line: 8, Vias: []string{basetypes.ViaSQLCallsite}, Meta: map[string]any{basetypes.MetaSemanticSource: "java-lsp", basetypes.MetaResolverReason: "semantic_confirmed"}}
	graph.AddEdgeContext(context.Background(), edge)
	result := mustQueryContext(t, newEngine(graph), context.Background(), QueryRequest{
		Starts: []string{"sink"}, Direction: querypolicy.DirectionReverse,
		Policy: Policy{AllowedFamilies: []basetypes.RelationFamily{basetypes.RelationExecution}},
	})
	require.Len(t, result.Paths, 1)
	require.Equal(t, []string{"source", "sink"}, result.Paths[0].Nodes)
	require.Same(t, edge, result.Paths[0].Edges[0])
	require.Equal(t, "main.go", result.Paths[0].RelationContexts[0].SourceFile)
	require.Equal(t, 8, result.Paths[0].RelationContexts[0].Line)
	require.Equal(t, []string{basetypes.ViaSQLCallsite}, result.Paths[0].RelationContexts[0].Vias)
	require.Equal(t, "java-lsp", result.Paths[0].RelationContexts[0].SemanticSource)
	require.Equal(t, "semantic_confirmed", result.Paths[0].RelationContexts[0].ResolverReason)
	require.Equal(t, basetypes.RelationLayerFact, result.Paths[0].RelationContexts[0].Relation.Layer)
}
func TestTopPathsKeepsDifferentAtomicEdgeSequences(t *testing.T) {
	graph := graph_memory.New()
	for _, id := range []string{"source", "middle", "sink"} {
		graph.AddNodeContext(context.Background(), &basetypes.Node{ID: id, Kind: basetypes.KindFunction, Name: id})
	}
	for _, kind := range []basetypes.EdgeKind{basetypes.EdgeCalls, basetypes.EdgeWrites} {
		graph.AddEdgeContext(context.Background(), &basetypes.Edge{From: "source", To: "middle", Kind: kind, Origin: basetypes.OriginASTResolved})
	}
	graph.AddEdgeContext(context.Background(), &basetypes.Edge{From: "middle", To: "sink", Kind: basetypes.EdgeCalls, Origin: basetypes.OriginASTResolved})
	result := mustQueryContext(t, newEngine(graph), context.Background(), QueryRequest{
		Starts: []string{"source"}, Targets: []string{"sink"}, Direction: querypolicy.DirectionBidirectional,
		Policy: Policy{Budget: Budget{MaxPaths: 10}, AllowedFamilies: []basetypes.RelationFamily{basetypes.RelationExecution, basetypes.RelationAccess},
			ReturnMode: querypolicy.ReturnTopPaths,
		},
	})
	require.Len(t, result.Paths, 2)
	first, err := pathKey(result.Paths[0])
	require.NoError(t, err)
	second, err := pathKey(result.Paths[1])
	require.NoError(t, err)
	require.NotEqual(t, first, second)
}
