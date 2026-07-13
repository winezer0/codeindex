package passes

import (
	"strings"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/graph/repoutils"
	"github.com/winezer0/codeindex/resolver2/core"
	"github.com/winezer0/parser/basetypes"
)

// scopeNode 是 bindBareNameScopeRefs 构建的按 owner 索引的 per-binding 负载。
// 保留为命名结构体，使各 bind 辅助函数能共享相同签名。
type scopeNode struct {
	id        string
	name      string
	startLine int
	kind      basetypes.NodeKind
}

// NewBareNameBindResolver 创建 bare-name scope bind 解析组件。
// 返回的 core.Resolver 将 EdgeReads/EdgeReferences/EdgeArgOf/EdgeValueFlow
// 中指向 UNRS::<bareName> 的边重写到所在函数作用域内匹配的 KindLocal/KindParam 节点。
func NewBareNameBindResolver() core.Resolver {
	return core.NewNamedResolver("bind-bare-name-scope-refs", BindBareNameScopeRefs)
}

// BindBareNameScopeRefs 将 UNRS::<bareName> 边重写到所在函数作用域内
// 声明的 KindLocal 或 KindParam 节点。
//
// 两条优先规则决定多个候选匹配时的选择：
//  1. KindLocal 优先于 KindParam — Go 遮蔽语义，与参数同名的局部变量
//     从声明行开始覆盖参数。
//  2. 在 KindLocal 候选中，引用行之前最新声明的那个获胜（标准
//     "last shadow in scope" 规则）。
//
// 无法分解到单一胜者的模糊情况（如两个 local 在同一 StartLine 同名，
// 或引用行之前没有候选）将保持边不变，以便下游 unresolved audit 仍能发现。
//
// 目前作用域绑定仅支持 Go — TypeScript/Python 尚未物化 locals，
// 因此它们的未解析 bare-name 边没有可绑定的候选，对该语言退化为 no-op。
//
// 返回本次运行改写成功的边数量。
func BindBareNameScopeRefs(g graph_store.Store) int {
	// 按 enclosing-function ID 索引所有 KindLocal / KindParam。
	// 一次构建完成，使得每条边的绑定是 O(匹配名) 遍历而非全图 FindNodesByName。
	owned := map[string][]scopeNode{}
	for n := range g.NodesByKind(basetypes.KindLocal) {
		owner := enclosingFunctionForBinding(n.ID, g)
		if owner == "" {
			continue
		}
		owned[owner] = append(owned[owner], scopeNode{
			id: n.ID, name: n.Name, startLine: n.StartLine, kind: basetypes.KindLocal,
		})
	}
	for n := range g.NodesByKind(basetypes.KindParam) {
		owner := enclosingFunctionForBinding(n.ID, g)
		if owner == "" {
			continue
		}
		owned[owner] = append(owned[owner], scopeNode{
			id: n.ID, name: n.Name, startLine: n.StartLine, kind: basetypes.KindParam,
		})
	}
	if len(owned) == 0 {
		return 0
	}

	var batch []graph_store.EdgeReindex
	for e := range g.EdgesByKind(basetypes.EdgeReads) {
		if rewrote := tryBindBareName(e, owned, g); rewrote != "" {
			batch = append(batch, graph_store.EdgeReindex{Edge: e, OldTo: rewrote})
		}
	}
	for e := range g.EdgesByKind(basetypes.EdgeReferences) {
		if rewrote := tryBindBareName(e, owned, g); rewrote != "" {
			batch = append(batch, graph_store.EdgeReindex{Edge: e, OldTo: rewrote})
		}
	}
	for e := range g.EdgesByKind(basetypes.EdgeArgOf) {
		if rewrote := tryBindBareName(e, owned, g); rewrote != "" {
			batch = append(batch, graph_store.EdgeReindex{Edge: e, OldTo: rewrote})
		}
	}
	for e := range g.EdgesByKind(basetypes.EdgeValueFlow) {
		if rewrote := tryBindBareName(e, owned, g); rewrote != "" {
			batch = append(batch, graph_store.EdgeReindex{Edge: e, OldTo: rewrote})
		}
	}
	if len(batch) > 0 {
		g.ReindexEdges(batch)
	}
	return len(batch)
}

// tryBindBareName 尝试将 e.To 从 UNRS::<name> 重写到匹配的作用域内
// KindLocal/KindParam ID。发生重写时返回原始 To 值（调用方批量提交给 ReindexEdges），
// 边未修改时返回 ""。
func tryBindBareName(e *basetypes.Edge, owned map[string][]scopeNode, g graph_store.Reader) string {
	if e == nil || !repoutils.IsUnresolvedTarget(e.To) {
		return ""
	}
	name := repoutils.UnresolvedName(e.To)
	if name == "" || strings.ContainsAny(name, ".*:") {
		// 非裸标识符 — 留给其他 pass（限定名、*.method 等）。
		return ""
	}
	ownerID := enclosingFunctionForBinding(e.From, g)
	if ownerID == "" {
		return ""
	}
	candidates := owned[ownerID]
	if len(candidates) == 0 {
		return ""
	}
	chosen := pickInScopeBinding(candidates, name, e.Line)
	if chosen == "" || chosen == e.To {
		return ""
	}
	oldTo := e.To
	e.To = chosen
	return oldTo
}

// pickInScopeBinding 实现优先规则：
//   - 优先选 KindLocal over KindParam（Go 遮蔽语义），
//   - 在 KindLocal 候选中选 latest StartLine 且 StartLine <= refLine 的，
//   - 多个候选匹配到相同 max StartLine 时返回 ""（模糊 — 保持边未解析以便 audit 发现）。
//
// owned 是 per-owner 的 scope-node 切片；name 是边目标中的裸标识符；
// refLine 是边的行号（引用位置）。返回选中的 ID，无明确胜者时返回 ""。
func pickInScopeBinding(owned []scopeNode, name string, refLine int) string {
	var bestLocal struct {
		id   string
		line int
		dups int
	}
	var paramID string
	for _, c := range owned {
		if c.name != name {
			continue
		}
		if c.kind == basetypes.KindLocal {
			if refLine > 0 && c.startLine > refLine {
				// 在引用之后声明 — 此处不能绑定。
				continue
			}
			switch {
			case c.startLine > bestLocal.line:
				bestLocal.id = c.id
				bestLocal.line = c.startLine
				bestLocal.dups = 0
			case c.startLine == bestLocal.line && c.id != bestLocal.id:
				bestLocal.dups++
			}
		} else if c.kind == basetypes.KindParam {
			if paramID != "" && paramID != c.id {
				// 同一函数中两个参数同名不应发生，防御性弃权。
				paramID = ""
			} else {
				paramID = c.id
			}
		}
	}
	if bestLocal.id != "" && bestLocal.dups == 0 {
		return bestLocal.id
	}
	return paramID
}

// enclosingFunctionForBinding 通过查找 EdgeMemberOf 或 EdgeParamOf 出边
// 来寻找 param/local/closure/generic-param 节点的所属 function/method ID。
// 如果没有找到 owner 边，返回 id 原值 — 此时调用方可能本身已经是 function/method 节点。
func enclosingFunctionForBinding(id string, g graph_store.Reader) string {
	for _, e := range g.GetOutEdges(id) {
		if e.Kind == basetypes.EdgeMemberOf || e.Kind == basetypes.EdgeParamOf {
			return e.To
		}
	}
	return id
}
