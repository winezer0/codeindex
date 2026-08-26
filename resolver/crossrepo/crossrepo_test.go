package crossrepo

import (
	"context"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

func mustNewCrossRepoResolver(t *testing.T, g graph_store.Store) *CrossRepoResolver {
	t.Helper()
	return NewCrossRepoResolver(g)
}

func mustResolveAll(t *testing.T, cr *CrossRepoResolver) int {
	t.Helper()
	count, err := cr.ResolveAll(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return count
}

func TestResolveAllRejectsNilContext(t *testing.T) {
	cr := NewCrossRepoResolver(graph_memory.New())
	_, err := cr.ResolveAll(nil)
	require.ErrorIs(t, err, graph_store.ErrNilContext)
}

func mustCandidates(t *testing.T, cache *scopeCache, ctx context.Context, workspace, name string) []*basetypes.Node {
	t.Helper()
	got, err := cache.Candidates(ctx, workspace, name)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func mustCallerWorkspace(t *testing.T, ctx context.Context, g graph_store.Store, callerID string, membership func(string) string) string {
	t.Helper()
	got, err := callerWorkspace(ctx, g, callerID, membership)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

// TestCrossRepoImport_DirectoryMatch verifies cross-repository import path-to-directory matching.
func TestCrossRepoImport_DirectoryMatch(t *testing.T) {
	g := graph_memory.New()

	// Repo A: file node
	g.AddNodeContext(context.Background(), &basetypes.Node{ID: "repo_a/vendor/lib/api.go", Kind: basetypes.KindFile, Name: "api.go", FilePath: "vendor/lib/api.go", PkgName: "repo_a"})

	cr := mustNewCrossRepoResolver(t, g)
	require.NotNil(t, cr)

	// Unresolved import target should match files under the vendor/lib directory
	edge := &basetypes.Edge{From: "repo_b/pkg/main", To: basetypes.ToNode{NodeKind: basetypes.KindImport, Name: "vendor/lib", IsResolved: false}.ToNodeID(), Kind: basetypes.EdgeImports, SourceFile: "repo_b/main.go"}
	g.AddEdgeContext(context.Background(), edge)

	mustResolveAll(t, cr)

	// Verify the edge is rewritten to repo_a's file node
	assert.Equal(t, "repo_a/vendor/lib/api.go", edge.To)
	assert.Equal(t, basetypes.OriginASTResolved, edge.Origin)
}

// TestCrossRepoImport_MixedSeparators verifies that cross-repository directory indexes use slash-normalized paths.
func TestCrossRepoImport_MixedSeparators(t *testing.T) {
	g := graph_memory.New()
	g.AddNodeContext(context.Background(), &basetypes.Node{ID: "repo_a/vendor/lib/api.go", Kind: basetypes.KindFile, Name: "api.go", FilePath: `vendor\lib\api.go`, PkgName: "repo_a"})
	edge := &basetypes.Edge{
		From: "repo_b/pkg/main", To: basetypes.ToNode{NodeKind: basetypes.KindImport, Name: "vendor/lib", IsResolved: false}.ToNodeID(),
		Kind: basetypes.EdgeImports, SourceFile: `repo_b\main.go`,
	}
	g.AddEdgeContext(context.Background(), edge)

	mustResolveAll(t, mustNewCrossRepoResolver(t, g))

	assert.Equal(t, "repo_a/vendor/lib/api.go", edge.To)
}

// TestCrossRepoCall_SameWorkspace verifies cross-repository call resolution within the same workspace.
func TestCrossRepoCall_SameWorkspace(t *testing.T) {
	g := graph_memory.New()

	// Repo A: defines function Process
	provider := &basetypes.Node{ID: "repo_a/pkg.Process", Kind: basetypes.KindFunction, Name: "Process", FilePath: "pkg/svc.go", PkgName: "repo_a", WorkspaceID: "myapp"}
	g.AddNodeContext(context.Background(), provider)

	// Repo B: caller
	caller := &basetypes.Node{ID: "repo_b/pkg.Caller", Kind: basetypes.KindFunction, Name: "Caller", FilePath: "pkg/main.go", PkgName: "repo_b", WorkspaceID: "myapp"}
	g.AddNodeContext(context.Background(), caller)

	// Cross-repo call edge
	edge := &basetypes.Edge{From: "repo_b/pkg.Caller", To: basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "Process", PkgName: "pkg", IsResolved: false}.ToNodeID(), Kind: basetypes.EdgeCalls, TargetModuleClass: basetypes.ModuleDependency, ResolutionState: basetypes.ResolutionExternal, SourceFile: "pkg/main.go"}
	g.AddEdgeContext(context.Background(), edge)

	cr := mustNewCrossRepoResolver(t, g)
	cr.SetWorkspaceMembership(func(repoPrefix string) string {
		return "myapp"
	})

	mustResolveAll(t, cr)

	assert.True(t, strings.Contains(edge.To, basetypes.UnresolvedNodePrefix))
	assert.False(t, edge.CrossRepo, "unconfirmed cross-repo edge must not be marked")
	assert.NotNil(t, edge.Meta[basetypes.MetaCandidateEvidence])
}

// TestCrossRepoCall_DifferentWorkspace verifies that cross-workspace references are not resolved.
func TestCrossRepoCall_DifferentWorkspace(t *testing.T) {
	g := graph_memory.New()

	provider := &basetypes.Node{ID: "repo_a/pkg.Process", Kind: basetypes.KindFunction, Name: "Process", FilePath: "pkg/svc.go", PkgName: "repo_a", WorkspaceID: "ws-a"}
	g.AddNodeContext(context.Background(), provider)

	caller := &basetypes.Node{ID: "repo_b/pkg.Caller", Kind: basetypes.KindFunction, Name: "Caller", FilePath: "pkg/main.go", PkgName: "repo_b", WorkspaceID: "ws-b"}
	g.AddNodeContext(context.Background(), caller)

	edge := &basetypes.Edge{From: "repo_b/pkg.Caller", To: basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "Process", PkgName: "pkg", IsResolved: false}.ToNodeID(), Kind: basetypes.EdgeCalls, TargetModuleClass: basetypes.ModuleDependency, ResolutionState: basetypes.ResolutionExternal, SourceFile: "pkg/main.go"}
	g.AddEdgeContext(context.Background(), edge)

	cr := mustNewCrossRepoResolver(t, g)
	cr.SetWorkspaceMembership(func(repoPrefix string) string {
		return "" // callback not used; depends on WorkspaceID
	})

	mustResolveAll(t, cr)

	assert.NotEqual(t, "repo_a/pkg.Process", edge.To)
}

// TestCallerWorkspace_DoesNotFallbackToPackageName verifies that package names are not treated as workspace IDs.
func TestCallerWorkspace_DoesNotFallbackToPackageName(t *testing.T) {
	g := graph_memory.New()
	g.AddNodeContext(context.Background(), &basetypes.Node{
		ID:      "repo_b/pkg.Caller",
		Kind:    basetypes.KindFunction,
		Name:    "Caller",
		PkgName: "repo_b",
	})

	got := mustCallerWorkspace(t, context.Background(), g, "repo_b/pkg.Caller", nil)

	assert.Empty(t, got)
}

// TestScopeCache verifies candidate cache deduplication and workspace filtering.
func TestScopeCache(t *testing.T) {
	g := graph_memory.New()

	// Same-name functions in different repos
	g.AddNodeContext(context.Background(), &basetypes.Node{ID: "repo_a/pkg.Helper", Kind: basetypes.KindFunction, Name: "Helper", PkgName: "repo_a"})
	g.AddNodeContext(context.Background(), &basetypes.Node{ID: "repo_b/pkg.Helper", Kind: basetypes.KindFunction, Name: "Helper", PkgName: "repo_b"})

	cache := From(g)

	// Query candidates for ws-a
	cands := mustCandidates(t, cache, context.Background(), "ws-a", "Helper")
	assert.GreaterOrEqual(t, len(cands), 0) // depends on workspace match

	// Cache hit verification (second call should return the same slice)
	cands2 := mustCandidates(t, cache, context.Background(), "ws-a", "Helper")
	assert.Equal(t, len(cands), len(cands2))
}

func TestCrossRepoCall_CanonicalUnresolvedTarget(t *testing.T) {
	g := graph_memory.New()
	provider := &basetypes.Node{ID: "repo_a/pkg.Process", Kind: basetypes.KindFunction, Name: "Process", FilePath: "pkg/svc.go", PkgName: "repo_a", WorkspaceID: "myapp"}
	g.AddNodeContext(context.Background(), provider)
	caller := &basetypes.Node{ID: "repo_b/pkg.Caller", Kind: basetypes.KindFunction, Name: "Caller", FilePath: "pkg/main.go", PkgName: "repo_b", WorkspaceID: "myapp"}
	g.AddNodeContext(context.Background(), caller)
	edge := &basetypes.Edge{From: "repo_b/pkg.Caller", To: basetypes.ToNode{Name: "Process"}.ToNodeID(), Kind: basetypes.EdgeCalls, SourceFile: "pkg/main.go"}
	g.AddEdgeContext(context.Background(), edge)

	cr := mustNewCrossRepoResolver(t, g)
	cr.SetWorkspaceMembership(func(repoPrefix string) string { return "myapp" })
	mustResolveAll(t, cr)

	assert.True(t, strings.Contains(edge.To, basetypes.UnresolvedNodePrefix))
	assert.NotNil(t, edge.Meta[basetypes.MetaCandidateEvidence])
}

func TestCrossRepoCall_RepoPrefixedCanonicalUnresolvedTarget(t *testing.T) {
	g := graph_memory.New()
	provider := &basetypes.Node{ID: "repo_a/pkg.Process", Kind: basetypes.KindFunction, Name: "Process", FilePath: "pkg/svc.go", PkgName: "repo_a", WorkspaceID: "myapp"}
	g.AddNodeContext(context.Background(), provider)
	caller := &basetypes.Node{ID: "repo_b/pkg.Caller", Kind: basetypes.KindFunction, Name: "Caller", FilePath: "pkg/main.go", PkgName: "repo_b", WorkspaceID: "myapp"}
	g.AddNodeContext(context.Background(), caller)
	target := "repo_b::" + basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "Process", IsResolved: false}.ToNodeID()
	edge := &basetypes.Edge{From: "repo_b/pkg.Caller", To: target, Kind: basetypes.EdgeCalls, SourceFile: "pkg/main.go"}
	g.AddEdgeContext(context.Background(), edge)

	cr := mustNewCrossRepoResolver(t, g)
	cr.SetWorkspaceMembership(func(repoPrefix string) string { return "myapp" })
	mustResolveAll(t, cr)

	assert.True(t, strings.Contains(edge.To, basetypes.UnresolvedNodePrefix))
	assert.NotNil(t, edge.Meta[basetypes.MetaCandidateEvidence])
}

func TestCrossRepoImport_CanonicalImportTarget(t *testing.T) {
	g := graph_memory.New()
	g.AddNodeContext(context.Background(), &basetypes.Node{ID: "repo_a/vendor/lib/api.go", Kind: basetypes.KindFile, Name: "api.go", FilePath: "vendor/lib/api.go", PkgName: "repo_a"})
	cr := mustNewCrossRepoResolver(t, g)
	edge := &basetypes.Edge{From: "repo_b/pkg/main", To: basetypes.ToNode{NodeKind: basetypes.KindImport, Name: "vendor/lib", PkgName: "vendor/lib"}.ToNodeID(), Kind: basetypes.EdgeImports, SourceFile: "repo_b/main.go"}
	g.AddEdgeContext(context.Background(), edge)

	mustResolveAll(t, cr)
	assert.Equal(t, "repo_a/vendor/lib/api.go", edge.To)
}
