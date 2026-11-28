package graph_sqlite

import (
	"context"
	"fmt"
	"slices"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// TestShadowEdgeOrderPreservesMerge verifies full facts, stable duplicates and input ownership.
func TestShadowEdgeOrderPreservesMerge(t *testing.T) {
	var facts [][]*basetypes.Edge
	for _, shadow := range []bool{false, true} {
		s, err := Open(":memory:")
		require.NoError(t, err)
		t.Cleanup(func() { require.NoError(t, s.Close()) })
		nodes := []*basetypes.Node{{ID: "a", Kind: basetypes.KindFunction}, {ID: "b", Kind: basetypes.KindFunction}, {ID: "c", Kind: basetypes.KindFunction}}
		if shadow {
			require.NoError(t, s.BeginShadowLoadContext(t.Context()))
		}
		for batch := range 2 {
			edges := []*basetypes.Edge{
				{From: "c", To: "b", Kind: basetypes.EdgeCalls, Line: 1, Vias: []string{basetypes.ViaContracts}, Meta: map[string]any{"detail": fmt.Sprint(batch)}},
				nil, {From: "a", To: "b", Kind: basetypes.EdgeCalls, Line: 2},
				{From: "c", To: "b", Kind: basetypes.EdgeCalls, Line: 1, Vias: []string{basetypes.ViaFrameworkEntry}, Meta: map[string]any{"detail": fmt.Sprint(batch)}},
			}
			before := slices.Clone(edges)
			if shadow {
				require.NoError(t, s.AddShadowBatchContext(t.Context(), nodes, edges))
			} else {
				require.NoError(t, s.AddBatchContext(t.Context(), nodes, edges))
			}
			require.True(t, slices.Equal(before, edges), "caller edge slice was reordered")
		}
		if shadow {
			require.NoError(t, s.FinishShadowLoadContext(t.Context()))
		}
		edges, err := graph_store.ReadAllEdgesStrict(t.Context(), s)
		require.NoError(t, err)
		facts = append(facts, edges)
	}
	require.ElementsMatch(t, facts[0], facts[1])
}

// TestShadowNodeOrderPreservesReplacement checks write order and caller ownership.
func TestShadowNodeOrderPreservesReplacement(t *testing.T) {
	s, err := Open(":memory:")
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, s.Close()) })
	// Replacements use UPDATE so diagnostic-set cleanup stays atomic with the new reference.
	// Observe both write events to retain the original replacement-order assertion.
	_, err = s.db.Exec(`CREATE TABLE insert_order (name TEXT);
		CREATE TRIGGER record_insert AFTER INSERT ON nodes BEGIN
		INSERT INTO insert_order VALUES (new.name); END;
		CREATE TRIGGER record_update AFTER UPDATE ON nodes BEGIN
		INSERT INTO insert_order VALUES (new.name); END;`)
	require.NoError(t, err)
	bFirst := &basetypes.Node{ID: "b", Kind: basetypes.KindFunction, Name: "b-first"}
	a := &basetypes.Node{ID: "a", Kind: basetypes.KindFunction, Name: "a"}
	bLast := &basetypes.Node{ID: "b", Kind: basetypes.KindFunction, Name: "b-last"}
	nodes := []*basetypes.Node{bFirst, nil, a, bLast, nil}
	require.NoError(t, s.BeginShadowLoadContext(context.Background()))
	require.NoError(t, s.AddShadowBatchContext(context.Background(), nodes, nil))
	require.NoError(t, s.FinishShadowLoadContext(context.Background()))
	require.Equal(t, []*basetypes.Node{bFirst, nil, a, bLast, nil}, nodes)
	rows, err := s.db.Query(`SELECT name FROM insert_order ORDER BY rowid`)
	require.NoError(t, err)
	defer rows.Close()
	var names []string
	for rows.Next() {
		var name string
		require.NoError(t, rows.Scan(&name))
		names = append(names, name)
	}
	require.NoError(t, rows.Err())
	require.Equal(t, []string{"a", "b-first", "b-last"}, names)
	var stored string
	require.NoError(t, s.db.QueryRow(`SELECT name FROM nodes WHERE id = 'b'`).Scan(&stored))
	require.Equal(t, "b-last", stored)
}

// TestOrderedShadowMatchesDirectBatch compares logical facts against the existing unsorted writer.
func TestOrderedShadowMatchesDirectBatch(t *testing.T) {
	ctx := context.Background()
	var stores []*Store
	for _, shadow := range []bool{false, true} {
		s, err := Open(":memory:")
		require.NoError(t, err)
		t.Cleanup(func() { require.NoError(t, s.Close()) })
		nodes := []*basetypes.Node{
			{ID: "b", Kind: basetypes.KindFunction, Name: "before", Meta: map[string]any{"detail": "old"}},
			{ID: "a", Kind: basetypes.KindFunction, Name: "source", FilePath: "main.go", StartLine: 1},
			{ID: "b", Kind: basetypes.KindFunction, Name: "target", FilePath: "main.go", StartLine: 2, Meta: map[string]any{"detail": "new"}},
		}
		edges := []*basetypes.Edge{{From: "a", To: "b", Kind: basetypes.EdgeCalls, SourceFile: "main.go", Line: 1}}
		if shadow {
			require.NoError(t, s.BeginShadowLoadContext(ctx))
			require.NoError(t, s.AddShadowBatchContext(ctx, nodes, edges))
			require.NoError(t, s.FinishShadowLoadContext(ctx))
		} else {
			require.NoError(t, s.AddBatchContext(ctx, nodes, edges))
		}
		stores = append(stores, s)
	}
	beforeNodes, err := graph_store.ReadAllNodesStrict(ctx, stores[0])
	require.NoError(t, err)
	afterNodes, err := graph_store.ReadAllNodesStrict(ctx, stores[1])
	require.NoError(t, err)
	require.ElementsMatch(t, beforeNodes, afterNodes)
	beforeEdges, err := graph_store.ReadAllEdgesStrict(ctx, stores[0])
	require.NoError(t, err)
	afterEdges, err := graph_store.ReadAllEdgesStrict(ctx, stores[1])
	require.NoError(t, err)
	require.ElementsMatch(t, beforeEdges, afterEdges)
}

// TestOrderedShadowFailureRollsBack keeps the original graph and search projection atomic.
func TestOrderedShadowFailureRollsBack(t *testing.T) {
	s, err := Open(":memory:")
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, s.Close()) })
	require.NoError(t, s.AddNodeContext(context.Background(), &basetypes.Node{ID: "old", Kind: basetypes.KindFunction, Name: "original"}))
	require.NoError(t, s.BeginShadowLoadContext(context.Background()))
	err = s.AddShadowBatchContext(context.Background(), []*basetypes.Node{
		{ID: "z", Kind: basetypes.KindFunction, Meta: map[string]any{"invalid": make(chan int)}},
		{ID: "a", Kind: basetypes.KindFunction, Name: "temporary"},
	}, nil)
	require.Error(t, err)
	require.Error(t, s.FinishShadowLoadContext(context.Background()))
	var names, searchNames string
	require.NoError(t, s.db.QueryRow(`SELECT group_concat(name) FROM nodes`).Scan(&names))
	require.NoError(t, s.db.QueryRow(`SELECT group_concat(name) FROM node_search_fts`).Scan(&searchNames))
	require.Equal(t, "original", names)
	require.Equal(t, "original", searchNames)
}
