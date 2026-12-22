package graph_store

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/parser/basetypes"
)

type selectedAdjacencyReader struct {
	strictEdgeReader
	query AdjacencyQuery
	err   error
}

// QueryAdjacencyContext records exact selector forwarding and exposes backend failures.
func (r *selectedAdjacencyReader) QueryAdjacencyContext(_ context.Context, query AdjacencyQuery) (map[string][]*basetypes.Edge, error) {
	r.query = query
	return r.edgeMap, r.err
}

// TestReadAdjacencyStrictPreservesFallbackAndValidation checks optional capabilities without weakening errors.
func TestReadAdjacencyStrictPreservesFallbackAndValidation(t *testing.T) {
	edge := &basetypes.Edge{From: "a", To: "b", Kind: basetypes.EdgeCalls, Origin: basetypes.OriginASTResolved}
	rows := map[string][]*basetypes.Edge{"a": {edge}}
	reader := &selectedAdjacencyReader{strictEdgeReader: strictEdgeReader{edgeMap: rows}}
	for _, incoming := range []bool{false, true} {
		query := AdjacencyQuery{NodeIDs: []string{"a"}, Kinds: []basetypes.EdgeKind{basetypes.EdgeCalls}, Incoming: incoming}
		got, err := ReadAdjacencyStrict(t.Context(), reader, query)
		require.NoError(t, err)
		require.Equal(t, rows, got)
		require.Equal(t, query, reader.query)
		got, err = ReadAdjacencyStrict(t.Context(), reader.strictEdgeReader, query)
		require.NoError(t, err)
		require.Equal(t, rows, got)
	}
	reader.err = errors.New("selected adjacency failed")
	_, err := ReadAdjacencyStrict(t.Context(), reader, reader.query)
	require.ErrorIs(t, err, reader.err)
	// Empty kinds use ordinary batches even if optional filtering is unavailable.
	got, err := ReadAdjacencyStrict(t.Context(), reader, AdjacencyQuery{NodeIDs: []string{"a"}})
	require.NoError(t, err)
	require.Equal(t, rows, got)
	reader.err = nil
	edge.Origin = ""
	_, err = ReadAdjacencyStrict(t.Context(), reader, reader.query)
	require.ErrorIs(t, err, ErrEdgeOriginMissing)
}
