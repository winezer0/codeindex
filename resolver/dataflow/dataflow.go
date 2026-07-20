// Package dataflow 提供 resolver 阶段的数据流边重写 pass。
package dataflow

import (
	"strings"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// MaterializeParams 在常规调用解析器 pass 之后运行，
// 将 EdgeArgOf 和 EdgeReturnsTo 边携带的占位符目标提升到具体的图 ID。
//
// Go 数据流提取器（见 internal/parser/languages/go_dataflow.go）发出这些边时，
// 引用被调用方的一侧带有 `UNRS::` 文本——与调用解析器已知的提升形式完全相同。
// Resolver.ResolveAll 运行后，每个占位符侧都被重写为真实的函数/方法节点 ID；
// 此 pass 然后：
//
//  1. EdgeArgOf — 将现已解析的 To（函数/方法节点）与其传入的 EdgeParamOf 边连接，
//     找到记录位置（Meta[basetypes.MetaArgPosition]）处的参数节点，并将边的目标重写为参数节点 ID。
//     当没有匹配的参数存在时（可变参数位置超过声明数量、外部被调用方的签名不匹配等），
//     边保持指向函数节点——仍然是一个有用的数据流跳转。
//
//  2. EdgeReturnsTo — 将占位符 From（当前为封闭调用方的函数 ID）与来自同一调用方同一行的
//     已解析 EdgeCalls 边连接，并将 From 重写为已解析的被调用方。当找不到匹配的调用边时
//     回退到保留占位符（罕见；通常意味着调用解析器也拒绝提升该调用边）。
//
// 两条重写路径都使用 graph.RemoveEdge + graph.AddEdge，
// 使分片存储桶/倒排索引与新的（From, To, Kind, Line）元组保持一致。
// 元数据不再与其状态匹配的边会被剥离数据流标记，这样再次运行此 pass 变成无操作。
func MaterializeParams(g graph_store.Store) {
	if g == nil {
		return
	}
	// Collect rewrites first to avoid modifying the graph during EdgesByKind iteration.
	var argEdges, retEdges []*basetypes.Edge
	for e := range g.EdgesByKind(basetypes.EdgeArgOf) {
		argEdges = append(argEdges, e)
	}
	for e := range g.EdgesByKind(basetypes.EdgeReturnsTo) {
		retEdges = append(retEdges, e)
	}
	// Apply rewrites after iteration completes.
	for _, e := range argEdges {
		rewriteArgOf(g, e)
	}
	for _, e := range retEdges {
		rewriteReturnsTo(g, e)
	}
}

// rewriteArgOf 遍历已解析的被调用方的传入 param_of 边，
// 并将边的目标从函数节点提升到记录位置处的参数节点。
// 已经指向参数节点的边保持不变。
func rewriteArgOf(g graph_store.Store, e *basetypes.Edge) {
	if e == nil || e.Meta == nil {
		return
	}
	pos, ok := argPositionFromMeta(e.Meta)
	if !ok {
		return
	}
	to := e.To
	if strings.Contains(to, "#param:") {
		return
	}
	if basetypes.IsUnresolvedTarget(to) || basetypes.IsExternalSource(e.Source) {
		return
	}
	calleeID := to
	paramID := paramNodeAtPosition(g, calleeID, pos)
	if paramID == "" {
		return
	}
	oldTo := e.To
	g.RemoveEdge(e.From, oldTo, e.Kind)
	e.To = paramID
	g.AddEdge(e)
}

// rewriteReturnsTo 通过连接来自同一调用方和行的已解析 EdgeCalls 边，
// 提升占位符 From。
func rewriteReturnsTo(g graph_store.Store, e *basetypes.Edge) {
	if e == nil || e.Meta == nil {
		return
	}
	if _, ok := e.Meta[basetypes.MetaReturnsToCall]; !ok {
		return
	}
	callLine, _ := intFromMeta(e.Meta, basetypes.MetaCallLine)
	if callLine == 0 {
		callLine = e.Line
	}
	callerID := e.From
	calleeText, _ := e.Meta[basetypes.MetaCalleeTarget].(string)
	resolvedCallee := findCallTarget(g, callerID, callLine, calleeText)
	if resolvedCallee == "" {
		return
	}
	oldFrom := e.From
	g.RemoveEdge(oldFrom, e.To, e.Kind)
	e.From = resolvedCallee
	g.AddEdge(e)
}

// findCallTarget 返回从 callerID 在给定行发出的 EdgeCalls 边的已解析 To。
// 当 `calleeText` 非空时，它被用作针对提取时使用的原始未解析目标字符串的决胜条件，
// 这样当两个调用在同一行时不会提升到错误的调用。否则回退到第一个匹配。
func findCallTarget(g graph_store.Store, callerID string, line int, calleeText string) string {
	out := g.GetOutEdges(callerID)
	var fallback string
	for _, e := range out {
		if e.Kind != basetypes.EdgeCalls {
			continue
		}
		if line != 0 && e.Line != line {
			continue
		}
		if basetypes.IsUnresolvedTarget(e.To) {
			continue
		}
		if calleeText != "" && callTargetMatches(e, calleeText) {
			return e.To
		}
		if fallback == "" {
			fallback = e.To
		}
	}
	return fallback
}

// callTargetMatches 报告已解析调用边的文本形状是否与数据流边记录的 callee_target 匹配。
// 将已解析 To 的尾部名称与提取时使用的未解析目标名称进行比较。
// 当同一源行上有多个调用时用作同行决胜条件（例如 `f(g())`）。
func callTargetMatches(call *basetypes.Edge, calleeText string) bool {
	if call == nil || calleeText == "" {
		return false
	}
	// 从 calleeText 提取符号名（统一格式优先）
	bare := basetypes.ParseUnifiedNodeID(calleeText).Name
	if bare == "" {
		bare = strings.TrimPrefix(calleeText, "UNRS::")
	}
	bare = strings.TrimPrefix(bare, "*.")
	if bare == "" {
		return false
	}

	// 从已解析 To 中提取尾部名称
	to := call.To
	tn := basetypes.ParseUnifiedNodeID(to)
	if tn.Name != "" {
		return tn.Name == bare
	}
	if i := strings.LastIndex(to, "::"); i >= 0 {
		to = to[i+2:]
	}
	if i := strings.LastIndex(to, "."); i >= 0 {
		to = to[i+1:]
	}
	return to == bare
}

// paramNodeAtPosition 返回通过 EdgeParamOf 附加到 ownerID 上的、具有记录位置的参数节点 ID。
func paramNodeAtPosition(g graph_store.Store, ownerID string, pos int) string {
	in := g.GetInEdges(ownerID)
	for _, e := range in {
		if e.Kind != basetypes.EdgeParamOf {
			continue
		}
		n := g.GetNode(e.From)
		if n == nil || n.Kind != basetypes.KindParam {
			continue
		}
		p, ok := intFromMeta(n.Meta, basetypes.MetaPosition)
		if !ok {
			continue
		}
		if p == pos {
			return n.ID
		}
	}
	return ""
}

// argPositionFromMeta 提取记录的参数位置。
// 元数据的往返可能根据来源（提取器与 JSON 反序列化）产生 int 或 float64，因此两者都接受。
func argPositionFromMeta(m map[string]any) (int, bool) {
	return intFromMeta(m, basetypes.MetaArgPosition)
}

func intFromMeta(m map[string]any, key string) (int, bool) {
	if m == nil {
		return 0, false
	}
	v, ok := m[key]
	if !ok {
		return 0, false
	}
	switch x := v.(type) {
	case int:
		return x, true
	case int64:
		return int(x), true
	case float64:
		return int(x), true
	}
	return 0, false
}
