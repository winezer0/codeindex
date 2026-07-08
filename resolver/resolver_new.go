package resolver

import (
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/resolver/core"
	"go.uber.org/zap"
)

// New 为给定的 Store 创建 Resolver。返回的 Resolver 与所有基于同一 Store 构建的
// Resolver 共享 store.ResolveMutex()，因此它们的 ResolveAll / ResolveFile 调用
// 在跨仓库 / temporal / external 等处理阶段之间端到端串行执行。
func New(g graph_store.Store) *Resolver {
	r := &Resolver{
		graph:    g,
		mu:       g.ResolveMutex(),
		logger:   zap.NewNop(),
		registry: core.NewRegistry(),
	}
	initBuiltinPlugins(r)
	return r
}

// RegisterEdgeResolver 注册一个边解析器插件。
func (r *Resolver) RegisterEdgeResolver(er core.EdgeResolver) {
	if r.registry != nil {
		r.registry.RegisterEdgeResolver(er)
	}
}

// RegisterPostProcessor 注册一个后处理器插件。
func (r *Resolver) RegisterPostProcessor(pp core.PostProcessor) {
	if r.registry != nil {
		r.registry.RegisterPostProcessor(pp)
	}
}
