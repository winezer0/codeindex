// Package passes 提供 resolver2 的后处理 pass 插件。
//
// 本文件包含从旧 resolver 迁来的函数式 pass 和共享工具函数。
// 每个 pass 是一个 core.Resolver 实现，按注册顺序在 ResolveAll 中运行。
package passes

import (
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// memberMethodNodesByType 返回 typeID → name → method-node 的映射。
// 优先使用存储层的 MemberMethodsByType 能力，回退到 EdgesByKind 遍历。
func memberMethodNodesByType(g graph_store.Store) map[string]map[string]*basetypes.Node {
	if cap, ok := g.(graph_store.MemberMethodsByType); ok {
		raw := cap.MemberMethodsByType()
		if len(raw) == 0 {
			return nil
		}
		out := make(map[string]map[string]*basetypes.Node, len(raw))
		for typeID, methods := range raw {
			set := make(map[string]*basetypes.Node, len(methods))
			for _, m := range methods {
				set[m.Name] = &basetypes.Node{
					ID:         m.MethodID,
					Kind:       basetypes.KindMethod,
					Name:       m.Name,
					FilePath:   m.FilePath,
					StartLine:  m.StartLine,
					RepoPrefix: m.RepoPrefix,
				}
			}
			out[typeID] = set
		}
		return out
	}
	out := map[string]map[string]*basetypes.Node{}
	for e := range g.EdgesByKind(basetypes.EdgeMemberOf) {
		method := g.GetNode(e.From)
		if method == nil || method.Kind != basetypes.KindMethod {
			continue
		}
		set := out[e.To]
		if set == nil {
			set = make(map[string]*basetypes.Node)
			out[e.To] = set
		}
		set[method.Name] = method
	}
	return out
}

// memberMethodsByType 返回 typeID → method-name-set 的映射。
// 优先使用存储层的 MemberMethodsByType 能力，回退到 EdgesByKind 遍历。
func memberMethodsByType(g graph_store.Store) map[string]map[string]bool {
	if cap, ok := g.(graph_store.MemberMethodsByType); ok {
		raw := cap.MemberMethodsByType()
		if len(raw) == 0 {
			return nil
		}
		out := make(map[string]map[string]bool, len(raw))
		for typeID, methods := range raw {
			set := make(map[string]bool, len(methods))
			for _, m := range methods {
				set[m.Name] = true
			}
			out[typeID] = set
		}
		return out
	}
	out := map[string]map[string]bool{}
	for e := range g.EdgesByKind(basetypes.EdgeMemberOf) {
		methodNode := g.GetNode(e.From)
		if methodNode == nil || methodNode.Kind != basetypes.KindMethod {
			continue
		}
		if out[e.To] == nil {
			out[e.To] = make(map[string]bool)
		}
		out[e.To][methodNode.Name] = true
	}
	return out
}

// structuralParentEdges 返回所有 EdgeExtends/EdgeImplements/EdgeComposes 边，
// 端点均为 KindType/KindInterface。
func structuralParentEdges(g graph_store.Store) []graph_store.StructuralParentEdgeRow {
	if cap, ok := g.(graph_store.StructuralParentEdges); ok {
		return cap.StructuralParentEdges()
	}
	parentKinds := map[basetypes.EdgeKind]bool{
		basetypes.EdgeExtends:    true,
		basetypes.EdgeImplements: true,
		basetypes.EdgeComposes:   true,
	}
	var out []graph_store.StructuralParentEdgeRow
	for _, e := range g.AllEdges() {
		if e == nil || !parentKinds[e.Kind] {
			continue
		}
		from := g.GetNode(e.From)
		to := g.GetNode(e.To)
		if from == nil || to == nil {
			continue
		}
		if from.Kind != basetypes.KindType && from.Kind != basetypes.KindInterface {
			continue
		}
		if to.Kind != basetypes.KindType && to.Kind != basetypes.KindInterface {
			continue
		}
		out = append(out, graph_store.StructuralParentEdgeRow{
			FromID:   from.ID,
			ToID:     to.ID,
			FromKind: from.Kind,
			ToKind:   to.Kind,
			Origin:   e.Origin,
		})
	}
	return out
}

// nodeReceiverType 从方法节点提取接收者类型名称。
func nodeReceiverType(n *basetypes.Node) string {
	if n.TypeName != "" {
		return n.TypeName
	}
	if n.Meta == nil {
		return ""
	}
	if rt, ok := n.Meta[basetypes.MetaReceiver].(string); ok {
		return rt
	}
	return ""
}
