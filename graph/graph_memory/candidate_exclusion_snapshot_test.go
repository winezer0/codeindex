package graph_memory

import (
	"fmt"
	"runtime"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

func TestCandidateExclusionFactSnapshotIsolation(t *testing.T) {
	ctx := t.Context()
	original := []basetypes.CandidateExclusion{{CandidateID: "old", Reason: "conflict"}}
	frozen, err := basetypes.FreezeCandidateExclusions(original)
	require.NoError(t, err)
	source := &basetypes.Node{ID: "caller", Kind: basetypes.KindFunction}
	target := &basetypes.Node{ID: "target", Kind: basetypes.KindFunction}
	edge := &basetypes.Edge{From: source.ID, To: target.ID, Kind: basetypes.EdgeCalls,
		Meta: map[string]any{basetypes.MetaCandidateExclusions: frozen, "mutable": []string{"old"}}}
	g := New()
	require.NoError(t, g.AddBatchContext(ctx, []*basetypes.Node{source, target}, []*basetypes.Edge{edge}))
	require.NoError(t, g.WithContextFactSession(ctx, func(reader graph_store.ContextFactReader) error {
		edges, err := reader.AllEdgesContext(ctx)
		require.NoError(t, err)
		require.Len(t, edges, 1)
		require.Same(t, frozen, edges[0].Meta[basetypes.MetaCandidateExclusions])
		detached, err := basetypes.DecodeCandidateExclusions(edges[0].Meta[basetypes.MetaCandidateExclusions])
		require.NoError(t, err)
		detached[0].CandidateID = "caller edit"
		edges[0].Meta["mutable"].([]string)[0] = "snapshot edit"

		replacement, err := basetypes.FreezeCandidateExclusions([]basetypes.CandidateExclusion{{CandidateID: "new", Reason: "conflict"}})
		require.NoError(t, err)
		live, err := g.GetOutEdgesContext(ctx, source.ID)
		require.NoError(t, err)
		require.Equal(t, []string{"old"}, live[0].Meta["mutable"])
		updated := graph_store.CloneEdge(live[0])
		updated.Meta[basetypes.MetaCandidateExclusions] = replacement
		require.NoError(t, g.PersistEdgeAttributesContext(ctx, updated))
		after, err := g.GetOutEdgesContext(ctx, source.ID)
		require.NoError(t, err)
		require.Same(t, replacement, after[0].Meta[basetypes.MetaCandidateExclusions])
		values, err := basetypes.DecodeCandidateExclusions(edges[0].Meta[basetypes.MetaCandidateExclusions])
		require.NoError(t, err)
		require.Equal(t, original, values)
		return nil
	}))
}

func BenchmarkCandidateExclusionFactSnapshot(b *testing.B) {
	for _, mode := range []string{"typed", "frozen"} {
		b.Run(mode, func(b *testing.B) {
			ctx := b.Context()
			g := New()
			source := &basetypes.Node{ID: "caller", Kind: basetypes.KindFunction}
			target := &basetypes.Node{ID: "target", Kind: basetypes.KindFunction}
			edges := make([]*basetypes.Edge, 4096)
			for i := range edges {
				values := make([]basetypes.CandidateExclusion, 16)
				for j := range values {
					values[j] = basetypes.CandidateExclusion{CandidateID: fmt.Sprintf("candidate-%06d-%02d", i, j), Reason: "conflict"}
				}
				var payload any = values
				if mode == "frozen" {
					var err error
					payload, err = basetypes.FreezeCandidateExclusions(values)
					require.NoError(b, err)
				}
				edges[i] = &basetypes.Edge{From: source.ID, To: target.ID, Kind: basetypes.EdgeCalls, Line: i + 1,
					Meta: map[string]any{basetypes.MetaCandidateExclusions: payload, "mutable": []string{"marker"}}}
			}
			require.NoError(b, g.AddBatchContext(ctx, []*basetypes.Node{source, target}, edges))
			b.ReportAllocs()
			b.ResetTimer()
			for range b.N {
				if err := g.WithContextFactSession(ctx, func(reader graph_store.ContextFactReader) error {
					runtime.KeepAlive(reader)
					return nil
				}); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
