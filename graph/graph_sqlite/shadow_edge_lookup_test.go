package graph_sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

const selectEdgeMergeSQL = `SELECT vias, meta FROM edges WHERE from_id = ? AND to_id = ? AND kind = ? AND file_path = ? AND line = ? AND source_col = ? AND arg_count = ? AND alias = ? AND relation_identity = ?`

type preparedEdgeQueryer struct{ statement *sql.Stmt }

// QueryRowContext adapts the experimental prepared lookup without changing the production writer.
func (query preparedEdgeQueryer) QueryRowContext(ctx context.Context, _ string, args ...any) *sql.Row {
	return query.statement.QueryRowContext(ctx, args...)
}

// TestShadowMergeMatchesDirectAcrossBatches verifies duplicate metadata survives across separate shadow batches.
func TestShadowMergeMatchesDirectAcrossBatches(t *testing.T) {
	var facts [][]*basetypes.Edge
	for _, shadow := range []bool{false, true} {
		store, err := Open(":memory:")
		require.NoError(t, err)
		t.Cleanup(func() { require.NoError(t, store.Close()) })
		nodes := []*basetypes.Node{{ID: "a", Kind: basetypes.KindFunction}, {ID: "b", Kind: basetypes.KindFunction}}
		if shadow {
			require.NoError(t, store.BeginShadowLoadContext(t.Context()))
		}
		for i := range 2 {
			edges := []*basetypes.Edge{{From: "a", To: "b", Kind: basetypes.EdgeCalls, SourceFile: "main.go", Line: 1, Meta: map[string]any{"detail": fmt.Sprintf("value-%d", i)}}}
			if shadow {
				require.NoError(t, store.AddShadowBatchContext(t.Context(), nodes, edges))
			} else {
				require.NoError(t, store.AddBatchContext(t.Context(), nodes, edges))
			}
		}
		if shadow {
			require.NoError(t, store.FinishShadowLoadContext(t.Context()))
		}
		edges, err := graph_store.ReadAllEdgesStrict(t.Context(), store)
		require.NoError(t, err)
		facts = append(facts, edges)
	}
	require.Equal(t, facts[0], facts[1])
}

// BenchmarkEdgeMergeLookup isolates repeated SQL compilation from unchanged merge and write semantics.
func BenchmarkEdgeMergeLookup(b *testing.B) {
	for _, prepared := range []bool{false, true} {
		b.Run(fmt.Sprintf("prepared=%t", prepared), func(b *testing.B) {
			store, err := Open(":memory:")
			require.NoError(b, err)
			b.Cleanup(func() { require.NoError(b, store.Close()) })
			b.ReportAllocs()
			for b.Loop() {
				tx, err := store.db.BeginTx(b.Context(), nil)
				require.NoError(b, err)
				insert := tx.StmtContext(b.Context(), store.stmtInsertEdge)
				var queryer edgeQueryer = tx
				if prepared {
					lookup, err := tx.PrepareContext(b.Context(), selectEdgeMergeSQL)
					require.NoError(b, err)
					queryer = preparedEdgeQueryer{lookup}
				}
				for i := range 1000 {
					edge := &basetypes.Edge{From: "a", To: "b", Kind: basetypes.EdgeCalls, SourceFile: "main.go", Line: i + 1}
					require.NoError(b, store.insertEdgeLocked(b.Context(), insert, queryer, edge))
				}
				require.NoError(b, insert.Close())
				require.NoError(b, tx.Rollback())
			}
		})
	}
}
