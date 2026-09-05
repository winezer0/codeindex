package seed

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/parser/basetypes"
)

func TestSeedRelationMatchingSupportsExplicitNonCallRelation(t *testing.T) {
	graph := graph_memory.New()
	graph.AddNodeContext(context.Background(), &basetypes.Node{ID: "context", Kind: basetypes.KindFunction, Name: "context"})
	graph.AddNodeContext(context.Background(), &basetypes.Node{ID: "target", Kind: basetypes.KindType, Name: "target", FilePath: "main.go", StartLine: 10})
	graph.AddEdgeContext(context.Background(), &basetypes.Edge{From: "context", To: "target", Kind: basetypes.EdgeProvides, SourceFile: "main.go", Line: 10})
	result, err := newSeedService(t, graph).QueryForward(context.Background(), []SeedQuery{{
		NodeID: "target", ContextNodeID: "context", ExactFilePath: "main.go", ExactLine: 10,
	}}, Policy{SeedRelations: []basetypes.EdgeKind{basetypes.EdgeProvides}})
	require.NoError(t, err)
	require.Len(t, result.Sources, 1)
}
