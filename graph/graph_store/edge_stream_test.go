package graph_store

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/parser/basetypes"
)

type edgeSnapshotFixture struct {
	ContextSnapshotReader
	edges []*basetypes.Edge
	err   error
}

// AllEdgesContext provides the materialized fixture contract.
func (f edgeSnapshotFixture) AllEdgesContext(context.Context) ([]*basetypes.Edge, error) {
	return f.edges, f.err
}

type edgeStreamFixture struct{ edgeSnapshotFixture }

// StreamEdgeSnapshotContext injects late read failures after visitor calls.
func (f edgeStreamFixture) StreamEdgeSnapshotContext(_ context.Context, visit func(*basetypes.Edge) error) error {
	for _, edge := range f.edges {
		if err := visit(edge); err != nil {
			return err
		}
	}
	return f.err
}

// TestVisitAllEdgesStrict checks both storage capabilities and their error boundaries.
func TestVisitAllEdgesStrict(t *testing.T) {
	good := &basetypes.Edge{From: "a", To: "b", Kind: basetypes.EdgeCalls, Origin: basetypes.OriginASTResolved}
	wantErr := errors.New("reader or visitor failed")
	for _, streaming := range []bool{false, true} {
		t.Run(map[bool]string{false: "snapshot", true: "stream"}[streaming], func(t *testing.T) {
			reader := func(edges []*basetypes.Edge, err error) ContextSnapshotReader {
				fixture := edgeSnapshotFixture{edges: edges, err: err}
				if streaming {
					return edgeStreamFixture{fixture}
				}
				return fixture
			}
			var seen []*basetypes.Edge
			require.NoError(t, VisitAllEdgesStrict(t.Context(), reader([]*basetypes.Edge{nil, good}, nil), func(edge *basetypes.Edge) error { seen = append(seen, edge); return nil }))
			require.Equal(t, []*basetypes.Edge{nil, good}, seen)
			require.ErrorIs(t, VisitAllEdgesStrict(t.Context(), reader([]*basetypes.Edge{good}, wantErr), func(*basetypes.Edge) error { return nil }), wantErr)
			require.ErrorIs(t, VisitAllEdgesStrict(t.Context(), reader([]*basetypes.Edge{good}, nil), func(*basetypes.Edge) error { return wantErr }), wantErr)
			require.ErrorIs(t, VisitAllEdgesStrict(t.Context(), reader([]*basetypes.Edge{good, {}}, nil), func(*basetypes.Edge) error { return nil }), ErrEdgeOriginMissing)
			require.ErrorIs(t, VisitAllEdgesStrict(t.Context(), reader([]*basetypes.Edge{{}}, wantErr), func(*basetypes.Edge) error { t.Fatal("invalid edge reached visitor"); return nil }), wantErr)
			ctx, cancel := context.WithCancel(t.Context())
			require.ErrorIs(t, VisitAllEdgesStrict(ctx, reader([]*basetypes.Edge{good}, nil), func(*basetypes.Edge) error { cancel(); return nil }), context.Canceled)
			require.ErrorIs(t, VisitAllEdgesStrict(ctx, reader(nil, nil), func(*basetypes.Edge) error { t.Fatal("canceled visitor ran"); return nil }), context.Canceled)
		})
	}
	require.ErrorIs(t, VisitAllEdgesStrict(nil, nil, nil), ErrNilContext)
	require.ErrorIs(t, VisitAllEdgesStrict(t.Context(), nil, nil), ErrContextReaderUnavailable)
}
