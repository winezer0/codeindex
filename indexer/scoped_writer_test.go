package indexer

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
	modulelink "github.com/winezer0/codeindex/enrich/modulelink"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/precontext/workspace"
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/parser/basetypes"
)

// TestNormalizeScopedNodeCanonicalizesMethodNodeName verifies persisted nodes use Name as the method identity.
func TestNormalizeScopedNodeCanonicalizesMethodNodeName(t *testing.T) {
	node := &basetypes.Node{
		ID:       basetypes.ToNode{NodeKind: basetypes.KindMethod, Name: "*.Query", Method: "Query", Language: basetypes.LanguageGo, IsResolved: true}.ToNodeID(),
		Kind:     basetypes.KindMethod,
		Name:     "*.Query",
		Language: basetypes.LanguageGo,
	}
	if err := normalizeScopedNode(node, "repo", "workspace"); err != nil {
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
	if err := normalizeScopedEdge(edge, "repo", "workspace"); err != nil {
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
	writer := &scopedWriter{ContextGraphWriter: graph, repoPrefix: "repo", workspaceID: "workspace"}
	manifest := &workspace.WorkspaceManifest{Ecosystem: workspace.WorkspaceNPM, ManifestPath: "package.json"}
	members := []workspace.WorkspaceMember{{ManifestPath: "packages/app/package.json", Dir: "packages/app"}}
	rawRoot, _ := modulelink.BuildWorkspaceArtifacts(manifest, members)
	require.Equal(t, "pkgws::npm:.", rawRoot.ID)
	require.NoError(t, modulelink.Materialize(modulelink.MaterializeInput{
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
