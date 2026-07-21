package resolver

import (
	"path/filepath"
	"sort"
	"strings"

	"github.com/winezer0/parser/basetypes"
)

// resolveUnresolvedFromEdges 解析数据流边中仍为占位符的 From 端。
func (r *Resolver) resolveUnresolvedFromEdges(ctx *ResolverContext) int {
	if r == nil || r.graph == nil || ctx == nil {
		return 0
	}
	var edges []*basetypes.Edge
	for _, e := range r.graph.AllEdges() {
		if !needsFromResolution(e) {
			continue
		}
		edges = append(edges, e)
	}
	count := 0
	for _, e := range edges {
		if r.resolveUnresolvedFromEdge(ctx, e) {
			count++
		}
	}
	return count
}

// resolveUnresolvedFromEdge 按边类型选择 From 端解析策略。
func (r *Resolver) resolveUnresolvedFromEdge(ctx *ResolverContext, e *basetypes.Edge) bool {
	name := unresolvedFromName(e.From)
	if name == "" {
		return false
	}
	switch e.Kind {
	case basetypes.EdgeArgOf:
		if r.resolveArgOfFromMemberBase(ctx, e, name) {
			return true
		}
		return r.resolveFromByCallsite(e, name)
	case basetypes.EdgeReturnsTo:
		if r.resolveFromByCallsite(e, name) {
			return true
		}
		return r.resolveValueFlowFromType(ctx, e, name)
	case basetypes.EdgeValueFlow:
		if r.resolveFromByCallsite(e, name) {
			return true
		}
		return r.resolveValueFlowFromType(ctx, e, name)
	default:
		return false
	}
}

// resolveArgOfFromMemberBase 将成员调用实参来源落到同文件的基对象变量。
func (r *Resolver) resolveArgOfFromMemberBase(ctx *ResolverContext, e *basetypes.Edge, exprName string) bool {
	baseName := memberExpressionBase(exprName)
	if baseName == "" {
		return false
	}
	candidate := sameFileValueCandidate(ctx, e, baseName)
	if candidate == nil {
		return false
	}
	return rewriteEdgeFrom(r.graph, e, candidate.ID, ConfidenceReceiverType, basetypes.OriginASTResolved)
}

// resolveFromByCallsite 将数据流来源对齐到同调用点的已解析调用目标。
func (r *Resolver) resolveFromByCallsite(e *basetypes.Edge, targetName string) bool {
	for call := range r.graph.EdgesByKind(basetypes.EdgeCalls) {
		if !sameCallsite(e, call) {
			continue
		}
		if !r.resolvedCallTargetNameMatches(call, targetName) {
			continue
		}
		return rewriteEdgeFrom(r.graph, e, call.To, 0.9, call.Origin)
	}
	return false
}

// promoteReturnsToByCallsite 将返回值归属边来源提升到同调用点的已解析调用边。
func (r *Resolver) promoteReturnsToByCallsite(e *basetypes.Edge) bool {
	for call := range r.graph.EdgesByKind(basetypes.EdgeCalls) {
		if !sameCallsite(e, call) || e.From != call.To {
			continue
		}
		return promoteEdgeResolutionFromCall(e, call)
	}
	return false
}

// resolvedCallTargetNameMatches 判断已解析调用目标是否匹配给定名称。
func (r *Resolver) resolvedCallTargetNameMatches(call *basetypes.Edge, targetName string) bool {
	if resolvedCallTargetMatches(call, targetName) {
		return true
	}
	node := r.graph.GetNode(call.To)
	if node == nil {
		return false
	}
	return node.Name == targetName || simpleTypeName(node.TypeName) == targetName
}

// resolveValueFlowFromType 将构造器式数据流来源解析到明确的类型节点。
func (r *Resolver) resolveValueFlowFromType(ctx *ResolverContext, e *basetypes.Edge, typeName string) bool {
	candidate := valueFlowTypeCandidate(ctx, e, typeName)
	if candidate == nil {
		return false
	}
	return rewriteEdgeFrom(r.graph, e, candidate.ID, ConfidenceReachableImport, basetypes.OriginASTResolved)
}

// valueFlowTypeCandidate 返回数据流来源类型的唯一安全候选。
func valueFlowTypeCandidate(ctx *ResolverContext, e *basetypes.Edge, typeName string) *basetypes.Node {
	candidates := typeNodeCandidates(ctx.nodesByName[typeName])
	if len(candidates) == 0 {
		return nil
	}
	sort.SliceStable(candidates, func(i, j int) bool { return candidates[i].ID < candidates[j].ID })
	if c := sameFileCandidate(e.SourceFile, candidates); c != nil {
		return c
	}
	if c := relationCandidateInReachableDir(ctx, e, candidates); c != nil {
		return c
	}
	if c := sameRepoCandidate(ctx.nodeByID[e.To], candidates); c != nil {
		return c
	}
	if len(candidates) == 1 {
		return candidates[0]
	}
	return nil
}

// typeNodeCandidates 过滤可作为构造器来源的类型候选。
func typeNodeCandidates(nodes []*basetypes.Node) []*basetypes.Node {
	out := make([]*basetypes.Node, 0, len(nodes))
	for _, node := range nodes {
		if node == nil {
			continue
		}
		if node.Kind == basetypes.KindType || node.Kind == basetypes.KindInterface {
			out = append(out, node)
		}
	}
	return out
}

// sameFileCandidate 返回同源文件中的唯一候选。
func sameFileCandidate(sourceFile string, candidates []*basetypes.Node) *basetypes.Node {
	if sourceFile == "" {
		return nil
	}
	var found *basetypes.Node
	for _, candidate := range candidates {
		if candidate == nil || filepath.ToSlash(candidate.FilePath) != filepath.ToSlash(sourceFile) {
			continue
		}
		if found != nil {
			return nil
		}
		found = candidate
	}
	return found
}

// sameRepoCandidate 返回与接收变量同仓库的唯一候选。
func sameRepoCandidate(anchor *basetypes.Node, candidates []*basetypes.Node) *basetypes.Node {
	repo := pkgName(anchor)
	if repo == "" {
		return nil
	}
	var found *basetypes.Node
	for _, candidate := range candidates {
		if pkgName(candidate) != repo {
			continue
		}
		if found != nil {
			return nil
		}
		found = candidate
	}
	return found
}

// sameFileValueCandidate 返回同文件中最接近调用点的值节点候选。
func sameFileValueCandidate(ctx *ResolverContext, e *basetypes.Edge, name string) *basetypes.Node {
	var found *basetypes.Node
	for _, candidate := range ctx.nodesByName[name] {
		if !isValueNodeCandidate(candidate) {
			continue
		}
		if filepath.ToSlash(candidate.FilePath) != filepath.ToSlash(e.SourceFile) {
			continue
		}
		if candidate.StartLine > e.Line && e.Line > 0 {
			continue
		}
		if found == nil || candidate.StartLine > found.StartLine {
			found = candidate
		}
	}
	return found
}

// isValueNodeCandidate 判断节点是否可作为表达式值来源。
func isValueNodeCandidate(node *basetypes.Node) bool {
	if node == nil {
		return false
	}
	return node.Kind == basetypes.KindLocal || node.Kind == basetypes.KindParam || node.Kind == basetypes.KindField
}

// needsFromResolution 判断边的 From 端是否仍为未解析占位符。
func needsFromResolution(e *basetypes.Edge) bool {
	if e == nil {
		return false
	}
	if e.Kind != basetypes.EdgeArgOf && e.Kind != basetypes.EdgeValueFlow && e.Kind != basetypes.EdgeReturnsTo {
		return false
	}
	return isUnresolvedEndpoint(e.From)
}

// isUnresolvedEndpoint 判断任意端点 ID 是否为未解析形式。
func isUnresolvedEndpoint(id string) bool {
	return strings.HasPrefix(id, unresolvedPrefix) ||
		basetypes.IsUnresolvedTarget(id) ||
		isCanonicalUnresolvedTarget(id)
}

// unresolvedFromName 提取 From 端占位符中的符号名。
func unresolvedFromName(from string) string {
	tn := basetypes.ParseUnifiedNodeID(from)
	if tn.TypeName != "" {
		return simpleTypeName(tn.TypeName)
	}
	if tn.Name != "" {
		return unresolvedSymbolName(tn.Name)
	}
	if tn.Method != "" {
		return unresolvedSymbolName(tn.Method)
	}
	return unresolvedSymbolName(strings.TrimPrefix(from, unresolvedPrefix))
}

// unresolvedSymbolName 保留成员表达式，否则返回简名。
func unresolvedSymbolName(name string) string {
	if strings.Contains(name, ".") {
		return strings.TrimPrefix(name, "*.")
	}
	return simpleTypeName(name)
}

// memberExpressionBase 提取成员表达式的基对象名。
func memberExpressionBase(name string) string {
	name = strings.TrimPrefix(name, "*.")
	idx := strings.Index(name, ".")
	if idx <= 0 {
		return ""
	}
	return simpleTypeName(name[:idx])
}

// rewriteEdgeFrom 通过删除再新增安全重写边的 From 端。
func rewriteEdgeFrom(g interface {
	RemoveEdge(string, string, basetypes.EdgeKind) bool
	AddEdge(*basetypes.Edge)
}, e *basetypes.Edge, newFrom string, confidence float64, origin string) bool {
	if e == nil || newFrom == "" || e.From == newFrom {
		return false
	}
	oldFrom := e.From
	clone := *e
	clone.From = newFrom
	clone.Confidence = confidence
	if origin != "" {
		clone.Origin = origin
	}
	if !g.RemoveEdge(oldFrom, e.To, e.Kind) {
		return false
	}
	g.AddEdge(&clone)
	return true
}
