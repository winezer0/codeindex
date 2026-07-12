// Package framework 提供框架级调用边解析器的插件接口。
//
// 每个框架解析器实现 Resolver 接口，在主任务解析完成后运行，
// 通过框架特定的语义（中间件链、路由注册、事件分发等）补充调用边。
package framework

import (
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// Resolver 定义框架解析器的统一接口。
// 每个框架解析器在主任务解析完成后运行，通过框架特定的语义补充调用边。
type Resolver interface {
	// Name 返回框架解析器的唯一标识（用于日志和去重）。
	Name() string

	// Resolve 执行框架解析，返回新增/修改的边数量。
	// g 是图存储，用于读写节点和边。
	Resolve(g graph_store.Store) int
}

// BaseResolver 提供框架解析器的公共工具方法。
type BaseResolver struct {
	name string
}

// NewBaseResolver 创建 BaseResolver。
func NewBaseResolver(name string) BaseResolver {
	return BaseResolver{name: name}
}

// Name 返回框架解析器的唯一标识。
func (br BaseResolver) Name() string {
	return br.name
}

// AddEdgeIfNotExists 在边不存在时添加边（基于 From+To+Kind 去重）。
// 边使用统一的 ToNode 编码格式。
func AddEdgeIfNotExists(g graph_store.Store, from, to string, kind basetypes.EdgeKind, source basetypes.EdgeKind, line int, meta map[string]any) bool {
	if from == "" || to == "" {
		return false
	}
	// 检查是否已存在
	for _, e := range g.GetOutEdges(from) {
		if e.To == to && e.Kind == kind {
			return false
		}
	}
	g.AddEdge(&basetypes.Edge{
		From:       from,
		To:         to,
		Kind:       kind,
		Line:       line,
		Confidence: 0.9,
		ConfidenceLabel: "EXTRACTED",
		Origin:     basetypes.OriginASTResolved,
		Meta:       meta,
	})
	return true
}

// FindNodesByName 按名称查找节点。
func FindNodesByName(g graph_store.Store, name string) []*basetypes.Node {
	var result []*basetypes.Node
	for _, n := range g.AllNodes() {
		if n != nil && n.Name == name {
			result = append(result, n)
		}
	}
	return result
}

// FindNodesByKinds 按多个类型查找节点。
func FindNodesByKinds(g graph_store.Store, kinds ...basetypes.NodeKind) []*basetypes.Node {
	var result []*basetypes.Node
	seen := make(map[string]struct{})
	for _, kind := range kinds {
		for n := range g.NodesByKind(kind) {
			if n != nil {
				if _, dup := seen[n.ID]; !dup {
					seen[n.ID] = struct{}{}
					result = append(result, n)
				}
			}
		}
	}
	return result
}
