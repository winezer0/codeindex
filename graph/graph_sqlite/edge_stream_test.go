package graph_sqlite

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/resolver/quality"
	"github.com/winezer0/parser/basetypes"
)

type materializedReportReader struct{ graph_store.ContextReader }

// TestEdgeStreamReportParity preserves complete decoding even for fields unused by aggregation.
func TestEdgeStreamReportParity(t *testing.T) {
	for _, mutation := range []string{"", "UPDATE edges SET meta='[]'", "UPDATE edges SET vias='{'", "UPDATE edges SET arg_count='invalid'", "UPDATE edges SET origin=''", "UPDATE edges SET origin='', meta='[]'"} {
		t.Run(mutation, func(t *testing.T) {
			store, err := Open(":memory:")
			require.NoError(t, err)
			t.Cleanup(func() { require.NoError(t, store.Close()) })
			nodes := []*basetypes.Node{{ID: "a", Kind: basetypes.KindFunction}, {ID: "b", Kind: basetypes.KindFunction}}
			edges := []*basetypes.Edge{{From: "a", To: "b", Kind: basetypes.EdgeCalls, Origin: basetypes.OriginASTResolved}, {From: "b", To: "a", Kind: basetypes.EdgeCalls, Origin: basetypes.OriginSpeculative, Meta: map[string]any{basetypes.MetaResolverReason: "candidate"}}}
			require.NoError(t, store.AddBatchContext(t.Context(), nodes, edges))
			memory := graph_memory.New()
			require.NoError(t, memory.AddBatchContext(t.Context(), nodes, edges))
			if mutation != "" {
				_, err = store.db.Exec(mutation)
				require.NoError(t, err)
			}
			want, wantErr := quality.BuildResolutionReport(t.Context(), materializedReportReader{store})
			got, gotErr := quality.BuildResolutionReport(t.Context(), store)
			require.Equal(t, want, got)
			if mutation == "" {
				require.NoError(t, wantErr)
				require.NoError(t, gotErr)
				memoryReport, err := quality.BuildResolutionReport(t.Context(), memory)
				require.NoError(t, err)
				require.Equal(t, memoryReport, got)
			} else {
				require.Error(t, wantErr)
				require.Error(t, gotErr)
				require.Equal(t, errors.Is(wantErr, graph_store.ErrBackendUnavailable), errors.Is(gotErr, graph_store.ErrBackendUnavailable))
			}
		})
	}
}

// TestEdgeStreamSnapshotLifetime checks pinned reads, cancellation and callback failure.
func TestEdgeStreamSnapshotLifetime(t *testing.T) {
	store, err := Open(filepath.Join(t.TempDir(), "edges.sqlite"))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, store.Close()) })
	require.NoError(t, store.AddBatchContext(t.Context(), []*basetypes.Node{{ID: "a", Kind: basetypes.KindFunction}}, []*basetypes.Edge{{From: "a", To: "a", Kind: basetypes.EdgeCalls, Line: 1}}))
	var retained graph_store.ContextEdgeSnapshotStreamer
	var seen []int
	require.NoError(t, store.WithContextReadSession(t.Context(), func(reader graph_store.ContextReader) error {
		retained = reader.(graph_store.ContextEdgeSnapshotStreamer)
		return retained.StreamEdgeSnapshotContext(t.Context(), func(edge *basetypes.Edge) error {
			seen = append(seen, edge.Line)
			return store.AddEdgeContext(t.Context(), &basetypes.Edge{From: "a", To: "a", Kind: basetypes.EdgeCalls, Line: 2})
		})
	}))
	require.Equal(t, []int{1}, seen)
	require.ErrorIs(t, retained.StreamEdgeSnapshotContext(t.Context(), func(*basetypes.Edge) error { return nil }), graph_store.ErrContextReadSessionClosed)
	want := errors.New("visitor failed")
	require.ErrorIs(t, store.StreamEdgeSnapshotContext(t.Context(), func(*basetypes.Edge) error { return want }), want)
	require.ErrorIs(t, store.StreamEdgeSnapshotContext(t.Context(), nil), graph_store.ErrContextReaderUnavailable)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	require.ErrorIs(t, store.StreamEdgeSnapshotContext(ctx, func(*basetypes.Edge) error { return nil }), context.Canceled)
}
