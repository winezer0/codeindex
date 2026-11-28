package graph_sqlite

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/parser/basetypes"
)

// auditDiagnosticCacheNode populates ordinary columns alongside a shared diagnostic value.
func auditDiagnosticCacheNode(codeScope scope.CodeScope, name string, diagnostics any) *basetypes.Node {
	node := diagnosticScopedNode(codeScope, name, "audit.go")
	node.StartLine, node.StartCol, node.EndLine, node.EndCol = 3, 2, 8, 11
	node.UnitID, node.UnitKind = "example/module", "module"
	arity := basetypes.ExactArity(2)
	node.ArgCount = &arity
	node.Meta = map[string]any{
		basetypes.MetaValueFlowDiagnostics: diagnostics,
		basetypes.MetaSignature:            "Run(first, second)",
		basetypes.MetaVisibility:           basetypes.VisibilityPublic,
		basetypes.MetaDoc:                  "Diagnostic audit fixture.",
		basetypes.MetaComplexity:           7,
		basetypes.MetaContractMeta:         map[string]any{"line": 3, "nested": map[string]any{"count": 2}},
		basetypes.MetaArgTypes:             []string{"string", "int"},
	}
	node.InitNodeID()
	return node
}

// auditDiagnosticCacheNodes inserts several independent rows sharing the same payload.
func auditDiagnosticCacheNodes(t *testing.T, store *Store, count int, diagnostics any) []*basetypes.Node {
	t.Helper()
	nodes := make([]*basetypes.Node, count)
	for i := range nodes {
		nodes[i] = auditDiagnosticCacheNode(testEvictScope("audit"), fmt.Sprintf("Run%d", i), diagnostics)
	}
	require.NoError(t, store.AddBatchContext(t.Context(), nodes, nil))
	return nodes
}

// auditDiagnosticNodeMap compares complete nodes without relying on unspecified SQL ordering.
func auditDiagnosticNodeMap(t *testing.T, nodes []*basetypes.Node) map[string]*basetypes.Node {
	t.Helper()
	result := make(map[string]*basetypes.Node, len(nodes))
	for _, node := range nodes {
		require.NotContains(t, result, node.ID, "duplicate node callback")
		result[node.ID] = node
	}
	return result
}

// auditDiagnosticCollect reads a complete audit stream through its public contract.
func auditDiagnosticCollect(ctx context.Context, streamer graph_store.ContextAuditSnapshotStreamer) ([]*basetypes.Node, []*basetypes.Edge, error) {
	var nodes []*basetypes.Node
	var edges []*basetypes.Edge
	err := streamer.StreamAuditSnapshotContext(ctx, func(node *basetypes.Node) error {
		nodes = append(nodes, node)
		return nil
	}, func(edge *basetypes.Edge) error {
		edges = append(edges, edge)
		return nil
	})
	return nodes, edges, err
}

// TestAuditDiagnosticCacheCompleteRows preserves every node field and arbitrary diagnostic shapes.
func TestAuditDiagnosticCacheCompleteRows(t *testing.T) {
	store := diagnosticTestStore(t)
	values := []any{
		nil, []any{}, "invalid shape remains visible", false,
		int64(9007199254740993),
		diagnosticSetFixture("complete"), diagnosticSetFixture("complete"),
		map[string]any{"count": 3, "nested": []any{nil, true, "text"}},
	}
	nodes := make([]*basetypes.Node, len(values)+2)
	for i, value := range values {
		nodes[i] = auditDiagnosticCacheNode(testEvictScope("audit"), fmt.Sprintf("Run%d", i), value)
	}
	// Identical payloads in another scope must not share storage ownership.
	nodes[len(values)] = auditDiagnosticCacheNode(testEvictScope("other"), "Other", diagnosticSetFixture("complete"))
	nodes[len(values)+1] = auditDiagnosticCacheNode(testEvictScope("audit"), "NoDiagnostics", nil)
	delete(nodes[len(values)+1].Meta, basetypes.MetaValueFlowDiagnostics)
	edges := []*basetypes.Edge{{From: nodes[0].ID, To: nodes[1].ID, Kind: basetypes.EdgeCalls,
		SourceFile: "audit.go", Line: 7, SourceCol: 3, Origin: basetypes.OriginASTResolved,
		Meta: map[string]any{"nested": map[string]any{"items": []any{2, 1, 2}}}}}
	require.NoError(t, store.AddBatchContext(t.Context(), nodes, edges))
	wantNodes, err := store.AllNodesContext(t.Context())
	require.NoError(t, err)
	wantEdges, err := store.AllEdgesContext(t.Context())
	require.NoError(t, err)
	gotNodes, gotEdges, err := auditDiagnosticCollect(t.Context(), store)
	require.NoError(t, err)
	require.Equal(t, auditDiagnosticNodeMap(t, wantNodes), auditDiagnosticNodeMap(t, gotNodes))
	require.ElementsMatch(t, wantEdges, gotEdges)
	// The final graph audit continues to read the full diagnostic-bearing rows.
	require.NoError(t, graph_store.AuditGraphContext(t.Context(), store))
}

// TestAuditDiagnosticCacheCallbacksOwnNestedValues prevents shared mutable cache results.
func TestAuditDiagnosticCacheCallbacksOwnNestedValues(t *testing.T) {
	store := diagnosticTestStore(t)
	value := []any{
		map[string]any{"count": int64(9007199254740993), "nested": []any{map[string]any{"name": "original"}}},
		map[string]any{"count": 2},
		map[string]any{"count": 2},
	}
	auditDiagnosticCacheNodes(t, store, 3, value)
	want, err := store.AllNodesContext(t.Context())
	require.NoError(t, err)
	expected := auditDiagnosticNodeMap(t, want)
	visited := 0
	err = store.StreamAuditSnapshotContext(t.Context(), func(node *basetypes.Node) error {
		require.Equal(t, expected[node.ID], node)
		visited++
		items := node.Meta[basetypes.MetaValueFlowDiagnostics].([]any)
		first := items[0].(map[string]any)
		require.Equal(t, int(9007199254740993), first["count"])
		first["count"] = 99
		first["nested"].([]any)[0].(map[string]any)["name"] = "changed by callback"
		items[1] = "changed array element"
		node.Meta["callback_only"] = true
		return nil
	}, func(*basetypes.Edge) error { return nil })
	require.NoError(t, err)
	require.Equal(t, 3, visited)
	after, err := store.AllNodesContext(t.Context())
	require.NoError(t, err)
	require.Equal(t, expected, auditDiagnosticNodeMap(t, after))
	streamed, _, err := auditDiagnosticCollect(t.Context(), store)
	require.NoError(t, err)
	require.Equal(t, expected, auditDiagnosticNodeMap(t, streamed))
}

// TestAuditDiagnosticCacheSnapshotAndNextStream isolates old payloads from committed replacements.
func TestAuditDiagnosticCacheSnapshotAndNextStream(t *testing.T) {
	store := diagnosticTestStore(t)
	original := auditDiagnosticCacheNodes(t, store, 3, diagnosticSetFixture("old snapshot"))
	wantOld, err := store.AllNodesContext(t.Context())
	require.NoError(t, err)
	old := auditDiagnosticNodeMap(t, wantOld)
	replacements := make([]*basetypes.Node, len(original))
	for i, node := range original {
		replacements[i] = graph_store.CloneNode(node)
		replacements[i].Meta[basetypes.MetaValueFlowDiagnostics] = diagnosticSetFixture("replacement")
	}
	var expired graph_store.ContextAuditSnapshotStreamer
	require.NoError(t, store.WithContextReadSession(t.Context(), func(reader graph_store.ContextReader) error {
		streamer := reader.(graph_store.ContextAuditSnapshotStreamer)
		expired = streamer
		visited := 0
		err := streamer.StreamAuditSnapshotContext(t.Context(), func(node *basetypes.Node) error {
			require.Equal(t, old[node.ID], node)
			visited++
			if visited == 1 {
				return store.AddBatchContext(t.Context(), replacements, nil)
			}
			return nil
		}, func(*basetypes.Edge) error { return nil })
		if err != nil {
			return err
		}
		require.Equal(t, 3, visited)
		// A second stream creates a fresh cache but remains in the same old read transaction.
		again, _, err := auditDiagnosticCollect(t.Context(), streamer)
		if err == nil {
			require.Equal(t, old, auditDiagnosticNodeMap(t, again))
		}
		return err
	}))
	_, _, err = auditDiagnosticCollect(t.Context(), expired)
	require.ErrorIs(t, err, graph_store.ErrContextReadSessionClosed)
	wantNew, err := store.AllNodesContext(t.Context())
	require.NoError(t, err)
	updated, _, err := auditDiagnosticCollect(t.Context(), store)
	require.NoError(t, err)
	require.Equal(t, auditDiagnosticNodeMap(t, wantNew), auditDiagnosticNodeMap(t, updated))
	require.NotEqual(t, old, auditDiagnosticNodeMap(t, updated))
	diagnosticRequireSetCount(t, store, 1)
}

// TestAuditDiagnosticCacheRechecksCorruptionNextStream rejects changed bytes after a cache hit.
func TestAuditDiagnosticCacheRechecksCorruptionNextStream(t *testing.T) {
	store := diagnosticTestStore(t)
	auditDiagnosticCacheNodes(t, store, 3, diagnosticSetFixture("original"))
	want, err := store.AllNodesContext(t.Context())
	require.NoError(t, err)
	expected := auditDiagnosticNodeMap(t, want)
	visited := 0
	err = store.StreamAuditSnapshotContext(t.Context(), func(node *basetypes.Node) error {
		require.Equal(t, expected[node.ID], node)
		visited++
		if visited == 2 {
			_, err := store.db.Exec(`UPDATE node_diagnostic_sets SET payload = ?`, []byte(`[]`))
			return err
		}
		return nil
	}, func(*basetypes.Edge) error { return nil })
	require.NoError(t, err, "the active transaction must retain its valid snapshot")
	require.Equal(t, 3, visited)
	_, _, streamErr := auditDiagnosticCollect(t.Context(), store)
	_, readErr := store.AllNodesContext(t.Context())
	require.ErrorContains(t, streamErr, nodeDiagnosticHashMismatch)
	require.ErrorContains(t, readErr, nodeDiagnosticHashMismatch)
	require.ErrorIs(t, streamErr, graph_store.ErrBackendUnavailable)
	require.ErrorIs(t, readErr, graph_store.ErrBackendUnavailable)
}

// TestAuditDiagnosticCacheStillChecksEachRow rejects non-diagnostic corruption after cache hits.
func TestAuditDiagnosticCacheStillChecksEachRow(t *testing.T) {
	for _, tc := range []struct {
		name   string
		update string
		want   string
	}{
		{name: "metadata_shape", update: `UPDATE nodes SET meta = '[]' WHERE id = ?`, want: "meta blob is not a JSON object"},
		{name: "inline_duplicate", update: `UPDATE nodes SET meta = '{"value_flow_diagnostics":null}' WHERE id = ?`, want: nodeDiagnosticDuplicate},
		{name: "access_state", update: `UPDATE nodes SET access_scope_state = 'unknown' WHERE id = ?`, want: "state \"unknown\" is not persistable"},
		{name: "arity", update: `UPDATE nodes SET arg_count = 'invalid' WHERE id = ?`, want: "invalid"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			store := diagnosticTestStore(t)
			auditDiagnosticCacheNodes(t, store, 3, diagnosticSetFixture("shared"))
			ordered, err := store.AllNodesContext(t.Context())
			require.NoError(t, err)
			require.Len(t, ordered, 3)
			_, err = store.db.Exec(tc.update, ordered[2].ID)
			require.NoError(t, err)
			visited := 0
			err = store.StreamAuditSnapshotContext(t.Context(), func(node *basetypes.Node) error {
				require.Equal(t, ordered[visited], node)
				visited++
				return nil
			}, func(*basetypes.Edge) error { return nil })
			require.ErrorContains(t, err, tc.want)
			require.ErrorIs(t, err, graph_store.ErrBackendUnavailable)
			require.Equal(t, 2, visited, "two valid rows must warm and reuse the diagnostic cache")
			_, uncachedErr := store.AllNodesContext(t.Context())
			require.ErrorContains(t, uncachedErr, tc.want)
		})
	}
}

// TestAuditDiagnosticCacheFailureAfterHit releases the session on cancellation and callback errors.
func TestAuditDiagnosticCacheFailureAfterHit(t *testing.T) {
	for _, cancelInstead := range []bool{false, true} {
		t.Run(map[bool]string{false: "callback", true: "cancel"}[cancelInstead], func(t *testing.T) {
			store := diagnosticTestStore(t)
			auditDiagnosticCacheNodes(t, store, 3, diagnosticSetFixture("shared"))
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			want := errors.New("diagnostic callback failed after cache hit")
			if cancelInstead {
				want = context.Canceled
			}
			visited, edges := 0, 0
			err := store.StreamAuditSnapshotContext(ctx, func(*basetypes.Node) error {
				visited++
				if visited == 2 && cancelInstead {
					cancel()
					return nil
				}
				if visited == 2 {
					return want
				}
				return nil
			}, func(*basetypes.Edge) error { edges++; return nil })
			require.ErrorIs(t, err, want)
			if cancelInstead {
				// Rows.Next observes cancellation asynchronously, so the last fixture row may already be available.
				require.GreaterOrEqual(t, visited, 2)
				require.LessOrEqual(t, visited, 3)
			} else {
				require.Equal(t, 2, visited)
			}
			require.Zero(t, edges)
			got, _, err := auditDiagnosticCollect(t.Context(), store)
			require.NoError(t, err)
			uncached, err := store.AllNodesContext(t.Context())
			require.NoError(t, err)
			require.Equal(t, auditDiagnosticNodeMap(t, uncached), auditDiagnosticNodeMap(t, got))
		})
	}
}
