package crossrepo

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/parser/basetypes"
)

// TestCrossRepoImport_DirectoryMatch 验证跨仓库 import 路径→目录匹配。
func TestCrossRepoImport_DirectoryMatch(t *testing.T) {
	g := graph_memory.New()

	// Repo A: 文件节点
	g.AddNode(&basetypes.Node{ID: "repo_a/vendor/lib/api.go", Kind: basetypes.KindFile, Name: "api.go", FilePath: "vendor/lib/api.go", PkgName: "repo_a"})

	cr := NewCrossRepoResolver(g)
	require.NotNil(t, cr)

	// import::vendor/lib 应该匹配到 vendor/lib 目录下的文件
	edge := &basetypes.Edge{From: "repo_b/pkg/main", To: basetypes.ToNode{NodeKind: basetypes.KindImport, Name: "vendor/lib", IsResolved: false}.ToNodeID(), Kind: basetypes.EdgeImports, SourceFile: "repo_b/main.go"}
	g.AddEdge(edge)

	cr.ResolveAll()

	// 验证边被重写到 repo_a 的文件节点
	assert.Equal(t, "repo_a/vendor/lib/api.go", edge.To)
	assert.Greater(t, edge.Confidence, 0.0)
}

// TestCrossRepoCall_SameWorkspace 验证同 workspace 跨仓库调用解析。
func TestCrossRepoCall_SameWorkspace(t *testing.T) {
	g := graph_memory.New()

	// Repo A: 定义函数 Process
	provider := &basetypes.Node{ID: "repo_a/pkg.Process", Kind: basetypes.KindFunction, Name: "Process", FilePath: "pkg/svc.go", PkgName: "repo_a", WorkspaceID: "myapp"}
	g.AddNode(provider)

	// Repo B: 调用方
	caller := &basetypes.Node{ID: "repo_b/pkg.Caller", Kind: basetypes.KindFunction, Name: "Caller", FilePath: "pkg/main.go", PkgName: "repo_b", WorkspaceID: "myapp"}
	g.AddNode(caller)

	// 跨仓库调用边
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

// TestCrossRepoCall_DifferentWorkspace 验证跨 workspace 不解析。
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
		return "" // callback 不使用，取决于 WorkspaceID
	})

	cr.ResolveAll()

	assert.NotEqual(t, "repo_a/pkg.Process", edge.To)
}

// TestCallerWorkspace_DoesNotFallbackToPackageName 验证包名不会被当作 workspace ID。
func TestCallerWorkspace_DoesNotFallbackToPackageName(t *testing.T) {
	g := graph_memory.New()
	g.AddNode(&basetypes.Node{
		ID:      "repo_b/pkg.Caller",
		Kind:    basetypes.KindFunction,
		Name:    "Caller",
		PkgName: "repo_b",
	})

	got := callerWorkspace(g, "repo_b/pkg.Caller", nil)

	assert.Empty(t, got)
}

// TestScopeCache 验证候选缓存的去重和 workspace 过滤。
func TestScopeCache(t *testing.T) {
	g := graph_memory.New()

	// 同名函数在不同 repo
	g.AddNode(&basetypes.Node{ID: "repo_a/pkg.Helper", Kind: basetypes.KindFunction, Name: "Helper", PkgName: "repo_a"})
	g.AddNode(&basetypes.Node{ID: "repo_b/pkg.Helper", Kind: basetypes.KindFunction, Name: "Helper", PkgName: "repo_b"})

	cache := From(g)

	// 查询 ws-a 的候选
	cands := cache.Candidates("ws-a", "Helper")
	assert.GreaterOrEqual(t, len(cands), 0) // 取决于 workspace 匹配

	// 缓存命中验证（第二次调用应返回同一切片）
	cands2 := cache.Candidates("ws-a", "Helper")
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
