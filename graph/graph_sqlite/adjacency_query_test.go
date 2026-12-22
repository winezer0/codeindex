package graph_sqlite

import (
	"context"
	"fmt"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// TestAdjacencyQueryPreservesFullRowsAndExactKinds checks direction, repeated IDs and ownership.
func TestAdjacencyQueryPreservesFullRowsAndExactKinds(t *testing.T) {
	db, err := Open(":memory:")
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, db.Close()) })
	require.NoError(t, db.AddBatchContext(t.Context(), []*basetypes.Node{{ID: "a"}, {ID: "b"}}, []*basetypes.Edge{
		{From: "a", To: "b", Kind: basetypes.EdgeCalls, SourceFile: "sample.go", Line: 7, SourceCol: 3, Origin: basetypes.OriginASTResolved, ArgCount: basetypes.ArityPtr(basetypes.ExactArity(1)), Meta: map[string]any{"nested": map[string]any{"proof": "original"}, basetypes.MetaCandidateEvidence: []basetypes.CandidateEvidence{{CandidateID: "b", Supports: []basetypes.CandidateSupport{{MatchType: basetypes.CandidateMatchMethodNameArity, Reason: "preserved"}}}}}},
		{From: "a", To: "b", Kind: basetypes.EdgeValueFlow, Origin: basetypes.OriginASTResolved},
	}))
	all, err := db.GetOutEdgesByNodeIDsContext(t.Context(), []string{"a", "missing"})
	require.NoError(t, err)
	for _, incoming := range []bool{false, true} {
		id := "a"
		if incoming {
			id = "b"
		}
		rows, err := db.QueryAdjacencyContext(t.Context(), graph_store.AdjacencyQuery{NodeIDs: []string{id, id, "missing"}, Kinds: []basetypes.EdgeKind{basetypes.EdgeCalls}, Incoming: incoming})
		require.NoError(t, err)
		var want []*basetypes.Edge
		for _, edge := range all["a"] {
			if edge.Kind == basetypes.EdgeCalls {
				want = append(want, edge)
			}
		}
		require.Equal(t, map[string][]*basetypes.Edge{id: want, "missing": nil}, rows)
		rows[id][0].Meta["nested"].(map[string]any)["proof"] = "changed"
		rows[id][0].Meta[basetypes.MetaCandidateEvidence].([]basetypes.CandidateEvidence)[0].Supports[0].Reason = "changed"
	}
	after, err := db.GetOutEdgesByNodeIDsContext(t.Context(), []string{"a", "missing"})
	require.NoError(t, err)
	require.Equal(t, all, after)
	empty, err := db.QueryAdjacencyContext(t.Context(), graph_store.AdjacencyQuery{NodeIDs: []string{"a"}, Kinds: []basetypes.EdgeKind{"CALLS"}})
	require.NoError(t, err)
	require.Equal(t, map[string][]*basetypes.Edge{"a": nil}, empty)
}

// TestAdjacencyQueryProcessesEveryChunk preserves endpoints after SQL parameter batching.
func TestAdjacencyQueryProcessesEveryChunk(t *testing.T) {
	db, err := Open(":memory:")
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, db.Close()) })
	ids := make([]string, lookupChunkSize+1)
	nodes := make([]*basetypes.Node, len(ids))
	for i := range ids {
		ids[i] = fmt.Sprintf("endpoint-%d", i)
		nodes[i] = &basetypes.Node{ID: ids[i]}
	}
	last := ids[len(ids)-1]
	require.NoError(t, db.AddBatchContext(t.Context(), nodes, []*basetypes.Edge{{From: last, To: ids[0], Kind: basetypes.EdgeCalls, Origin: basetypes.OriginASTResolved}}))
	rows, err := db.QueryAdjacencyContext(t.Context(), graph_store.AdjacencyQuery{NodeIDs: ids, Kinds: []basetypes.EdgeKind{basetypes.EdgeCalls}})
	require.NoError(t, err)
	want := make(map[string][]*basetypes.Edge, len(ids))
	for _, id := range ids {
		want[id] = nil
	}
	want[last] = []*basetypes.Edge{{From: last, To: ids[0], Kind: basetypes.EdgeCalls, Origin: basetypes.OriginASTResolved}}
	require.Equal(t, want, rows)
}

// TestAdjacencyQueryErrorsAndLeaseLifetime keeps selected decode errors and transaction ownership visible.
func TestAdjacencyQueryErrorsAndLeaseLifetime(t *testing.T) {
	db, err := Open(":memory:")
	require.NoError(t, err)
	require.NoError(t, db.AddBatchContext(t.Context(), []*basetypes.Node{{ID: "a"}, {ID: "b"}}, []*basetypes.Edge{{From: "a", To: "b", Kind: basetypes.EdgeCalls, Origin: basetypes.OriginASTResolved}}))
	query := graph_store.AdjacencyQuery{NodeIDs: []string{"a"}, Kinds: []basetypes.EdgeKind{basetypes.EdgeCalls}}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	_, err = db.QueryAdjacencyContext(ctx, query)
	require.ErrorIs(t, err, context.Canceled)
	_, err = db.QueryAdjacencyContext(nil, query)
	require.Error(t, err)
	rows, err := db.QueryAdjacencyContext(t.Context(), graph_store.AdjacencyQuery{})
	require.NoError(t, err)
	require.Nil(t, rows)
	var expired graph_store.ContextAdjacencyQueryReader
	require.NoError(t, db.WithContextReadSession(t.Context(), func(reader graph_store.ContextReader) error {
		expired = reader.(graph_store.ContextAdjacencyQueryReader)
		got, err := expired.QueryAdjacencyContext(t.Context(), query)
		require.NoError(t, err)
		require.Equal(t, map[string][]*basetypes.Edge{"a": {{From: "a", To: "b", Kind: basetypes.EdgeCalls, Origin: basetypes.OriginASTResolved}}}, got)
		return nil
	}))
	_, err = expired.QueryAdjacencyContext(t.Context(), query)
	require.Error(t, err)
	_, err = db.db.ExecContext(t.Context(), `UPDATE edges SET meta='{"candidate_count":"invalid"}'`)
	require.NoError(t, err)
	_, err = db.QueryAdjacencyContext(t.Context(), query)
	require.Error(t, err)
	require.NoError(t, db.Close())
	_, err = db.QueryAdjacencyContext(t.Context(), query)
	require.Error(t, err)
}
