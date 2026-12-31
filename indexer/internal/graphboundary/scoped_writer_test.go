package graphboundary

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
	modulelink "github.com/winezer0/codeindex/enrich/modulelink"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/precontext/workspace"
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/parser/basetypes"
)

func TestScopedWriterUsesNativeSourceNodeScope(t *testing.T) {
	ctx := t.Context()
	graph := graph_memory.New()
	writer := NewScopedWriter(graph, "repo", "workspace")
	node := func(name string) *basetypes.Node {
		value := &basetypes.Node{Kind: basetypes.KindFunction, Name: name, ProjectID: "nested", Language: basetypes.LanguageGo}
		value.ID = value.IdentityTarget().NativeNodeID()
		return value
	}
	source, destination := node("source"), node("destination")
	oldFrom, oldTo := source.ID, destination.ID
	call := &basetypes.Edge{From: oldFrom, To: oldTo, Kind: basetypes.EdgeCalls, Line: 3}
	require.NoError(t, writer.AddBatchContext(ctx, []*basetypes.Node{source, destination}, []*basetypes.Edge{call}))
	require.True(t, source.HasNativeIdentity())
	require.True(t, destination.HasNativeIdentity())
	require.NotEqual(t, oldFrom, source.ID)
	require.Equal(t, source.ID, call.From)
	require.Equal(t, destination.ID, call.To)
	require.Equal(t, source.ScopeID, call.Meta[basetypes.MetaScopeID])
	require.Equal(t, "nested", call.Meta[basetypes.MetaProjectID])

	virtual := basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "unresolved", Language: basetypes.LanguageGo}
	virtual.ID = virtual.NativeNodeID()
	unresolved := &basetypes.Edge{From: source.ID, To: virtual.ID, Kind: basetypes.EdgeCalls, Line: 4, UnresolvedTarget: virtual.Clone()}
	require.NoError(t, writer.AddEdgeContext(ctx, unresolved))
	require.Equal(t, source.ScopeID, unresolved.UnresolvedTarget.ScopeID)
	require.Equal(t, unresolved.UnresolvedTarget.NativeNodeID(), unresolved.To)
	require.Equal(t, "nested", unresolved.Meta[basetypes.MetaProjectID])

	existing := &basetypes.Edge{From: source.ID, To: destination.ID, Kind: basetypes.EdgeCalls, Line: 5}
	_, err := writer.ApplyEdgeMutationContext(ctx, basetypes.EdgeMutation{UpsertEdges: []*basetypes.Edge{existing}})
	require.NoError(t, err)
	out, err := graph.GetOutEdgesContext(ctx, source.ID)
	require.NoError(t, err)
	require.Len(t, out, 3)
	for _, edge := range out {
		require.Equal(t, source.ScopeID, edge.Meta[basetypes.MetaScopeID])
	}
	require.ErrorIs(t, writer.AddEdgeContext(ctx, &basetypes.Edge{From: "1NJCHS", To: destination.ID,
		Kind: basetypes.EdgeCalls}), graph_store.ErrPersistedEdgeEndpoint)
}

// TestNormalizeScopedNodeCanonicalizesMethodNodeName verifies persisted nodes use Name as the method identity.
func TestNormalizeScopedNodeCanonicalizesMethodNodeName(t *testing.T) {
	node := &basetypes.Node{
		ID:       basetypes.ToNode{NodeKind: basetypes.KindMethod, Name: "*.Query", Method: "Query", Language: basetypes.LanguageGo, IsResolved: true}.ToNodeID(),
		Kind:     basetypes.KindMethod,
		Name:     "*.Query",
		Language: basetypes.LanguageGo,
	}
	if err := NormalizeScopedNode(node, "repo", "workspace"); err != nil {
		t.Fatalf("normalizeScopedNode() error = %v", err)
	}
	scopeID, err := scope.BuildScopeID("workspace", "repo", ".")
	if err != nil {
		t.Fatalf("BuildScopeID() error = %v", err)
	}
	parsed := basetypes.ToNodeFromID(node.ID)
	if parsed.Method != "" || parsed.Name != "*.Query" {
		t.Fatalf("normalized method identity = name:%q method:%q, want Name only", parsed.Name, parsed.Method)
	}
	if parsed.ScopeID != scopeID {
		t.Fatalf("normalized scope = %q, want %q", parsed.ScopeID, scopeID)
	}
}

// TestNormalizeScopedEdgeScopesExternalTarget verifies semantic edges use the active graph scope.
func TestNormalizeScopedEdgeScopesExternalTarget(t *testing.T) {
	edge := &basetypes.Edge{
		To: basetypes.ToNode{
			NodeKind: basetypes.KindMethod, Name: "Write", Method: "Write",
			PkgName: "net/http", TypeName: "ResponseWriter",
			Language: basetypes.LanguageGo, IsResolved: true,
		}.ToNodeID(),
	}
	if err := NormalizeScopedEdge(edge, "repo", "workspace"); err != nil {
		t.Fatalf("normalizeScopedEdge() error = %v", err)
	}
	scopeID, err := scope.BuildScopeID("workspace", "repo", ".")
	if err != nil {
		t.Fatalf("BuildScopeID() error = %v", err)
	}
	target := basetypes.ToNodeFromID(edge.To)
	if target.ScopeID != scopeID {
		t.Fatalf("normalized edge scope = %q, want %q", target.ScopeID, scopeID)
	}
	if target.Method != "Write" || target.TypeName != "ResponseWriter" {
		t.Fatalf("normalized edge target lost method identity: %#v", target)
	}
}

// TestScopedWriterPersistsWorkspaceRootAsCanonicalNode verifies virtual roots are normalized at the write boundary.
func TestScopedWriterPersistsWorkspaceRootAsCanonicalNode(t *testing.T) {
	ctx := context.Background()
	graph := graph_memory.New()
	writer := &ScopedWriter{ContextGraphWriter: graph, repoPrefix: "repo", workspaceID: "workspace"}
	manifest := &workspace.WorkspaceManifest{Ecosystem: workspace.WorkspaceNPM, ManifestPath: "package.json"}
	members := []workspace.WorkspaceMember{{ManifestPath: "packages/app/package.json", Dir: "packages/app"}}
	rawRoot, _ := modulelink.BuildWorkspaceArtifacts(manifest, members)
	require.Equal(t, "pkgws::npm:.", rawRoot.ID)
	require.NoError(t, modulelink.MaterializeContext(modulelink.MaterializeInput{
		Context:   ctx,
		Graph:     writer,
		Workspace: manifest,
		Members:   members,
	}))
	scopeID, err := scope.BuildScopeID("workspace", "repo", ".")
	require.NoError(t, err)
	expected := *rawRoot
	expected.RepoPrefix = "repo"
	expected.WorkspaceID = "workspace"
	expected.ProjectID = "."
	expected.ScopeID = scopeID
	expected.InitNodeID()
	persisted, err := graph.GetNodeContext(ctx, expected.ID)
	require.NoError(t, err)
	require.NotNil(t, persisted)
	require.Equal(t, expected.ID, persisted.ID)
	legacy, err := graph.GetNodeContext(ctx, rawRoot.ID)
	require.NoError(t, err)
	require.Nil(t, legacy)
}

func TestScopedWriterNormalizesReplacementWithoutMutatingCaller(t *testing.T) {
	ctx := context.Background()
	graph := graph_memory.New()
	writer := &ScopedWriter{ContextGraphWriter: graph, repoPrefix: "repo", workspaceID: "workspace"}
	source := &basetypes.Node{Kind: basetypes.KindFunction, Name: "source", FilePath: "a.go", Language: basetypes.LanguageGo}
	target := &basetypes.Node{Kind: basetypes.KindFunction, Name: "target", FilePath: "a.go", Language: basetypes.LanguageGo}
	require.NoError(t, writer.AddNodeContext(ctx, source))
	require.NoError(t, writer.AddNodeContext(ctx, target))
	old := &basetypes.Edge{From: source.ID, To: target.ID, Kind: basetypes.EdgeCalls, SourceFile: "a.go", Line: 1}
	require.NoError(t, writer.AddEdgeContext(ctx, old))
	replacement := &basetypes.Edge{From: source.ID, To: target.ID, Kind: basetypes.EdgeReferences, SourceFile: "a.go", Line: 1}
	result, err := writer.ApplyEdgeMutationContext(ctx, basetypes.EdgeMutation{
		Replacements: []basetypes.EdgeReplacement{{OldKey: basetypes.EdgeKeyOf(old), New: replacement}},
	})
	require.NoError(t, err)
	require.Equal(t, 1, result.Updated)
	require.Nil(t, replacement.Meta)
	edges, err := graph.GetOutEdgesContext(ctx, source.ID)
	require.NoError(t, err)
	require.Len(t, edges, 1)
	require.Equal(t, "repo", edges[0].Meta[basetypes.MetaRepoPrefix])
	require.Equal(t, "workspace", edges[0].Meta[basetypes.MetaWorkspaceID])
}

// writerWithoutSidecars models a graph boundary that lacks constant persistence.
type writerWithoutSidecars struct{ graph_store.ContextGraphWriter }

// TestPersistConstValuesRequiresCapabilityAndClearsEmptyFacts verifies the composition boundary.
func TestPersistConstValuesRequiresCapabilityAndClearsEmptyFacts(t *testing.T) {
	graph := graph_memory.New()
	require.ErrorIs(t, PersistConstValues(t.Context(), writerWithoutSidecars{graph}, "scope", "main.go", nil), graph_store.ErrConstantValueWriterUnavailable)
	scopeID, err := scope.BuildScopeID("workspace", "repo", ".")
	require.NoError(t, err)
	node := &basetypes.Node{Kind: basetypes.KindConstant, Name: "Value", FilePath: "main.go", ScopeID: scopeID, WorkspaceID: "workspace", RepoPrefix: "repo", ProjectID: "."}
	node.InitNodeID()
	require.NoError(t, graph.AddNodeContext(t.Context(), node))
	require.NoError(t, PersistConstValues(t.Context(), graph, scopeID, "main.go", []*basetypes.ConstValue{{NodeID: node.ID, FilePath: "main.go", Value: "value"}}))
	require.Error(t, PersistConstValues(t.Context(), graph, scopeID, "main.go", []*basetypes.ConstValue{{FilePath: "main.go", Value: "invalid"}}))
	require.NoError(t, PersistConstValues(t.Context(), graph, scopeID, "main.go", nil))
	values, err := graph.ConstantValuesByNodeIDsContext(t.Context(), scopeID, []string{node.ID})
	require.NoError(t, err)
	require.Equal(t, map[string]string{}, values)
}
