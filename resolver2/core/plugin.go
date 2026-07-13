// Package core 提供 resolver2 的统一插件接口和共享类型。
//
// 设计目标：将旧 resolver 中存在的三套冗余接口
// (core.EdgeResolver / framework.Resolver / FrameworkSynthesizer)
// 统一为单一的 Resolver 接口，通过组件化组织消除 God Object。
package core

import (
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// Resolver 是 resolver2 中所有可插拔解析组件的统一接口。
//
// 旧 resolver 中存在三种语义相同但互不兼容的接口：
//   - core.EdgeResolver (per-edge 低阶解析)
//   - framework.Resolver (whole-graph 框架解析)
//   - FrameworkSynthesizer (whole-graph 合成器)
// 现在统一为 Resolver，通过 Name() 区分身份，Run() 执行解析。
type Resolver interface {
	// Name 返回解析组件的唯一标识（用于日志、去重、报告）。
	Name() string

	// Run 执行解析/增强，返回本次运行产生/修改的边数量。
	// g 是图存储，用于读写节点和边。
	Run(g graph_store.Store) int
}

// ResolverFunc 允许用匿名函数实现 Resolver 接口，
// 避免仅为注册一个小逻辑而定义完整结构体。
type ResolverFunc func(g graph_store.Store) int

func (f ResolverFunc) Run(g graph_store.Store) int { return f(g) }

// Name 返回 ResolverFunc 的默认名称。
// 需要自定义名称时请使用 NamedResolver 包装。
func (f ResolverFunc) Name() string {
	return "resolver-func"
}

// NamedResolver 为 ResolverFunc 提供自定义名称。
type NamedResolver struct {
	ResolverFunc
	name string
}

// NewNamedResolver 创建带名称的 ResolverFunc 包装。
func NewNamedResolver(name string, fn ResolverFunc) *NamedResolver {
	return &NamedResolver{ResolverFunc: fn, name: name}
}

// Name 返回自定义名称。
func (r *NamedResolver) Name() string { return r.name }

// LSPHelper 委托 LSP 服务进行精确符号解析。
type LSPHelper interface {
	SupportsPath(relPath string) bool
	Definition(relPath string, oneBasedLine int, name string) (defRelPath string, defOneBasedLine int, ok bool)
}

// ResolveContext 携带单次解析会话的上下文信息。
type ResolveContext struct {
	ReindexJobs []ReindexJob
	Stats       *ResolveStats
}

// ReindexJob 捕获单条边的解析结果变更。
type ReindexJob struct {
	Edge       *basetypes.Edge
	OldTo      string
	NewTo      string
	Kind       basetypes.EdgeKind
	CrossRepo  bool
	Confidence float64
	Origin     string
	Meta       map[string]any
}

// ResolveStats 记录一次解析会话的统计信息。
type ResolveStats struct {
	Resolved   int `json:"resolved"`
	Unresolved int `json:"unresolved"`
	External   int `json:"external"`
}
