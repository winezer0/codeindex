package core

import (
	"github.com/winezer0/codeindex/parser/basetypes"
)

// EdgeResolver 定义了特定边解析器的接口。
type EdgeResolver interface {
	Name() string
	Match(edge *basetypes.Edge, target string) bool
	Resolve(ctx *ResolveContext, edge *basetypes.Edge, target string) (resolvedTo string, confidence float64, err error)
}

// PostProcessor 定义了后处理阶段的接口。
type PostProcessor interface {
	Name() string
	Process(ctx *ResolveContext) error
}

// Registry 是插件注册表，管理所有 EdgeResolver 和 PostProcessor。
type Registry struct {
	edgeResolvers  []EdgeResolver
	postProcessors []PostProcessor
}

// NewRegistry 创建并返回一个空的插件注册表。
func NewRegistry() *Registry {
	return &Registry{}
}

// RegisterEdgeResolver 向注册表中追加一个边解析器插件。
func (r *Registry) RegisterEdgeResolver(er EdgeResolver) {
	r.edgeResolvers = append(r.edgeResolvers, er)
}

// RegisterPostProcessor 向注册表中追加一个后处理器插件。
func (r *Registry) RegisterPostProcessor(pp PostProcessor) {
	r.postProcessors = append(r.postProcessors, pp)
}

// EdgeResolvers 返回已注册的全部边解析器插件。
func (r *Registry) EdgeResolvers() []EdgeResolver {
	return r.edgeResolvers
}

// PostProcessors 返回已注册的全部后处理器插件。
func (r *Registry) PostProcessors() []PostProcessor {
	return r.postProcessors
}

// ResolveContext 携带当前解析会话的上下文信息。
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

// LSPHelper 用于委托 LSP 服务进行精确的符号解析。
type LSPHelper interface {
	SupportsPath(relPath string) bool
	Definition(relPath string, oneBasedLine int, name string) (defRelPath string, defOneBasedLine int, ok bool)
}

// NpmAliasResolver 重写 JS/TS 导入规约中的 npm 别名。
type NpmAliasResolver func(callerFile, specifier string) string

// WorkspaceMembership 将文件路径映射到其所属的包管理器工作区。
type WorkspaceMembership func(filePath string) string
