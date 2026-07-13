// Package crossrepo 提供跨仓库边界解析：将图中未解析的边解析到跨仓库节点。
//
// 该包是旧 resolver 包中 CrossRepoResolver 相关代码的迁移版本，作为 resolver2 架构
// 中的一个组件。移除方法接收器后，所有函数通过其第一个 CrossRepoResolver 参数接收
// 操作状态。
//
// 用法（通过 closure 注册）：
//
//	cr := crossrepo.New(g)
//	resolver.Register(core.NewNamedResolver("cross-repo", func(g graph_store.Store) int {
//	    cr.SetGraph(g)
//	    return crossrepo.ResolveAll(cr).Resolved
//	}))
package crossrepo

import (
	"sync"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
	"go.uber.org/zap"
)

const unresolvedPrefix = "UNRS::"

// CrossRepoStats 记录一次跨仓库解析趟的计数。
type CrossRepoStats struct {
	Resolved       int            `json:"resolved"`
	Unresolved     int            `json:"unresolved"`
	CrossRepoEdges int            `json:"cross_repo_edges"`
	ByRepo         map[string]int `json:"by_repo"`
}

// CrossWorkspaceDepRule 命名一条从源工作区到另一个工作区的允许依赖。
type CrossWorkspaceDepRule struct {
	Workspace string
	Modules   []string
}

// CrossWorkspaceDepLookup 返回某个源工作区已声明的跨工作区依赖列表。
type CrossWorkspaceDepLookup func(sourceWorkspaceID string) []CrossWorkspaceDepRule

// NpmAliasResolver 重写匹配 npm-alias 依赖键的 JS/TS import specifier。
type NpmAliasResolver func(callerFile, specifier string) string

// WorkspaceMembership 将图文件路径映射到拥有它的包管理器工作区。
type WorkspaceMembership func(filePath string) string

// depModuleEntry 将一个 Go 模块路径与 dep:: contract 节点关联。
type depModuleEntry struct {
	modulePath string
	node       *basetypes.Node
}

// CrossRepoResolver 跨仓库边界解析未解析的边。
//
// dirIndex / lastDirIndex 是仅在某次趟期间填充的临时映射——它们让 resolveImport 能
// 按目录以 O(1) 查找候选文件节点，而无需扫描全图。映射在趟之间为 nil。
//
// mu 是与基于同一 Graph 构建的每个 Resolver 共享的全图 resolver 锁。
type CrossRepoResolver struct {
	Graph  graph_store.Store
	Logger *zap.Logger
	Mu     *sync.Mutex

	// Per-pass batched lookup cache — mirror of the fields on Resolver.
	nodeByID        map[string]*basetypes.Node
	nodesByName     map[string][]*basetypes.Node
	nodesByNameRepo map[string]map[string][]*basetypes.Node
	nodesByQualName map[string]*basetypes.Node

	// Dir indexes for O(1) import-path resolution.
	dirIndex     map[string][]*basetypes.Node
	lastDirIndex map[string][]*basetypes.Node

	// Import-reachability evidence gate indexed by caller file ID.
	reachableReposByFile map[string]map[string]struct{}

	// depModuleIndex bridges Go imports to dep::<module> contract nodes.
	depModuleIndex map[string][]depModuleEntry

	// Cross-workspace boundary policy.
	crossWorkspaceLookup CrossWorkspaceDepLookup

	// npm-alias import rewriter.
	npmAlias NpmAliasResolver

	// Package-manager workspace membership.
	workspaceMembers WorkspaceMembership
}

// New 为给定的图创建 CrossRepoResolver。
func New(g graph_store.Store) *CrossRepoResolver {
	return &CrossRepoResolver{Graph: g, Mu: g.ResolveMutex(), Logger: zap.NewNop()}
}

// SetLogger 挂载日志器，使 ResolveAll 输出趟进度。
// 传入 nil 会被替换为 no-op。
func SetLogger(cr *CrossRepoResolver, l *zap.Logger) {
	if l == nil {
		l = zap.NewNop()
	}
	cr.Logger = l
}

// SetCrossWorkspaceDepLookup 接通边界规则。
func SetCrossWorkspaceDepLookup(cr *CrossRepoResolver, lookup CrossWorkspaceDepLookup) {
	cr.crossWorkspaceLookup = lookup
}

// SetNpmAliasResolver 安装 npm-alias import 重写器。传入 nil 即卸载。
func SetNpmAliasResolver(cr *CrossRepoResolver, fn NpmAliasResolver) {
	cr.npmAlias = fn
}

// SetWorkspaceMembership 安装用于消解同名 import 冲突的包管理器工作区查找。
func SetWorkspaceMembership(cr *CrossRepoResolver, fn WorkspaceMembership) {
	cr.workspaceMembers = fn
}

// SetGraph 将 CrossRepoResolver 重新指向另一个 Store。
func SetGraph(cr *CrossRepoResolver, g graph_store.Store) {
	if g == nil {
		return
	}
	oldMu := cr.Mu
	if oldMu != nil {
		oldMu.Lock()
	}
	cr.Graph = g
	cr.Mu = g.ResolveMutex()
	if oldMu != nil {
		oldMu.Unlock()
	}
}

// callerWorkspaceID 返回边 From 侧的工作区标识。
func callerWorkspaceID(cr *CrossRepoResolver, e *basetypes.Edge) string {
	from := cr.Graph.GetNode(e.From)
	if from == nil {
		return ""
	}
	if from.WorkspaceID != "" {
		return from.WorkspaceID
	}
	return from.PkgName
}
