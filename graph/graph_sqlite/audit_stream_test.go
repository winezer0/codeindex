package graph_sqlite

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/parser/basetypes"
)

type materializedAuditReader struct{ graph_store.ContextGraphReader }

// TestStreamingAuditMatchesMaterialized validates complete rows and rejects persisted corruption.
func TestStreamingAuditMatchesMaterialized(t *testing.T) {
	for _, mutation := range []string{
		"",
		"UPDATE nodes SET name='corrupt'",
		"UPDATE edges SET from_id='missing'",
		"UPDATE edges SET to_id='missing'",
		"UPDATE edges SET meta='[]'",
		`UPDATE nodes SET meta='{"complexity":"bad"}'`,
		`UPDATE edges SET meta='{"candidate_count":"bad"}'`,
		`UPDATE edges SET meta='{"query_candidate_branch":true}'`,
		"UPDATE edges SET vias='{'",
		"UPDATE edges SET arg_count='invalid'",
	} {
		t.Run(mutation, func(t *testing.T) {
			store, err := Open(":memory:")
			require.NoError(t, err)
			t.Cleanup(func() { require.NoError(t, store.Close()) })
			scopeID, err := scope.BuildScopeID("workspace", "repo", "project")
			require.NoError(t, err)
			node := canonicalSQLiteTestNode(&basetypes.Node{Kind: basetypes.KindFunction, Name: "run", Language: basetypes.LanguageGo, FilePath: "main.go", StartLine: 1, StartCol: 1, ScopeID: scopeID, WorkspaceID: "workspace", RepoPrefix: "repo", ProjectID: "project"})
			require.NoError(t, store.AddBatchContext(t.Context(), []*basetypes.Node{node}, []*basetypes.Edge{{From: node.ID, To: node.ID, Kind: basetypes.EdgeCalls, SourceFile: "main.go", Line: 2, SourceCol: 1}}))
			if mutation != "" {
				_, err = store.db.Exec(mutation)
				require.NoError(t, err)
			}
			before := graph_store.AuditGraphContext(t.Context(), materializedAuditReader{store})
			after := graph_store.AuditGraphContext(t.Context(), store)
			if mutation == "" {
				require.NoError(t, before)
				require.NoError(t, after)
			} else {
				require.Error(t, before)
				require.Error(t, after)
			}
			for _, category := range []error{graph_store.ErrPersistedNodeFields, graph_store.ErrPersistedEdgeEndpoint, graph_store.ErrProjectionEdgePersistence, graph_store.ErrBackendUnavailable} {
				require.Equal(t, errors.Is(before, category), errors.Is(after, category))
			}
		})
	}
}

func TestAuditProjectionReturnsValidatedContractFields(t *testing.T) {
	store, err := Open(":memory:")
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, store.Close()) })
	scopeID, err := scope.BuildScopeID("workspace", "repo", "project")
	require.NoError(t, err)
	node := canonicalSQLiteTestNode(&basetypes.Node{
		Kind: basetypes.KindFunction, Name: "run", Language: basetypes.LanguageGo,
		FilePath: "main.go", StartLine: 1, StartCol: 1, ScopeID: scopeID,
		WorkspaceID: "workspace", RepoPrefix: "repo", ProjectID: "project",
		Version: "v1", SystemLayer: basetypes.SystemLayerStdlib,
		Meta: map[string]any{"custom": map[string]any{"value": 1}, basetypes.MetaVersion: "obsolete"},
	})
	edge := &basetypes.Edge{
		From: node.ID, To: node.ID, Kind: basetypes.EdgeCalls, SourceFile: "main.go", Line: 2,
		Meta: map[string]any{"custom": []any{"retained only by the full reader"}},
	}
	require.NoError(t, store.AddBatchContext(t.Context(), []*basetypes.Node{node}, []*basetypes.Edge{edge}))
	nodeCount, edgeCount := 0, 0
	err = store.StreamAuditProjectionContext(t.Context(), func(got *basetypes.Node) error {
		nodeCount++
		require.Equal(t, node.ID, got.ID)
		require.Equal(t, basetypes.KindFunction, got.Kind)
		require.Equal(t, scopeID, got.ScopeID)
		require.Equal(t, "v1", got.Version)
		require.Equal(t, basetypes.SystemLayerStdlib, got.SystemLayer)
		require.Nil(t, got.Meta)
		return nil
	}, func(got *basetypes.Edge) error {
		edgeCount++
		require.Equal(t, node.ID, got.From)
		require.Equal(t, node.ID, got.To)
		require.Equal(t, basetypes.EdgeCalls, got.Kind)
		require.Nil(t, got.Meta)
		return nil
	})
	require.NoError(t, err)
	require.Equal(t, 1, nodeCount)
	require.Equal(t, 1, edgeCount)
}

func TestResolutionReportStreamKeepsRequiredFieldsAndRejectsCorruption(t *testing.T) {
	store, err := Open(":memory:")
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, store.Close()) })
	edge := &basetypes.Edge{
		From: "caller", To: "target", Kind: basetypes.EdgeCalls,
		TargetModuleClass: basetypes.ModuleDependency, ResolutionState: basetypes.ResolutionExternal,
		Origin: basetypes.OriginTextMatched, Meta: map[string]any{
			basetypes.MetaResolverReason: "text_match", "unused": []any{1, 2, 3},
		},
	}
	require.NoError(t, store.AddEdgeContext(t.Context(), edge))
	count := 0
	err = store.StreamResolutionReportEdgesContext(t.Context(), func(projected *basetypes.Edge) error {
		count++
		require.Equal(t, edge.Kind, projected.Kind)
		require.Equal(t, edge.Origin, projected.Origin)
		require.Equal(t, edge.TargetModuleClass, projected.TargetModuleClass)
		require.Equal(t, edge.ResolutionState, projected.ResolutionState)
		require.Equal(t, "text_match", projected.Meta[basetypes.MetaResolverReason])
		require.NotContains(t, projected.Meta, "unused")
		return nil
	})
	require.NoError(t, err)
	require.Equal(t, 1, count)

	// Duplicate JSON keys retain encoding/json's last-value behavior.
	_, err = store.db.Exec(`UPDATE edges SET meta = ?`, []byte(`{"resolver_reason":"text_match","resolver_reason":5}`))
	require.NoError(t, err)
	err = store.StreamResolutionReportEdgesContext(t.Context(), func(projected *basetypes.Edge) error {
		require.NotContains(t, projected.Meta, basetypes.MetaResolverReason)
		return nil
	})
	require.NoError(t, err)

	_, err = store.db.Exec(`UPDATE edges SET meta='[]'`)
	require.NoError(t, err)
	err = store.StreamResolutionReportEdgesContext(t.Context(), func(*basetypes.Edge) error { return nil })
	require.Error(t, err, "projection must reject malformed persisted metadata")
}

func TestAuditProjectionRejectsCorruptDiagnosticPayload(t *testing.T) {
	store, err := Open(":memory:")
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, store.Close()) })
	auditDiagnosticCacheNodes(t, store, 2, diagnosticSetFixture("projection audit"))
	require.NoError(t, graph_store.AuditGraphContext(t.Context(), store))
	_, err = store.db.Exec("UPDATE node_diagnostic_sets SET payload = ?", []byte(`[]`))
	require.NoError(t, err)
	err = graph_store.AuditGraphContext(t.Context(), store)
	require.ErrorContains(t, err, nodeDiagnosticHashMismatch)
	require.ErrorIs(t, err, graph_store.ErrBackendUnavailable)
}

// TestStreamingAuditCancellationAndCallbackErrors verifies cancellation and callback failures escape the read session.
func TestStreamingAuditCancellationAndCallbackErrors(t *testing.T) {
	store, err := Open(":memory:")
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, store.Close()) })
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	require.ErrorIs(t, graph_store.AuditGraphContext(ctx, store), context.Canceled)
	require.ErrorIs(t, graph_store.AuditGraphContext(nil, store), graph_store.ErrNilContext)
	require.ErrorIs(t, store.StreamAuditProjectionContext(ctx, func(*basetypes.Node) error { return nil }, func(*basetypes.Edge) error { return nil }), context.Canceled)
	require.ErrorIs(t, store.StreamAuditSnapshotContext(t.Context(), nil, nil), graph_store.ErrContextReaderUnavailable)
	require.ErrorIs(t, store.StreamAuditProjectionContext(t.Context(), nil, nil), graph_store.ErrContextReaderUnavailable)
	require.NoError(t, store.AddNodeContext(t.Context(), &basetypes.Node{ID: "a", Kind: basetypes.KindFunction}))
	want := errors.New("callback failed")
	err = store.StreamAuditSnapshotContext(t.Context(), func(*basetypes.Node) error { return want }, func(*basetypes.Edge) error { return nil })
	require.ErrorIs(t, err, want)
	err = store.StreamAuditProjectionContext(t.Context(), func(*basetypes.Node) error { return want }, func(*basetypes.Edge) error { return nil })
	require.ErrorIs(t, err, want)
	require.NoError(t, store.WithContextReadSession(t.Context(), func(reader graph_store.ContextReader) error {
		return reader.(graph_store.ContextAuditSnapshotStreamer).StreamAuditSnapshotContext(t.Context(), func(*basetypes.Node) error { return nil }, func(*basetypes.Edge) error { return nil })
	}))
}

// TestStreamingAuditPinsReadSnapshot excludes concurrent writes and rejects expired read-session reuse.
func TestStreamingAuditPinsReadSnapshot(t *testing.T) {
	store, err := Open(filepath.Join(t.TempDir(), "audit.sqlite"))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, store.Close()) })
	require.NoError(t, store.AddNodeContext(t.Context(), &basetypes.Node{ID: "original", Kind: basetypes.KindFunction}))
	var seen []string
	var retained graph_store.ContextAuditSnapshotStreamer
	var retainedProjection graph_store.ContextAuditProjectionStreamer
	var projectionSeen []string
	require.NoError(t, store.WithContextReadSession(t.Context(), func(reader graph_store.ContextReader) error {
		retained = reader.(graph_store.ContextAuditSnapshotStreamer)
		retainedProjection = reader.(graph_store.ContextAuditProjectionStreamer)
		if err := retained.StreamAuditSnapshotContext(t.Context(), func(node *basetypes.Node) error {
			seen = append(seen, node.ID)
			return store.AddNodeContext(t.Context(), &basetypes.Node{ID: "later", Kind: basetypes.KindFunction})
		}, func(*basetypes.Edge) error { return nil }); err != nil {
			return err
		}
		return retainedProjection.StreamAuditProjectionContext(t.Context(), func(node *basetypes.Node) error {
			projectionSeen = append(projectionSeen, node.ID)
			return nil
		}, func(*basetypes.Edge) error { return nil })
	}))
	require.Equal(t, []string{"original"}, seen)
	require.Equal(t, []string{"original"}, projectionSeen)
	count, err := store.NodeCountContext(t.Context())
	require.NoError(t, err)
	require.Equal(t, 2, count)
	require.ErrorIs(t, retained.StreamAuditSnapshotContext(t.Context(), func(*basetypes.Node) error { return nil }, func(*basetypes.Edge) error { return nil }), graph_store.ErrContextReadSessionClosed)
	require.ErrorIs(t, retainedProjection.StreamAuditProjectionContext(t.Context(), func(*basetypes.Node) error { return nil }, func(*basetypes.Edge) error { return nil }), graph_store.ErrContextReadSessionClosed)
}
