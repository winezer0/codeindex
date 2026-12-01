package graph_sqlite

import (
	"context"
	"hash/maphash"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// TestShadowMembershipCancellation preserves explicit rollback after an interrupted batch.
func TestShadowMembershipCancellation(t *testing.T) {
	store, _ := h24PrivateStore(t)
	require.NoError(t, store.BeginShadowLoadContext(t.Context()))
	require.NoError(t, store.AddShadowBatchContext(t.Context(), h24ShadowFacts().nodes, nil))
	require.NoError(t, store.AddShadowBatchContext(t.Context(), nil, membershipEdges()))
	require.NotEmpty(t, store.shadowEdges.bits)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	invalid := graph_store.CloneEdge(membershipEdges()[0])
	invalid.Line = 200000
	invalid.Meta["unencodable"] = func() {}
	store.writeMu.Lock()
	err := store.insertEdgeLocked(ctx, store.shadowInsertEdge, store.shadowTx, invalid)
	store.writeMu.Unlock()
	require.ErrorIs(t, err, context.Canceled)
	require.ErrorIs(t, store.AddShadowBatchContext(ctx, nil, membershipEdges()), context.Canceled)
	require.NoError(t, store.AbortShadowLoadContext(t.Context()))
	require.Nil(t, store.shadowEdges.bits)
	var count int
	require.NoError(t, store.db.QueryRow(`SELECT count(*) FROM edges`).Scan(&count))
	require.Zero(t, count)
}

// membershipEdges preserves realistic scoped metadata while varying the complete SQL key.
func membershipEdges() []*basetypes.Edge {
	base := h24ShadowFacts().edges[0]
	edges := make([]*basetypes.Edge, shadowMembershipMinimumBatch+3)
	for i := range edges {
		edges[i] = graph_store.CloneEdge(base)
		edges[i].Line = i + 10
	}
	return edges
}

// TestShadowMembershipMatchesLookup verifies duplicate merges and forced false positives against normal writes.
func TestShadowMembershipMatchesLookup(t *testing.T) {
	var snapshots []h24State
	for _, private := range []bool{false, true} {
		var store *Store
		var err error
		if private {
			store, _ = h24PrivateStore(t)
		} else {
			store, err = Open(filepath.Join(t.TempDir(), "normal.sqlite"))
			require.NoError(t, err)
			t.Cleanup(func() { require.NoError(t, store.Close()) })
		}
		require.NoError(t, store.BeginShadowLoadContext(t.Context()))
		require.NoError(t, store.AddShadowBatchContext(t.Context(), h24ShadowFacts().nodes, nil))
		edges := membershipEdges()
		require.NoError(t, store.AddShadowBatchContext(t.Context(), nil, edges))
		if private {
			require.NotEmpty(t, store.shadowEdges.bits)
		}
		for _, edge := range edges {
			edge.Meta["detail"] = "updated"
			edge.Vias = []string{"lsp"}
		}
		require.NoError(t, store.AddShadowBatchContext(t.Context(), nil, edges))
		if private {
			for i := range store.shadowEdges.bits {
				store.shadowEdges.bits[i] = ^uint64(0)
			}
		}
		newEdge := graph_store.CloneEdge(edges[0])
		newEdge.Line = 100000
		require.NoError(t, store.AddShadowBatchContext(t.Context(), nil, []*basetypes.Edge{newEdge}))
		h24WriteShadowFacts(t, store, h24ShadowFacts())
		require.NoError(t, store.FinishShadowLoadContext(t.Context()))
		require.Nil(t, store.shadowEdges.bits)
		snapshots = append(snapshots, h24Snapshot(t, store))
	}
	require.Equal(t, snapshots[0], snapshots[1])
}

// TestShadowMembershipOwnership verifies schema changes, small batches and rollback discard the proof.
func TestShadowMembershipOwnership(t *testing.T) {
	for _, mode := range []string{"schema_before", "schema_after", "small", "failure"} {
		t.Run(mode, func(t *testing.T) {
			store, _ := h24PrivateStore(t)
			before := h24Schema(t, store.db)
			if mode == "schema_before" {
				_, err := store.db.Exec(`CREATE TRIGGER custom_noop AFTER INSERT ON edges BEGIN SELECT 1; END`)
				require.NoError(t, err)
			}
			require.NoError(t, store.BeginShadowLoadContext(t.Context()))
			require.NoError(t, store.AddShadowBatchContext(t.Context(), h24ShadowFacts().nodes, nil))
			edges := membershipEdges()
			if mode == "small" {
				require.NoError(t, store.AddShadowBatchContext(t.Context(), nil, edges[:1]))
			}
			if mode == "failure" {
				require.NoError(t, store.shadowInsertEdge.Close())
				require.Error(t, store.AddShadowBatchContext(t.Context(), nil, edges))
				require.Error(t, store.FinishShadowLoadContext(t.Context()))
				require.Nil(t, store.shadowEdges.bits)
				require.Equal(t, before, h24Schema(t, store.db))
				return
			}
			require.NoError(t, store.AddShadowBatchContext(t.Context(), nil, edges))
			if mode == "schema_after" {
				require.NotEmpty(t, store.shadowEdges.bits)
				_, err := store.shadowTx.Exec(`CREATE TRIGGER custom_noop AFTER INSERT ON edges BEGIN SELECT 1; END`)
				require.NoError(t, err)
				require.NoError(t, store.AddShadowBatchContext(t.Context(), nil, edges))
			}
			require.Nil(t, store.shadowEdges.bits)
			require.NoError(t, store.AbortShadowLoadContext(t.Context()))
			require.Nil(t, store.shadowEdges.bits)
		})
	}
}

// TestMembershipHasNoFalseNegatives includes embedded delimiters and distinct alias identities.
func TestMembershipHasNoFalseNegatives(t *testing.T) {
	m := shadowEdgeMembership{seed: maphash.MakeSeed(), bits: make([]uint64, shadowMembershipWords)}
	keys := []basetypes.EdgeKey{{From: "a\x00b", To: "c", Alias: "x"}, {From: "a", To: "b\x00c", Alias: "y"}, {From: "a", To: "c", RelationIdentity: "[]"}}
	for _, key := range keys {
		require.False(t, m.maybe(m.hash(key)))
	}
	for _, key := range keys {
		m.add(m.hash(key))
	}
	for _, key := range keys {
		require.True(t, m.maybe(m.hash(key)))
	}
}
