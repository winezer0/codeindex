// Package resolver2 是 resolver 的重新设计版本。
//
// 设计理念：
//   - 旧 resolver 有 56 个文件堆在扁平空间，Resolver 结构体 17 个字段（God Object），
//     ResolveAll() 是 303 行的上帝方法编排 10+ 个阶段，三套互不兼容的插件接口。
//   - resolver2 通过组件化和统一接口解决这些问题：
//     1. 合并三套接口为单一的 Resolver (core.Resolver)
//     2. Resolver 瘦化为纯协调器（graph + mutex + resolver 列表）
//     3. 各功能拆分为独立子包：imports/, synth/, crossrepo/, passes/
//     4. 显式依赖注入代替全局单例
package resolver2

import (
	"sync"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/resolver2/core"
	"github.com/winezer0/codeindex/resolver2/passes"
	"github.com/winezer0/codeindex/semantic/semtypes"
	"go.uber.org/zap"
)

// Resolver 是 resolver2 的核心协调器。
//
// 与旧 resolver 的 17 字段 God Object 不同，resolver2.Resolver 仅持有：
//   - graph：图存储
//   - mu：解析互斥锁（与所有基于同一 Store 的 Resolver 共享）
//   - resolvers：按运行顺序注册的解析组件列表
//   - logger：日志器
//
// 所有具体解析逻辑（import 解析、框架合成、跨仓库等）由各子包的 Resolver 实现承担。
type Resolver struct {
	graph      graph_store.Store
	mu         *sync.Mutex
	resolvers  []core.Resolver
	logger     *zap.Logger
	lspHelper  semtypes.LSPHelper
}

// New 创建 resolver2 实例并注册所有内置解析组件。
// graph 是底层图存储，后续可通过 SetGraph 切换（影子交换场景）。
func New(g graph_store.Store) *Resolver {
	r := &Resolver{
		graph:  g,
		mu:     g.ResolveMutex(),
		logger: zap.NewNop(),
	}
	r.registerDefaults()
	return r
}

// Register 注册一个解析组件。注册的顺序即为执行顺序。
func (r *Resolver) Register(res ...core.Resolver) {
	r.resolvers = append(r.resolvers, res...)
}

// SetLogger 挂载日志器。
func (r *Resolver) SetLogger(l *zap.Logger) {
	if l == nil {
		l = zap.NewNop()
	}
	r.logger = l
}

// SetLSPHelper 注入 LSP 辅助器。
func (r *Resolver) SetLSPHelper(h semtypes.LSPHelper) {
	r.lspHelper = h
}

// SetGraph 将 Resolver 重新指向另一个 Store。
// 用于索引器的内存影子交换：Resolver 在 indexer.New 时基于磁盘 Store 构造，
// 但在 IndexCtx 期间索引器会把 graph 指针切换为内存影子。
//
// 调用时会持有 resolve 互斥锁，使得并发的 ResolveAll 无法观察到半交换状态。
func (r *Resolver) SetGraph(g graph_store.Store) {
	if g == nil {
		return
	}
	oldMu := r.mu
	if oldMu != nil {
		oldMu.Lock()
	}
	r.graph = g
	r.mu = g.ResolveMutex()
	if oldMu != nil {
		oldMu.Unlock()
	}
}

// LSPHelper 返回已注入的 LSP 辅助器（可能为 nil）。
func (r *Resolver) LSPHelper() semtypes.LSPHelper {
	return r.lspHelper
}

// Graph 返回底层图存储（供测试和调试使用）。
func (r *Resolver) Graph() graph_store.Store {
	return r.graph
}

// InferImplements 通过比较方法集检测结构化接口满足关系，并从类型向接口添加 EdgeImplements 边。
// 供 indexer 在 ResolveAll 之后单独调用。
func (r *Resolver) InferImplements() int {
	return passes.InferImplements(r.graph)
}

// InferOverrides 从类型与其父类型之间的方法名匹配物化出 EdgeOverrides 边。
// 供 indexer 在 InferImplements 之后单独调用。
func (r *Resolver) InferOverrides() int {
	return passes.InferOverrides(r.graph)
}
