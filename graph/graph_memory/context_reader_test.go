package graph_memory

import (
	"context"
	"errors"
	"testing"

	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/parser/basetypes"
)

func TestContextReaderReadsNodesAndEdges(t *testing.T) {
	g := New()
	from := &basetypes.Node{ID: "from", Kind: basetypes.KindFunction, Name: "From", FilePath: "a.go"}
	to := &basetypes.Node{ID: "to", Kind: basetypes.KindFunction, Name: "To", FilePath: "b.go"}
	g.AddBatchContext(context.Background(), []*basetypes.Node{from, to}, []*basetypes.Edge{{From: "from", To: "to", Kind: basetypes.EdgeCalls, SourceFile: "a.go", Line: 7}})

	ctx := context.Background()
	node, err := g.GetNodeContext(ctx, "from")
	require.NoError(t, err)
	require.Equal(t, from, node)
	nodes, err := g.GetNodesByIDsContext(ctx, []string{"from", "from", "missing"})
	require.NoError(t, err)
	require.Equal(t, map[string]*basetypes.Node{"from": from}, nodes)
	out, err := g.GetOutEdgesContext(ctx, "from")
	require.NoError(t, err)
	require.Equal(t, []*basetypes.Edge{{From: "from", To: "to", Kind: basetypes.EdgeCalls, SourceFile: "a.go", Line: 7, Origin: "text_matched"}}, out)
	in, err := g.GetInEdgesContext(ctx, "to")
	require.NoError(t, err)
	require.Equal(t, out, in)
}

func TestContextReaderRejectsCancellation(t *testing.T) {
	g := New()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	want := context.Canceled

	_, err := g.GetNodeContext(ctx, "missing")
	require.True(t, errors.Is(err, want))
	_, err = g.GetNodesByIDsContext(ctx, []string{"missing"})
	require.True(t, errors.Is(err, want))
	_, err = g.GetOutEdgesContext(ctx, "missing")
	require.True(t, errors.Is(err, want))
	_, err = g.GetInEdgesContext(ctx, "missing")
	require.True(t, errors.Is(err, want))
}

func TestContextReaderEmptyBatchMatchesLegacyReader(t *testing.T) {
	g := New()
	got, err := g.GetNodesByIDsContext(context.Background(), nil)
	require.NoError(t, err)
	require.Nil(t, got)
	require.Equal(t, graph_testutil.NodesByIDs(t, context.Background(), g, nil), got)
}
