package zeroedge

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// buildClassifyGraph wires three functions in one file, each with a
// distinct edge profile, so ClassifyZeroEdge can be exercised against
// every classification:
//
//   - Used      — the file defines it AND a caller calls it.
//   - Unused    — the file defines it, it makes an outgoing call, but
//     nothing calls it back. Indexed, dead.
//   - Orphaned  — added with no edges at all, mimicking a symbol the
//     extractor never processed.
func buildClassifyGraph() *graph_memory.Graph {
	g := graph_memory.New()
	g.AddNodeContext(context.Background(), &basetypes.Node{ID: "svc.go", Kind: basetypes.KindFile, Name: "svc.go", FilePath: "svc.go"})
	g.AddNodeContext(context.Background(), &basetypes.Node{ID: "svc.go::Caller", Kind: basetypes.KindFunction, Name: "Caller", FilePath: "svc.go"})
	g.AddNodeContext(context.Background(), &basetypes.Node{ID: "svc.go::Used", Kind: basetypes.KindFunction, Name: "Used", FilePath: "svc.go"})
	g.AddNodeContext(context.Background(), &basetypes.Node{ID: "svc.go::Unused", Kind: basetypes.KindFunction, Name: "Unused", FilePath: "svc.go"})
	g.AddNodeContext(context.Background(), &basetypes.Node{ID: "svc.go::Helper", Kind: basetypes.KindFunction, Name: "Helper", FilePath: "svc.go"})

	// The file defines every function except the orphan.
	g.AddEdgeContext(context.Background(), &basetypes.Edge{From: "svc.go", To: "svc.go::Caller", Kind: basetypes.EdgeDefines})
	g.AddEdgeContext(context.Background(), &basetypes.Edge{From: "svc.go", To: "svc.go::Used", Kind: basetypes.EdgeDefines})
	g.AddEdgeContext(context.Background(), &basetypes.Edge{From: "svc.go", To: "svc.go::Unused", Kind: basetypes.EdgeDefines})
	g.AddEdgeContext(context.Background(), &basetypes.Edge{From: "svc.go", To: "svc.go::Helper", Kind: basetypes.EdgeDefines})

	// Used has an incoming call edge.
	g.AddEdgeContext(context.Background(), &basetypes.Edge{From: "svc.go::Caller", To: "svc.go::Used", Kind: basetypes.EdgeCalls})
	// Unused has only an outgoing call — no incoming usage edge.
	g.AddEdgeContext(context.Background(), &basetypes.Edge{From: "svc.go::Unused", To: "svc.go::Helper", Kind: basetypes.EdgeCalls})
	return g
}

func mustClassifyZeroEdge(t *testing.T, g graph_store.Store, symbolID string) ZeroEdgeClass {
	t.Helper()
	got, err := ClassifyZeroEdge(context.Background(), g, symbolID)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func mustCaveatForZeroEdge(t *testing.T, g graph_store.Store, symbolID string) *ZeroEdgeCaveat {
	t.Helper()
	got, err := CaveatForZeroEdge(context.Background(), g, symbolID)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func TestClassifyZeroEdge(t *testing.T) {
	g := buildClassifyGraph()
	// A method node with only its member_of structural edge — indexed,
	// but nothing references it.
	g.AddNodeContext(context.Background(), &basetypes.Node{ID: "svc.go::T", Kind: basetypes.KindType, Name: "T", FilePath: "svc.go"})
	g.AddNodeContext(context.Background(), &basetypes.Node{ID: "svc.go::T.Method", Kind: basetypes.KindMethod, Name: "Method", FilePath: "svc.go"})
	g.AddEdgeContext(context.Background(), &basetypes.Edge{From: "svc.go::T.Method", To: "svc.go::T", Kind: basetypes.EdgeMemberOf})
	// An orphan: in the graph, but carrying no edges of any kind.
	g.AddNodeContext(context.Background(), &basetypes.Node{ID: "svc.go::Orphan", Kind: basetypes.KindFunction, Name: "Orphan", FilePath: "svc.go"})

	tests := []struct {
		name     string
		symbolID string
		want     ZeroEdgeClass
	}{
		{
			name:     "incoming call edge yields none",
			symbolID: "svc.go::Used",
			want:     ZeroEdgeNone,
		},
		{
			name:     "only structural defines plus outgoing call yields likely_unused",
			symbolID: "svc.go::Unused",
			want:     ZeroEdgeLikelyUnused,
		},
		{
			name:     "method with only member_of yields likely_unused",
			symbolID: "svc.go::T.Method",
			want:     ZeroEdgeLikelyUnused,
		},
		{
			name:     "zero edges of any kind yields possible_extraction_gap",
			symbolID: "svc.go::Orphan",
			want:     ZeroEdgePossibleExtractionGap,
		},
		{
			name:     "unknown symbol id yields possible_extraction_gap",
			symbolID: "svc.go::DoesNotExist",
			want:     ZeroEdgePossibleExtractionGap,
		},
		{
			name:     "empty symbol id yields possible_extraction_gap",
			symbolID: "",
			want:     ZeroEdgePossibleExtractionGap,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := mustClassifyZeroEdge(t, g, tt.symbolID)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestClassifyZeroEdge_NilGraph(t *testing.T) {
	assert.Equal(t, ZeroEdgePossibleExtractionGap, mustClassifyZeroEdge(t, graph_store.Store(nil), "svc.go::Used"))
}

func TestZeroEdgeQueriesRejectNilContext(t *testing.T) {
	g := buildClassifyGraph()
	_, err := ClassifyZeroEdge(nil, g, "svc.go::Used")
	require.ErrorIs(t, err, graph_store.ErrNilContext)
	_, err = CaveatForZeroEdge(nil, g, "svc.go::Used")
	require.ErrorIs(t, err, graph_store.ErrNilContext)
}

func TestCaveatForZeroEdge(t *testing.T) {
	g := buildClassifyGraph()
	g.AddNodeContext(context.Background(), &basetypes.Node{ID: "svc.go::Orphan", Kind: basetypes.KindFunction, Name: "Orphan", FilePath: "svc.go"})

	// A used symbol carries no caveat — nil is returned so callers can
	// attach it unconditionally.
	assert.Nil(t, mustCaveatForZeroEdge(t, g, "svc.go::Used"))

	// Likely-unused: classification plus a non-empty message.
	unused := mustCaveatForZeroEdge(t, g, "svc.go::Unused")
	require.NotNil(t, unused)
	assert.Equal(t, ZeroEdgeLikelyUnused, unused.Class)
	assert.NotEmpty(t, unused.Message)

	// Extraction gap: classification plus a non-empty message.
	gap := mustCaveatForZeroEdge(t, g, "svc.go::Orphan")
	require.NotNil(t, gap)
	assert.Equal(t, ZeroEdgePossibleExtractionGap, gap.Class)
	assert.NotEmpty(t, gap.Message)

	// The two caveat messages must differ — they describe opposite
	// situations and an agent has to be able to tell them apart.
	assert.NotEqual(t, unused.Message, gap.Message)
}
