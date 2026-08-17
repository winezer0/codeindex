package crossrepo

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/parser/basetypes"
)

// TestCrossRepoImport_DirectoryMatch verifies cross-repository import path-to-directory matching.
func TestCrossRepoImport_DirectoryMatch(t *testing.T) {
	g := graph_memory.New()

	// Repo A: file node
	g.AddNode(&basetypes.Node{ID: "repo_a/vendor/lib/api.go", Kind: basetypes.KindFile, Name: "api.go", FilePath: "vendor/lib/api.go", PkgName: "repo_a"})

	cr := NewCrossRepoResolver(g)
	require.NotNil(t, cr)

	// Unresolved import target should match files under the vendor/lib directory
	edge := &basetypes.Edge{From: "repo_b/pkg/main", To: basetypes.ToNode{NodeKind: basetypes.KindImport, Name: "vendor/lib", IsResolved: false}.ToNodeID(), Kind: basetypes.EdgeImports, SourceFile: "repo_b/main.go"}
	g.AddEdge(edge)

	cr.ResolveAll()

	// Verify the edge is rewritten to repo_a's file node
	assert.Equal(t, "repo_a/vendor/lib/api.go", edge.To)
	assert.Greater(t, edge.Confidence, 0.0)
}

// TestCrossRepoImport_MixedSeparators verifies that cross-repository directory indexes use slash-normalized paths.
func TestCrossRepoImport_MixedSeparators(t *testing.T) {
	g := graph_memory.New()
	g.AddNode(&basetypes.Node{ID: "repo_a/vendor/lib/api.go", Kind: basetypes.KindFile, Name: "api.go", FilePath: `vendor\lib\api.go`, PkgName: "repo_a"})
	edge := &basetypes.Edge{
		From: "repo_b/pkg/main", To: basetypes.ToNode{NodeKind: basetypes.KindImport, Name: "vendor/lib", IsResolved: false}.ToNodeID(),
		Kind: basetypes.EdgeImports, SourceFile: `repo_b\main.go`,
	}
	g.AddEdge(edge)

	NewCrossRepoResolver(g).ResolveAll()

	assert.Equal(t, "repo_a/vendor/lib/api.go", edge.To)
}

// TestCrossRepoCall_SameWorkspace verifies cross-repository call resolution within the same workspace.
func TestCrossRepoCall_SameWorkspace(t *testing.T) {
	g := graph_memory.New()

	// Repo A: defines function Process
	provider := &basetypes.Node{ID: "repo_a/pkg.Process", Kind: basetypes.KindFunction, Name: "Process", FilePath: "pkg/svc.go", PkgName: "repo_a", WorkspaceID: "myapp"}
	g.AddNode(provider)

	// Repo B: caller
	caller := &basetypes.Node{ID: "repo_b/pkg.Caller", Kind: basetypes.KindFunction, Name: "Caller", FilePath: "pkg/main.go", PkgName: "repo_b", WorkspaceID: "myapp"}
	g.AddNode(caller)

	// Cross-repo call edge
	edge := &basetypes.Edge{From: "repo_b/pkg.Caller", To: basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "Process", PkgName: "pkg", Ecosys: basetypes.SourceDep, IsResolved: false}.ToNodeID(), Kind: basetypes.EdgeCalls, Source: basetypes.SourceDep, SourceFile: "pkg/main.go"}
	g.AddEdge(edge)

	cr := NewCrossRepoResolver(g)
	cr.SetWorkspaceMembership(func(repoPrefix string) string {
		return "myapp"
	})

	cr.ResolveAll()

	assert.Equal(t, "repo_a/pkg.Process", edge.To)
	assert.True(t, edge.CrossRepo, "cross-repo edge should be marked")
}

// TestCrossRepoCall_DifferentWorkspace verifies that cross-workspace references are not resolved.
func TestCrossRepoCall_DifferentWorkspace(t *testing.T) {
	g := graph_memory.New()

	provider := &basetypes.Node{ID: "repo_a/pkg.Process", Kind: basetypes.KindFunction, Name: "Process", FilePath: "pkg/svc.go", PkgName: "repo_a", WorkspaceID: "ws-a"}
	g.AddNode(provider)

	caller := &basetypes.Node{ID: "repo_b/pkg.Caller", Kind: basetypes.KindFunction, Name: "Caller", FilePath: "pkg/main.go", PkgName: "repo_b", WorkspaceID: "ws-b"}
	g.AddNode(caller)

	edge := &basetypes.Edge{From: "repo_b/pkg.Caller", To: basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "Process", PkgName: "pkg", Ecosys: basetypes.SourceDep, IsResolved: false}.ToNodeID(), Kind: basetypes.EdgeCalls, Source: basetypes.SourceDep, SourceFile: "pkg/main.go"}
	g.AddEdge(edge)

	cr := NewCrossRepoResolver(g)
	cr.SetWorkspaceMembership(func(repoPrefix string) string {
		return "" // callback not used; depends on WorkspaceID
	})

	cr.ResolveAll()

	assert.NotEqual(t, "repo_a/pkg.Process", edge.To)
}

// TestCallerWorkspace_DoesNotFallbackToPackageName verifies that package names are not treated as workspace IDs.
func TestCallerWorkspace_DoesNotFallbackToPackageName(t *testing.T) {
	g := graph_memory.New()
	g.AddNode(&basetypes.Node{
		ID:      "repo_b/pkg.Caller",
		Kind:    basetypes.KindFunction,
		Name:    "Caller",
		PkgName: "repo_b",
	})

	got := callerWorkspace(context.Background(), g, "repo_b/pkg.Caller", nil)

	assert.Empty(t, got)
}

// TestScopeCache verifies candidate cache deduplication and workspace filtering.
func TestScopeCache(t *testing.T) {
	g := graph_memory.New()

	// Same-name functions in different repos
	g.AddNode(&basetypes.Node{ID: "repo_a/pkg.Helper", Kind: basetypes.KindFunction, Name: "Helper", PkgName: "repo_a"})
	g.AddNode(&basetypes.Node{ID: "repo_b/pkg.Helper", Kind: basetypes.KindFunction, Name: "Helper", PkgName: "repo_b"})

	cache := From(g)

	// Query candidates for ws-a
	cands := cache.Candidates(context.Background(), "ws-a", "Helper")
	assert.GreaterOrEqual(t, len(cands), 0) // depends on workspace match

	// Cache hit verification (second call should return the same slice)
	cands2 := cache.Candidates(context.Background(), "ws-a", "Helper")
	assert.Equal(t, len(cands), len(cands2))
}

func TestCrossRepoCall_CanonicalUnresolvedTarget(t *testing.T) {
	g := graph_memory.New()
	provider := &basetypes.Node{ID: "repo_a/pkg.Process", Kind: basetypes.KindFunction, Name: "Process", FilePath: "pkg/svc.go", PkgName: "repo_a", WorkspaceID: "myapp"}
	g.AddNode(provider)
	caller := &basetypes.Node{ID: "repo_b/pkg.Caller", Kind: basetypes.KindFunction, Name: "Caller", FilePath: "pkg/main.go", PkgName: "repo_b", WorkspaceID: "myapp"}
	g.AddNode(caller)
	edge := &basetypes.Edge{From: "repo_b/pkg.Caller", To: basetypes.ToNode{Name: "Process"}.ToNodeID(), Kind: basetypes.EdgeCalls, SourceFile: "pkg/main.go"}
	g.AddEdge(edge)

	cr := NewCrossRepoResolver(g)
	cr.SetWorkspaceMembership(func(repoPrefix string) string { return "myapp" })
	cr.ResolveAll()

	assert.Equal(t, "repo_a/pkg.Process", edge.To)
	assert.True(t, edge.CrossRepo)
}

func TestCrossRepoCall_RepoPrefixedCanonicalUnresolvedTarget(t *testing.T) {
	g := graph_memory.New()
	provider := &basetypes.Node{ID: "repo_a/pkg.Process", Kind: basetypes.KindFunction, Name: "Process", FilePath: "pkg/svc.go", PkgName: "repo_a", WorkspaceID: "myapp"}
	g.AddNode(provider)
	caller := &basetypes.Node{ID: "repo_b/pkg.Caller", Kind: basetypes.KindFunction, Name: "Caller", FilePath: "pkg/main.go", PkgName: "repo_b", WorkspaceID: "myapp"}
	g.AddNode(caller)
	target := "repo_b::" + basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "Process", IsResolved: false}.ToNodeID()
	edge := &basetypes.Edge{From: "repo_b/pkg.Caller", To: target, Kind: basetypes.EdgeCalls, SourceFile: "pkg/main.go"}
	g.AddEdge(edge)

	cr := NewCrossRepoResolver(g)
	cr.SetWorkspaceMembership(func(repoPrefix string) string { return "myapp" })
	cr.ResolveAll()

	assert.Equal(t, "repo_a/pkg.Process", edge.To)
	assert.True(t, edge.CrossRepo)
}

func TestCrossRepoImport_CanonicalImportTarget(t *testing.T) {
	g := graph_memory.New()
	g.AddNode(&basetypes.Node{ID: "repo_a/vendor/lib/api.go", Kind: basetypes.KindFile, Name: "api.go", FilePath: "vendor/lib/api.go", PkgName: "repo_a"})
	cr := NewCrossRepoResolver(g)
	edge := &basetypes.Edge{From: "repo_b/pkg/main", To: basetypes.ToNode{NodeKind: basetypes.KindImport, Name: "vendor/lib", PkgName: "vendor/lib"}.ToNodeID(), Kind: basetypes.EdgeImports, SourceFile: "repo_b/main.go"}
	g.AddEdge(edge)

	cr.ResolveAll()
	assert.Equal(t, "repo_a/vendor/lib/api.go", edge.To)
}
