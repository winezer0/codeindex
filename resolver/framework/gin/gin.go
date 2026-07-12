// Package gin 提供 Gin 框架中间件链调用边解析。
package gin

import (
	"sort"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/resolver/framework"
	"github.com/winezer0/parser/basetypes"
)

const (
	// middlewareVia 标记 Gin 中间件链派发边。
	middlewareVia = "gin_middleware_chain"
	// fanoutCap 限制 dispatcher×handler 扇出，防止边集爆炸。
	fanoutCap = 512
)

// Resolver 实现 Gin 框架中间件链的调用边解析。
type Resolver struct {
	framework.BaseResolver
}

// New 创建 Gin 框架解析器。
func New() *Resolver {
	return &Resolver{
		BaseResolver: framework.NewBaseResolver("gin-middleware"),
	}
}

// Resolve 执行 Gin 中间件链解析，返回新增边数量。
func (r *Resolver) Resolve(g graph_store.Store) int {
	if g == nil {
		return 0
	}

	var dispatchers []*basetypes.Node
	nameIndex := map[string][]*basetypes.Node{}

	// 收集所有函数/方法节点和 dispatcher 标记
	for _, kind := range []basetypes.NodeKind{basetypes.KindMethod, basetypes.KindFunction} {
		for n := range g.NodesByKind(kind) {
			if n == nil {
				continue
			}
			nameIndex[n.Name] = append(nameIndex[n.Name], n)
			if n.Meta != nil {
				if d, _ := n.Meta["gin_dispatcher"].(bool); d {
					dispatchers = append(dispatchers, n)
				}
			}
		}
	}

	if len(dispatchers) == 0 {
		return 0
	}

	// 收集所有处理器名称
	handlerNames := map[string]bool{}
	for _, kind := range []basetypes.NodeKind{basetypes.KindMethod, basetypes.KindFunction} {
		for n := range g.NodesByKind(kind) {
			if n == nil || n.Meta == nil {
				continue
			}
			if _, ok := n.Meta["gin_handlers"]; ok {
				for _, name := range ginHandlerNames(n.Meta["gin_handlers"]) {
					handlerNames[name] = true
				}
			}
		}
	}
	if len(handlerNames) == 0 {
		return 0
	}

	names := make([]string, 0, len(handlerNames))
	for name := range handlerNames {
		names = append(names, name)
	}
	sort.Strings(names)
	sort.Slice(dispatchers, func(i, j int) bool { return dispatchers[i].ID < dispatchers[j].ID })

	var batch []*basetypes.Edge
	seen := map[string]bool{}

	for _, d := range dispatchers {
		for _, name := range names {
			cands := nameIndex[name]
			sort.Slice(cands, func(i, j int) bool { return cands[i].ID < cands[j].ID })
			for _, h := range cands {
				if h == nil || h.ID == d.ID {
					continue
				}
				key := d.ID + "\x00" + h.ID
				if seen[key] {
					continue
				}
				seen[key] = true
				batch = append(batch, middlewareEdge(d, h))
				if len(batch) >= fanoutCap {
					break
				}
			}
		}
	}

	for _, e := range batch {
		g.AddEdge(e)
	}
	return len(batch)
}

// ginHandlerNames 将 gin_handlers Meta 值转换为名称切片。
func ginHandlerNames(v any) []string {
	switch t := v.(type) {
	case []string:
		return t
	case []any:
		out := make([]string, 0, len(t))
		for _, e := range t {
			if s, ok := e.(string); ok && s != "" {
				out = append(out, s)
			}
		}
		return out
	}
	return nil
}

// middlewareEdge 构建一条 dispatcher→handler 的调用边。
func middlewareEdge(from, to *basetypes.Node) *basetypes.Edge {
	return &basetypes.Edge{
		From:            from.ID,
		To:              to.ID,
		Kind:            basetypes.EdgeCalls,
		SourceFile:      from.FilePath,
		Line:            from.StartLine,
		Confidence:      0.4,
		ConfidenceLabel: "INFERRED",
		Origin:          basetypes.OriginSpeculative,
		Meta: map[string]any{
			"via":         middlewareVia,
			"speculative": true,
		},
	}
}
