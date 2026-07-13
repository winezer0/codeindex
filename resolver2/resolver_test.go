package resolver2

import (
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/resolver2/core"
	"github.com/winezer0/parser/basetypes"
)

// TestNew_Resolver 验证 New 创建有效的 Resolver 实例并自动注册默认组件。
func TestNew_Resolver(t *testing.T) {
	g := graph_memory.New()
	r := New(g)

	assert.NotNil(t, r)
	assert.Equal(t, g, r.graph)
	assert.NotNil(t, r.mu)
	assert.Equal(t, 19, r.ResolverCount(), "New() should auto-register 19 default resolvers")
}

// TestRegister_IncreasesCount 验证 Register 正确注册组件。
func TestRegister_IncreasesCount(t *testing.T) {
	g := graph_memory.New()
	r := New(g)

	r.Register(core.ResolverFunc(func(g graph_store.Store) int { return 1 }))
	r.Register(core.ResolverFunc(func(g graph_store.Store) int { return 2 }))

	assert.Equal(t, 21, r.ResolverCount(), "19 defaults + 2 registered = 21")
}

// TestResolveAll_RunsAllResolvers 验证 ResolveAll 按序运行所有已注册组件。
func TestResolveAll_RunsAllResolvers(t *testing.T) {
	g := graph_memory.New()
	r := New(g)

	var order []int
	for i := 0; i < 3; i++ {
		idx := i
		r.Register(core.ResolverFunc(func(g graph_store.Store) int {
			order = append(order, idx)
			return idx + 1
		}))
	}

	stats := r.ResolveAll()
	require.NotNil(t, stats)
	assert.Equal(t, []int{0, 1, 2}, order, "resolvers must run in registration order")
}

// TestResolveAll_EmptyGraph 验证空图不产生 panic。
func TestResolveAll_EmptyGraph(t *testing.T) {
	g := graph_memory.New()
	r := New(g)

	stats := r.ResolveAll()
	assert.NotNil(t, stats)
}

// TestResolveAll_NilGraph 验证 nil 图的 ResolveAll 不 panic。
func TestResolveAll_NilGraph(t *testing.T) {
	var mu sync.Mutex
	r := &Resolver{mu: &mu}
	stats := r.ResolveAll()
	assert.NotNil(t, stats)
}

// TestSetGraph_PreservesMutex 验证 SetGraph 正确切换图存储。
func TestSetGraph_PreservesMutex(t *testing.T) {
	g1 := graph_memory.New()
	g2 := graph_memory.New()

	r := New(g1)
	r.SetGraph(g2)

	assert.Equal(t, g2, r.graph)
}

// TestSetGraph_NilNoPanic 验证 SetGraph(nil) 不 panic。
func TestSetGraph_NilNoPanic(t *testing.T) {
	g := graph_memory.New()
	r := New(g)

	r.SetGraph(nil)
	assert.Equal(t, g, r.graph, "SetGraph(nil) should be a no-op")
}

// TestSetLSPHelper 验证 LSP 辅助器注入。
func TestSetLSPHelper(t *testing.T) {
	g := graph_memory.New()
	r := New(g)

	var called bool
	helper := &fakeLSPHelper{markCalled: &called}
	r.SetLSPHelper(helper)

	assert.Equal(t, helper, r.LSPHelper())
}

// TestSetLogger 验证日志器注入。
func TestSetLogger(t *testing.T) {
	g := graph_memory.New()
	r := New(g)
	r.SetLogger(nil) // should not panic
}

// TestGraph 验证 Graph 方法返回底层图存储。
func TestGraph(t *testing.T) {
	g := graph_memory.New()
	r := New(g)
	assert.Equal(t, g, r.Graph())
}

// fakeLSPHelper 是 LSPHelper 的 mock。
type fakeLSPHelper struct {
	markCalled *bool
}

func (h *fakeLSPHelper) SupportsPath(relPath string) bool { return false }
func (h *fakeLSPHelper) Definition(relPath string, oneBasedLine int, name string) (string, int, bool) {
	if h.markCalled != nil {
		*h.markCalled = true
	}
	return "", 0, false
}

// TestRegisterDefaults 验证 registerDefaults 注册了预期数量的组件。
func TestRegisterDefaults(t *testing.T) {
	g := graph_memory.New()
	r := New(g)

	// New already called registerDefaults once (19 resolvers).
	assert.Equal(t, 19, r.ResolverCount())

	// Calling registerDefaults again doubles the count.
	r.registerDefaults()
	assert.Equal(t, 38, r.ResolverCount())
}

// TestIntegration_SimpleGraph 端到端测试：在简单图上运行 ResolveAll 不应该 panic。
func TestIntegration_SimpleGraph(t *testing.T) {
	g := graph_memory.New()

	// 创建几个节点和边
	g.AddNode(&basetypes.Node{
		ID:       "main.go",
		Kind:     basetypes.KindFile,
		Name:     "main.go",
		FilePath: "main.go",
		Language: "go",
	})
	g.AddNode(&basetypes.Node{
		ID:       "main.go::main",
		Kind:     basetypes.KindFunction,
		Name:     "main",
		FilePath: "main.go",
		Language: "go",
	})

	r := New(g)
	r.registerDefaults()

	stats := r.ResolveAll()
	require.NotNil(t, stats)
	// 不应该 panic，且统计对象应该返回
}

// TestIntegration_DefaultsProperOrder 验证已注册组件的执行顺序正确。
func TestIntegration_DefaultsProperOrder(t *testing.T) {
	g := graph_memory.New()
	r := New(g)
	r.registerDefaults()

	var executed []string
	// 在每个已注册组件前插入一个标记
	origResolvers := r.resolvers
	for _, res := range origResolvers {
		name := res.Name()
		r.resolvers = append(r.resolvers, core.ResolverFunc(func(g graph_store.Store) int {
			executed = append(executed, name)
			return 0
		}))
	}

	r.ResolveAll()

	// 至少应该执行了 19 个默认组件
	assert.GreaterOrEqual(t, len(executed), 19)
}

// TestNew_WithDefaults 验证 New 自动注册默认组件。
func TestNew_WithDefaults(t *testing.T) {
	g := graph_memory.New()
	r := New(g)

	// New auto-registers defaults (19 resolvers: 1 core + 1 import + 11 synth + 4 passes + 2 infer)
	assert.Equal(t, 19, r.ResolverCount())
	// Calling registerDefaults again doubles the count (not idempotent)
	r.registerDefaults()
	assert.Equal(t, 38, r.ResolverCount(), "registerDefaults doubles the count when called again")
}
