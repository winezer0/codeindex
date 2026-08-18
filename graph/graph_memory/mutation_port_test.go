package graph_memory

import (
	"context"
	"testing"

	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

func TestMutationWriterWritesGraph(t *testing.T) {
	g := New()
	var mutations graph_store.MutationWriter = g
	ctx := context.Background()

	if err := mutations.AddBatchContext(ctx,
		[]*basetypes.Node{{ID: "caller", Name: "caller"}, {ID: "callee", Name: "callee"}},
		[]*basetypes.Edge{{From: "caller", To: "callee", Kind: basetypes.EdgeCalls}},
	); err != nil {
		t.Fatal(err)
	}

	if got := graph_testutil.Node(t, context.Background(), g, "caller"); got == nil {
		t.Fatal("mutation port did not persist caller node")
	}
	if got := graph_testutil.OutEdges(t, context.Background(), g, "caller"); len(got) != 1 || got[0].To != "callee" {
		t.Fatalf("mutation port did not persist edge: %+v", got)
	}
	removed, err := mutations.RemoveEdgeContext(ctx, "caller", "callee", basetypes.EdgeCalls)
	if err != nil || !removed {
		t.Fatal("mutation port did not remove edge")
	}
}
