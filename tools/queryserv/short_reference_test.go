package queryserv

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/winezer0/codeindex/analysiscontract"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_sqlite"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/codeindex/shortref"
	"github.com/winezer0/codeindex/tools/resultrefs"
	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

// TestNodeReferenceBackendParity exercises the public read path against both stores.
func TestNodeReferenceBackendParity(t *testing.T) {
	ctx := context.Background()
	memory := graph_memory.New()
	sqlite, err := graph_sqlite.Open(":memory:")
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, sqlite.Close()) })
	scopeID, err := scope.BuildScopeID("workspace", "repo", ".")
	require.NoError(t, err)
	require.NoError(t, sqlite.SetRepoIndexStateContext(ctx, graph_store.RepoIndexState{
		ScopeID: scopeID, WorkspaceID: "workspace", RepoPrefix: "repo", ProjectID: ".",
		AnalysisContractSnapshot: analysiscontract.ContractSnapshot(),
	}))
	for name, store := range map[string]graph_store.Store{"memory": memory, "sqlite": sqlite} {
		t.Run(name, func(t *testing.T) {
			node := &basetypes.Node{
				Kind: basetypes.KindFunction, Name: "A", ScopeID: scopeID,
				WorkspaceID: "workspace", RepoPrefix: "repo", ProjectID: ".",
			}
			node.ID = node.IdentityTarget().InitToNodeID()
			exerciseNodeReferences(t, store, node)
		})
	}
}

func TestNativeNodeReferenceBackendParity(t *testing.T) {
	ctx := t.Context()
	sqlite, err := graph_sqlite.Open(":memory:")
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, sqlite.Close()) })
	scopeID, err := scope.BuildScopeID("workspace", "repo", ".")
	require.NoError(t, err)
	require.NoError(t, sqlite.SetRepoIndexStateContext(ctx, graph_store.RepoIndexState{
		ScopeID: scopeID, WorkspaceID: "workspace", RepoPrefix: "repo", ProjectID: ".",
		AnalysisContractSnapshot: analysiscontract.ContractSnapshot(),
	}))
	for name, store := range map[string]graph_store.Store{"memory": graph_memory.New(), "sqlite": sqlite} {
		t.Run(name, func(t *testing.T) {
			node := &basetypes.Node{Kind: basetypes.KindFunction, Name: "Selected", ScopeID: scopeID,
				WorkspaceID: "workspace", RepoPrefix: "repo", ProjectID: "."}
			node.ID = node.IdentityTarget().NativeNodeID()
			require.NoError(t, store.AddNodeContext(ctx, node))
			target := basetypes.ToNode{NodeKind: basetypes.KindMethod, Name: "Missing", ScopeID: scopeID,
				WorkspaceID: "workspace", RepoPrefix: "repo", ProjectID: "."}
			target.ID = target.NativeNodeID()
			edge := &basetypes.Edge{From: node.ID, Kind: basetypes.EdgeCalls, Origin: basetypes.OriginASTInferred}
			edge.SetTarget(target)
			require.NoError(t, store.AddEdgeContext(ctx, edge))
			service, err := NewService(store)
			require.NoError(t, err)
			results, err := service.LookupNodeRefs(ctx, toolscontract.ReferenceScope{}, []string{node.ID, "absent", node.ID})
			require.NoError(t, err)
			require.Len(t, results, 3)
			binding := results[0]
			require.Equal(t, shortref.Node, binding.NativeKind)
			require.Equal(t, node.ID, binding.Reference.Value)
			require.Equal(t, binding, results[2])
			require.ErrorIs(t, results[1].Err, toolscontract.ErrNodeNotFound)
			missing, err := service.LookupNodeRefs(ctx, binding.Reference.Scope, []string{"absent"})
			require.NoError(t, err)
			require.ErrorIs(t, missing[0].Err, toolscontract.ErrNodeNotFound)

			endpoint := toolscontract.ShortReference{Scope: binding.Reference.Scope, Value: target.ID}
			wrongScope := endpoint
			wrongScope.Scope.Namespace = "other"
			lookups := []toolscontract.ReferenceLookup{
				{Reference: binding.Reference, Kind: shortref.Node},
				{Reference: binding.Reference, Kind: shortref.Path},
				{Reference: endpoint, Kind: shortref.Endpoint},
				{Reference: endpoint, Kind: shortref.Node},
				{Reference: binding.Reference, Kind: shortref.Endpoint},
				{Reference: wrongScope, Kind: shortref.Endpoint},
			}
			restored, err := service.ResolveRefs(ctx, binding.Reference.Scope, lookups)
			require.NoError(t, err)
			require.Equal(t, binding, restored[0])
			require.ErrorIs(t, restored[1].Err, toolscontract.ErrCapabilityUnavailable)
			require.Equal(t, toolscontract.ReferenceBinding{Reference: endpoint, CanonicalID: target.ID, NativeKind: shortref.Endpoint}, restored[2])
			require.ErrorIs(t, restored[3].Err, toolscontract.ErrNodeNotFound)
			require.ErrorIs(t, restored[4].Err, toolscontract.ErrNodeNotFound)
			require.ErrorIs(t, restored[5].Err, toolscontract.ErrRevisionMismatch)
			require.NoError(t, store.AddNodeContext(ctx, node))
			_, err = service.ResolveRefs(ctx, binding.Reference.Scope, lookups)
			require.ErrorIs(t, err, toolscontract.ErrRevisionMismatch)
		})
	}
}

// TestPublishResultRefsSnapshot rejects references from any other graph snapshot.
func TestPublishResultRefsSnapshot(t *testing.T) {
	ctx := t.Context()
	graph := graph_memory.New()
	registry, err := resultrefs.Open(ctx, ":memory:", resultrefs.Limits{Entries: 4, IdentityBytes: 8192, Retention: time.Minute})
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, registry.Close()) })
	service, err := NewSnapshotService(ctx, SnapshotConfig{Reader: graph, ResultReferences: registry})
	require.NoError(t, err)
	snapshot, err := service.SnapshotIdentity(ctx)
	require.NoError(t, err)
	request := toolscontract.ResultReferenceRequest{Snapshot: snapshot, Paths: []toolscontract.GraphPath{{NodeIDs: []string{"node"}}}}
	result, err := service.PublishResultRefs(ctx, request)
	require.NoError(t, err)
	ref := result.Paths[0]
	lookup := []toolscontract.ReferenceLookup{{Reference: ref.Reference, Kind: shortref.Path}}
	bindings, err := service.ResolveRefs(ctx, ref.Reference.Scope, lookup)
	require.NoError(t, err)
	require.Equal(t, []toolscontract.ReferenceBinding{ref}, bindings)
	lease, err := service.LeaseResultRefs(ctx, ref.Reference.Scope, lookup)
	require.NoError(t, err)
	require.False(t, lease.ExpiresAt().IsZero())
	t.Cleanup(func() { require.NoError(t, lease.Release(context.Background())) })
	require.NoError(t, graph.AddNodeContext(ctx, &basetypes.Node{ID: "new"}))
	_, err = service.ResolveRefs(ctx, ref.Reference.Scope, lookup)
	require.ErrorIs(t, err, toolscontract.ErrRevisionMismatch)
	_, err = service.PublishResultRefs(ctx, request)
	require.ErrorIs(t, err, toolscontract.ErrRevisionMismatch)
	_, err = service.LeaseResultRefs(ctx, ref.Reference.Scope, lookup)
	require.ErrorIs(t, err, toolscontract.ErrRevisionMismatch)
}

func TestSessionOwnsPublishedReferenceLeases(t *testing.T) {
	ctx := t.Context()
	owner, err := NewSession(SessionConfig{Source: graph_memory.New()})
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, owner.Close()) })
	var lease toolscontract.ResultReferenceLease
	require.NoError(t, owner.WithService(ctx, func(service *Service) error {
		snapshot, err := service.SnapshotIdentity(ctx)
		require.NoError(t, err)
		_, err = service.LeaseResultRefs(ctx, toolscontract.ReferenceScope{Namespace: "unknown", Snapshot: snapshot}, nil)
		require.ErrorIs(t, err, toolscontract.ErrRevisionMismatch)
		published, err := service.PublishResultRefs(ctx, toolscontract.ResultReferenceRequest{Snapshot: snapshot, Paths: []toolscontract.GraphPath{{NodeIDs: []string{"node"}}}})
		require.NoError(t, err)
		ref := published.Paths[0].Reference
		lease, err = service.LeaseResultRefs(ctx, ref.Scope, []toolscontract.ReferenceLookup{{Kind: shortref.Path, Reference: ref}})
		return err
	}))
	require.NotNil(t, lease)
	require.NoError(t, lease.Release(ctx))
}

// TestPublishShortReferencesFromReadOnlySQLite uses separate files for the graph and results.
func TestPublishShortReferencesFromReadOnlySQLite(t *testing.T) {
	ctx := t.Context()
	directory := t.TempDir()
	graphPath := filepath.Join(directory, "graph.sqlite")
	writer, err := graph_sqlite.Open(graphPath)
	require.NoError(t, err)
	func() {
		defer func() { require.NoError(t, writer.Close()) }()
		registerQuerySQLiteContract(t, writer)
		nodes := []*basetypes.Node{
			{ID: "source", Name: "source", Kind: basetypes.KindFunction},
			{ID: "sink", Name: "sink", Kind: basetypes.KindFunction},
		}
		edges := []*basetypes.Edge{{From: "source", To: "sink", Kind: basetypes.EdgeCalls}}
		applyQuerySQLiteScope(t, nodes, edges)
		require.NoError(t, writer.AddBatchContext(ctx, nodes, edges))
	}()
	before, err := os.ReadFile(graphPath)
	require.NoError(t, err)
	reader, err := graph_sqlite.OpenReadOnly(graphPath)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, reader.Close()) })
	registry, err := resultrefs.Open(ctx, filepath.Join(directory, "results.sqlite"), resultrefs.Limits{Entries: 4, IdentityBytes: 8192, Retention: time.Minute})
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, registry.Close()) })
	owner, err := NewSession(SessionConfig{Source: reader, ResultReferences: registry})
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, owner.Close()) })
	require.NoError(t, owner.WithService(ctx, func(service *Service) error {
		source, sink := benchmarkScopedNodeID("source"), benchmarkScopedNodeID("sink")
		nodes, err := service.LookupNodeRefs(ctx, toolscontract.ReferenceScope{}, []string{source, sink})
		require.NoError(t, err)
		require.Len(t, nodes, 2)
		for _, node := range nodes {
			require.NoError(t, node.Err)
			require.NotEmpty(t, node.Reference.Value)
		}
		paths, err := service.QueryFlowPaths(ctx, toolscontract.FlowPathRequest{
			SourceIDs: []string{source}, TargetIDs: []string{sink},
			FlowQueryOptions: toolscontract.FlowQueryOptions{Profile: basetypes.FlowCall, MaxDepth: 2, Limit: 1},
		})
		require.NoError(t, err)
		require.Len(t, paths.Paths, 1)
		published, err := service.PublishResultRefs(ctx, toolscontract.ResultReferenceRequest{Snapshot: nodes[0].Reference.Scope.Snapshot, Paths: paths.Paths})
		require.NoError(t, err)
		require.Len(t, published.Paths, 1)
		binding := published.Paths[0]
		resolved, err := service.ResolveRefs(ctx, binding.Reference.Scope, []toolscontract.ReferenceLookup{{Reference: binding.Reference, Kind: shortref.Path}})
		require.NoError(t, err)
		require.Equal(t, []toolscontract.ReferenceBinding{binding}, resolved)
		return nil
	}))
	after, err := os.ReadFile(graphPath)
	require.NoError(t, err)
	require.True(t, string(before) == string(after), "read-only graph file changed during reference publication")
}

// exerciseNodeReferences checks duplicate, missing, invalid and stale references.
func exerciseNodeReferences(t *testing.T, store graph_store.Store, node *basetypes.Node) {
	t.Helper()
	ctx := context.Background()
	require.NoError(t, store.AddNodeContext(ctx, node))
	service, err := NewService(store)
	require.NoError(t, err)
	list, err := service.LookupNodeRefs(ctx, toolscontract.ReferenceScope{}, []string{node.ID, "absent", node.ID})
	require.NoError(t, err)
	require.Len(t, list, 3)
	ref := list[0].Reference
	require.Equal(t, "N1", ref.Value)
	require.Equal(t, node.ID, list[0].CanonicalID)
	require.Equal(t, list[0], list[2])
	require.ErrorIs(t, list[1].Err, toolscontract.ErrNodeNotFound)
	missing := toolscontract.ShortReference{Scope: ref.Scope, Value: "N2"}
	malformed := toolscontract.ShortReference{Scope: ref.Scope, Value: "N01"}
	result, err := service.ResolveRefs(ctx, ref.Scope, []toolscontract.ReferenceLookup{
		{Kind: shortref.Node, Reference: ref},
		{Kind: shortref.Node, Reference: missing},
		{Kind: shortref.Node, Reference: malformed},
		{Kind: shortref.Node, Reference: ref},
	})
	require.NoError(t, err)
	require.Equal(t, list[0], result[0])
	require.Equal(t, result[0], result[3])
	require.ErrorIs(t, result[1].Err, toolscontract.ErrNodeNotFound)
	require.ErrorIs(t, result[2].Err, shortref.ErrInvalid)
	require.NoError(t, store.AddNodeContext(ctx, node))
	_, err = service.ResolveRefs(ctx, ref.Scope, nil)
	require.ErrorIs(t, err, toolscontract.ErrRevisionMismatch)
}
