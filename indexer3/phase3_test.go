package indexer3

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/contracts3"
	"github.com/winezer0/parser/basetypes"
)

// TestPhase3GraphPasses_BasicMatching 验证契约配对。
func TestPhase3GraphPasses_BasicMatching(t *testing.T) {
	idx := newTestIndexer(t)

	// 添加 provider 和 consumer 契约
	idx.contractRegistry.Add(contracts3.Contract{
		ID: "http::GET::/api/users", Type: contracts3.ContractHTTP, Role: contracts3.RoleProvider, SymbolID: "provider1", FilePath: "srv.go",
	})
	idx.contractRegistry.Add(contracts3.Contract{
		ID: "http::GET::/api/users", Type: contracts3.ContractHTTP, Role: contracts3.RoleConsumer, SymbolID: "consumer1", FilePath: "cli.go",
	})

	idx.Phase3GraphPasses()

	// 验证 EdgeProvides 边已创建
	allEdges := idx.graph.AllEdges()
	found := false
	for _, e := range allEdges {
		if e.Kind == basetypes.EdgeProvides && e.From == "provider1" && e.To == "consumer1" {
			found = true
			break
		}
	}
	assert.True(t, found, "should create provider→consumer edge")
}

// TestPhase3GraphPasses_NilRegistry 验证 nil registry 不 panic。
func TestPhase3GraphPasses_NilRegistry(t *testing.T) {
	idx := newTestIndexer(t)
	idx.contractRegistry = nil

	require.NotPanics(t, func() {
		idx.Phase3GraphPasses()
	})
}

// TestPhase3GraphPasses_OrphanBinding 验证孤儿 consumer 绑定。
func TestPhase3GraphPasses_OrphanBinding(t *testing.T) {
	idx := newTestIndexer(t)

	// 只有 provider 没有 consumer ⇒ 孤儿 provider
	idx.contractRegistry.Add(contracts3.Contract{
		ID: "http::POST::/api/users", Type: contracts3.ContractHTTP, Role: contracts3.RoleProvider, SymbolID: "srv",
		Meta: map[string]any{basetypes.MetaPath: "/api/users", basetypes.MetaMethod: "POST"},
	})
	// 只有 consumer 没有 provider ⇒ 孤儿 consumer（SymbolID 为空触发绑定）
	idx.contractRegistry.Add(contracts3.Contract{
		ID: "http::POST::/api/users", Type: contracts3.ContractHTTP, Role: contracts3.RoleConsumer, SymbolID: "",
		Meta: map[string]any{basetypes.MetaPath: "/api/users", basetypes.MetaMethod: "POST"},
	})

	// 添加可被绑定的目标节点
	idx.graph.AddNode(&basetypes.Node{ID: "target_fn", Kind: basetypes.KindFunction, Name: "PostUser"})

	require.NotPanics(t, func() {
		idx.Phase3GraphPasses()
	})
}

// TestPhase3GraphPasses_SelfPairing 验证不自配对。
func TestPhase3GraphPasses_SelfPairing(t *testing.T) {
	idx := newTestIndexer(t)

	// 同一 SymbolID 的 provider 和 consumer
	idx.contractRegistry.Add(contracts3.Contract{
		ID: "http::GET::/self", Type: contracts3.ContractHTTP, Role: contracts3.RoleProvider, SymbolID: "same",
	})
	idx.contractRegistry.Add(contracts3.Contract{
		ID: "http::GET::/self", Type: contracts3.ContractHTTP, Role: contracts3.RoleConsumer, SymbolID: "same",
	})

	idx.Phase3GraphPasses()

	// 不应产生自配对边
	allEdges := idx.graph.AllEdges()
	for _, e := range allEdges {
		if e.Kind == basetypes.EdgeProvides {
			assert.NotEqual(t, e.From, e.To, "should not create self-pairing edge")
		}
	}
}

// TestPhase3GraphPasses_WrapperInlining 验证包装器内联。
func TestPhase3GraphPasses_WrapperInlining(t *testing.T) {
	idx := newTestIndexer(t)

	// 添加带路径参数的 consumer 契约
	idx.contractRegistry.Add(contracts3.Contract{
		ID: "http::GET::/api/{param}", Type: contracts3.ContractHTTP, Role: contracts3.RoleConsumer, SymbolID: "wrapper",
	})

	require.NotPanics(t, func() {
		idx.Phase3GraphPasses()
	})
}

// TestScanFilePaths 验证文件路径去重。
func TestScanFilePaths(t *testing.T) {
	idx := newTestIndexer(t)
	idx.repoPrefix = "test"

	idx.graph.AddNode(&basetypes.Node{ID: "n1", Kind: basetypes.KindFile, FilePath: "a.go", RepoPrefix: "test"})
	idx.graph.AddNode(&basetypes.Node{ID: "n2", Kind: basetypes.KindFile, FilePath: "b.go", RepoPrefix: "test"})
	idx.graph.AddNode(&basetypes.Node{ID: "n3", Kind: basetypes.KindFile, FilePath: "a.go", RepoPrefix: "test"}) // 重复

	paths := idx.scanFilePaths()
	assert.Len(t, paths, 2, "should deduplicate file paths")
}

// TestResolveDiskPath 验证路径转换。
func TestResolveDiskPath(t *testing.T) {
	idx := newTestIndexer(t)

	// 有 rootPath：使用 filepath.Join 生成跨平台期望路径
	idx.rootPath = filepath.FromSlash("/repos/myapp")
	expected := filepath.Join(idx.rootPath, "internal/auth.go")
	assert.Equal(t, expected, idx.resolveDiskPath("internal/auth.go"))

	// 验证转换后的路径可被 os.Stat 解析（存在性检验由调用方负责，这里仅验证格式）
	assert.Contains(t, idx.resolveDiskPath("internal/auth.go"), "internal")
	assert.Contains(t, idx.resolveDiskPath("internal/auth.go"), "auth.go")

	// 无 rootPath
	idx.rootPath = ""
	assert.Equal(t, "internal/auth.go", idx.resolveDiskPath("internal/auth.go"))
}
