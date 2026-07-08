package query

import (
	"fmt"
	"sort"
	"strings"

	"github.com/winezer0/codeindex/audit"
	"github.com/winezer0/codeindex/parser/basetypes"
)

// AuditAdapter 将 query.Engine 适配为 audit 各接口的实现。
//
// 职责：名称→ID 解析、调用 Engine/底层 Store、SubGraph→audit 类型转换、
// 准确度过滤（按 FindOptions.MinTier 保留 >= minTier 的边）。
// 准确度优先策略：WalkBudgeted 返回的边全部保留（含 heuristic 名称推断），
// 仅当调用方显式设置 MinTier 时才过滤——宁可多报不可漏报。
type AuditAdapter struct {
	engine *Engine
}

// NewAuditAdapter 基于 Engine 构造审计适配器。
func NewAuditAdapter(e *Engine) *AuditAdapter {
	return &AuditAdapter{engine: e}
}

// 确保接口实现完整（编译期断言）。
var (
	_ audit.Auditor              = (*AuditAdapter)(nil)
	_ audit.CallFlowAuditor      = (*AuditAdapter)(nil)
	_ audit.DataFlowAuditor      = (*AuditAdapter)(nil)
	_ audit.TypeHierarchyAuditor = (*AuditAdapter)(nil)
	_ audit.AuditInspector       = (*AuditAdapter)(nil)
	_ audit.RuleDrivenAuditor    = (*AuditAdapter)(nil)
)

// ========== 准确度过滤辅助 ==========

var tierRank = map[string]int{
	"heuristic": 0,
	"ast":       1,
	"lsp":       2,
}

func tierRankOf(tier string) int {
	if r, ok := tierRank[tier]; ok {
		return r
	}
	return 0
}

func edgePassesTier(e *basetypes.Edge, minTier string) bool {
	if minTier == "" {
		return true
	}
	return tierRankOf(e.Tier) >= tierRankOf(minTier)
}

func filterEdgesByTier(edges []*basetypes.Edge, minTier string) []*basetypes.Edge {
	if minTier == "" {
		return edges
	}
	out := make([]*basetypes.Edge, 0, len(edges))
	for _, e := range edges {
		if edgePassesTier(e, minTier) {
			out = append(out, e)
		}
	}
	return out
}

func pathMinTier(edges []*basetypes.Edge) string {
	if len(edges) == 0 {
		return ""
	}
	min := 2
	for _, e := range edges {
		if r := tierRankOf(e.Tier); r < min {
			min = r
		}
	}
	for tier, r := range tierRank {
		if r == min {
			return tier
		}
	}
	return ""
}

// subgraphNodeMap 构建 ID→Node 映射。
func subgraphNodeMap(sg *SubGraph) map[string]*basetypes.Node {
	m := make(map[string]*basetypes.Node, len(sg.Nodes))
	for _, n := range sg.Nodes {
		if n != nil {
			m[n.ID] = n
		}
	}
	return m
}

// neighborNodes 从 SubGraph 提取通过准确度过滤的邻居节点（不含起点）。
// direction 决定取 From（反向）还是 To（正向）。
func neighborNodes(sg *SubGraph, direction WalkDirection, minTier string) []audit.AuditNode {
	nodeMap := subgraphNodeMap(sg)
	seen := map[string]bool{}
	var ordered []string
	for _, e := range sg.Edges {
		if !edgePassesTier(e, minTier) {
			continue
		}
		id := e.To
		if direction == WalkBackward {
			id = e.From
		}
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		ordered = append(ordered, id)
	}
	out := make([]audit.AuditNode, 0, len(ordered))
	for _, id := range ordered {
		if n := nodeMap[id]; n != nil {
			out = append(out, audit.NodeToAudit(n))
		}
	}
	return out
}

// subgraphToAuditPath 将路径子图转为 AuditPath，按 minTier 过滤边并标注路径最低准确度。
func subgraphToAuditPath(sg *SubGraph, minTier string) *audit.AuditPath {
	edges := filterEdgesByTier(sg.Edges, minTier)
	if len(edges) == 0 {
		return nil
	}
	nodes := make([]audit.AuditNode, 0, len(sg.Nodes))
	for _, n := range sg.Nodes {
		if n != nil {
			nodes = append(nodes, audit.NodeToAudit(n))
		}
	}
	return &audit.AuditPath{
		Nodes: nodes,
		Edges: audit.EdgesToAudit(edges),
	}
}

// ========== Auditor ==========

// ResolveNode 按名称或 ID 解析为 AuditNode。
func (a *AuditAdapter) ResolveNode(nameOrID string) (audit.AuditNode, error) {
	id, err := a.engine.resolveNodeID(nameOrID)
	if err != nil {
		return audit.AuditNode{}, err
	}
	n := a.engine.nodeByID(id)
	if n == nil {
		return audit.AuditNode{}, &NodeNotFoundError{Query: nameOrID}
	}
	return audit.NodeToAudit(n), nil
}

// ResolveNodes 模糊解析多个候选。
func (a *AuditAdapter) ResolveNodes(query string, limit int) ([]audit.AuditNode, error) {
	if limit <= 0 {
		limit = 20
	}
	ns := a.engine.store.FindNodesByNameContaining(query, limit)
	if len(ns) == 0 {
		ns = a.engine.store.FindNodesByName(query)
	}
	return audit.NodesToAudit(ns), nil
}

// ========== CallFlowAuditor（P0 核心） ==========

// FindCallers 查找谁调用了 symbol（反向一层，EdgeCalls）。
func (a *AuditAdapter) FindCallers(symbol string, opts audit.FindOptions) ([]audit.AuditNode, error) {
	id, err := a.engine.resolveNodeID(symbol)
	if err != nil {
		return nil, err
	}
	sg, err := WalkBudgeted(a.engine.store, id, WalkBackward, WalkOptions{
		MaxDepth: max1(opts.MaxDepth, 1), MaxNodes: opts.MaxNodes, EdgeKinds: []basetypes.EdgeKind{basetypes.EdgeCalls},
	})
	if err != nil {
		return nil, err
	}
	return neighborNodes(sg, WalkBackward, opts.MinTier), nil
}

// FindCallees 查找 symbol 调用了谁（正向一层，EdgeCalls）。
func (a *AuditAdapter) FindCallees(symbol string, opts audit.FindOptions) ([]audit.AuditNode, error) {
	id, err := a.engine.resolveNodeID(symbol)
	if err != nil {
		return nil, err
	}
	sg, err := WalkBudgeted(a.engine.store, id, WalkForward, WalkOptions{
		MaxDepth: max1(opts.MaxDepth, 1), MaxNodes: opts.MaxNodes, EdgeKinds: []basetypes.EdgeKind{basetypes.EdgeCalls},
	})
	if err != nil {
		return nil, err
	}
	return neighborNodes(sg, WalkForward, opts.MinTier), nil
}

// FindCallChain 查找 from 到 to 的调用路径。
func (a *AuditAdapter) FindCallChain(from, to string, opts audit.FindOptions) ([]audit.AuditPath, error) {
	srcID, err := a.engine.resolveNodeID(from)
	if err != nil {
		return nil, err
	}
	dstID, err := a.engine.resolveNodeID(to)
	if err != nil {
		return nil, err
	}
	depth := opts.MaxDepth
	if depth <= 0 {
		depth = 10
	}
	subs, err := findPaths(a.engine.store, srcID, dstID, WalkOptions{
		MaxDepth: depth, MaxNodes: opts.MaxNodes, EdgeKinds: []basetypes.EdgeKind{basetypes.EdgeCalls},
	})
	if err != nil {
		return nil, err
	}
	return collectPaths(subs, opts.MinTier), nil
}

// FindCallersByDepth 反向 N 层调用方。
func (a *AuditAdapter) FindCallersByDepth(symbol string, depth int, opts audit.FindOptions) ([]audit.AuditNode, error) {
	id, err := a.engine.resolveNodeID(symbol)
	if err != nil {
		return nil, err
	}
	if depth <= 0 {
		depth = 1
	}
	sg, err := WalkBudgeted(a.engine.store, id, WalkBackward, WalkOptions{
		MaxDepth: depth, MaxNodes: opts.MaxNodes, EdgeKinds: []basetypes.EdgeKind{basetypes.EdgeCalls},
	})
	if err != nil {
		return nil, err
	}
	return neighborNodes(sg, WalkBackward, opts.MinTier), nil
}

// ========== DataFlowAuditor（P1 增强） ==========

// FindTaintPath 污染传播路径：source→sink。
// 跨函数经 EdgeArgOf（实参入）+ EdgeReturnsTo（返回出）桥接，函数内经 EdgeValueFlow。
func (a *AuditAdapter) FindTaintPath(source, sink string, opts audit.FindOptions) ([]audit.AuditPath, error) {
	srcID, err := a.engine.resolveNodeID(source)
	if err != nil {
		return nil, err
	}
	dstID, err := a.engine.resolveNodeID(sink)
	if err != nil {
		return nil, err
	}
	depth := opts.MaxDepth
	if depth <= 0 {
		depth = 15
	}
	subs, err := findPaths(a.engine.store, srcID, dstID, WalkOptions{
		MaxDepth: depth,
		MaxNodes: opts.MaxNodes,
		EdgeKinds: []basetypes.EdgeKind{
			basetypes.EdgeValueFlow,
			basetypes.EdgeArgOf,
			basetypes.EdgeReturnsTo,
		},
	})
	if err != nil {
		return nil, err
	}
	return collectPaths(subs, opts.MinTier), nil
}

// FindArgFlow 实参到形参的数据流（EdgeArgOf）。
func (a *AuditAdapter) FindArgFlow(callSite string, opts audit.FindOptions) ([]audit.AuditPath, error) {
	id, err := a.engine.resolveNodeID(callSite)
	if err != nil {
		return nil, err
	}
	sg, err := WalkBudgeted(a.engine.store, id, WalkForward, WalkOptions{
		MaxDepth: max1(opts.MaxDepth, 1), MaxNodes: opts.MaxNodes, EdgeKinds: []basetypes.EdgeKind{basetypes.EdgeArgOf},
	})
	if err != nil {
		return nil, err
	}
	p := subgraphToAuditPath(sg, opts.MinTier)
	if p == nil {
		return nil, nil
	}
	return []audit.AuditPath{*p}, nil
}

// FindReturnFlow 被调用函数返回值的数据流（EdgeReturnsTo 正向：被调用函数→接收变量）。
func (a *AuditAdapter) FindReturnFlow(callSite string, opts audit.FindOptions) ([]audit.AuditPath, error) {
	id, err := a.engine.resolveNodeID(callSite)
	if err != nil {
		return nil, err
	}
	sg, err := WalkBudgeted(a.engine.store, id, WalkForward, WalkOptions{
		MaxDepth: max1(opts.MaxDepth, 1), MaxNodes: opts.MaxNodes, EdgeKinds: []basetypes.EdgeKind{basetypes.EdgeReturnsTo},
	})
	if err != nil {
		return nil, err
	}
	p := subgraphToAuditPath(sg, opts.MinTier)
	if p == nil {
		return nil, nil
	}
	return []audit.AuditPath{*p}, nil
}

// FindReads 查找读取了 symbol 的函数（EdgeReads 反向）。
func (a *AuditAdapter) FindReads(symbol string, opts audit.FindOptions) ([]audit.AuditNode, error) {
	id, err := a.engine.resolveNodeID(symbol)
	if err != nil {
		return nil, err
	}
	sg, err := WalkBudgeted(a.engine.store, id, WalkBackward, WalkOptions{
		MaxDepth: max1(opts.MaxDepth, 1), MaxNodes: opts.MaxNodes, EdgeKinds: []basetypes.EdgeKind{basetypes.EdgeReads},
	})
	if err != nil {
		return nil, err
	}
	return neighborNodes(sg, WalkBackward, opts.MinTier), nil
}

// FindWrites 查找写入了 symbol 的函数（EdgeWrites 反向）。
func (a *AuditAdapter) FindWrites(symbol string, opts audit.FindOptions) ([]audit.AuditNode, error) {
	id, err := a.engine.resolveNodeID(symbol)
	if err != nil {
		return nil, err
	}
	sg, err := WalkBudgeted(a.engine.store, id, WalkBackward, WalkOptions{
		MaxDepth: max1(opts.MaxDepth, 1), MaxNodes: opts.MaxNodes, EdgeKinds: []basetypes.EdgeKind{basetypes.EdgeWrites},
	})
	if err != nil {
		return nil, err
	}
	return neighborNodes(sg, WalkBackward, opts.MinTier), nil
}

// FindFullDataContext 函数的完整数据上下文（邻域 ValueFlow/ArgOf/ReturnsTo 汇总）。
func (a *AuditAdapter) FindFullDataContext(funcName string, opts audit.FindOptions) ([]audit.AuditEdge, error) {
	id, err := a.engine.resolveNodeID(funcName)
	if err != nil {
		return nil, err
	}
	out := make([]audit.AuditEdge, 0)
	for _, dir := range []WalkDirection{WalkForward, WalkBackward} {
		sg, err := WalkBudgeted(a.engine.store, id, dir, WalkOptions{
			MaxDepth: 1,
			EdgeKinds: []basetypes.EdgeKind{
				basetypes.EdgeValueFlow,
				basetypes.EdgeArgOf,
				basetypes.EdgeReturnsTo,
			},
		})
		if err != nil {
			return nil, err
		}
		filtered := filterEdgesByTier(sg.Edges, opts.MinTier)
		out = append(out, audit.EdgesToAudit(filtered)...)
	}
	return out, nil
}

// ========== TypeHierarchyAuditor ==========

// FindImplementations 查找接口的所有实现（EdgeImplements 反向）。
func (a *AuditAdapter) FindImplementations(iface string, opts audit.FindOptions) ([]audit.AuditNode, error) {
	id, err := a.engine.resolveNodeID(iface)
	if err != nil {
		return nil, err
	}
	sg, err := WalkBudgeted(a.engine.store, id, WalkBackward, WalkOptions{
		MaxDepth: max1(opts.MaxDepth, 1), MaxNodes: opts.MaxNodes, EdgeKinds: []basetypes.EdgeKind{basetypes.EdgeImplements},
	})
	if err != nil {
		return nil, err
	}
	return neighborNodes(sg, WalkBackward, opts.MinTier), nil
}

// FindOverrides 查找方法的重写链（EdgeOverrides 反向）。
func (a *AuditAdapter) FindOverrides(method string, opts audit.FindOptions) ([]audit.AuditNode, error) {
	id, err := a.engine.resolveNodeID(method)
	if err != nil {
		return nil, err
	}
	sg, err := WalkBudgeted(a.engine.store, id, WalkBackward, WalkOptions{
		MaxDepth: max1(opts.MaxDepth, 1), MaxNodes: opts.MaxNodes, EdgeKinds: []basetypes.EdgeKind{basetypes.EdgeOverrides},
	})
	if err != nil {
		return nil, err
	}
	return neighborNodes(sg, WalkBackward, opts.MinTier), nil
}

// FindAncestors 父类型链（EdgeExtends + EdgeImplements 正向）。
func (a *AuditAdapter) FindAncestors(typeName string, opts audit.FindOptions) ([]audit.AuditNode, error) {
	id, err := a.engine.resolveNodeID(typeName)
	if err != nil {
		return nil, err
	}
	depth := opts.MaxDepth
	if depth <= 0 {
		depth = 5
	}
	sg, err := WalkBudgeted(a.engine.store, id, WalkForward, WalkOptions{
		MaxDepth: depth, MaxNodes: opts.MaxNodes,
		EdgeKinds: []basetypes.EdgeKind{basetypes.EdgeExtends, basetypes.EdgeImplements},
	})
	if err != nil {
		return nil, err
	}
	return neighborNodes(sg, WalkForward, opts.MinTier), nil
}

// FindDescendants 子类型链（EdgeExtends + EdgeImplements 反向）。
func (a *AuditAdapter) FindDescendants(typeName string, opts audit.FindOptions) ([]audit.AuditNode, error) {
	id, err := a.engine.resolveNodeID(typeName)
	if err != nil {
		return nil, err
	}
	depth := opts.MaxDepth
	if depth <= 0 {
		depth = 5
	}
	sg, err := WalkBudgeted(a.engine.store, id, WalkBackward, WalkOptions{
		MaxDepth: depth, MaxNodes: opts.MaxNodes,
		EdgeKinds: []basetypes.EdgeKind{basetypes.EdgeExtends, basetypes.EdgeImplements},
	})
	if err != nil {
		return nil, err
	}
	return neighborNodes(sg, WalkBackward, opts.MinTier), nil
}

// ResolveVirtualCallTargets 虚调用可能目标集。
// 简化实现：基于 EdgeOverrides 查找该方法的全部重写；完整实现需类型推导（后续增强）。
func (a *AuditAdapter) ResolveVirtualCallTargets(callSite string, opts audit.FindOptions) ([]audit.AuditNode, error) {
	return a.FindOverrides(callSite, opts)
}

// ========== AuditInspector ==========

// FindDeadCode 死代码：入度为 0 的函数/方法节点（无人调用）。
// 若后端实现 DeadCodeCandidator 能力，后续可在此分支委托。
func (a *AuditAdapter) FindDeadCode(opts audit.FindOptions) ([]audit.AuditNode, error) {
	_ = a.engine.DeadCodeCandidator()
	return a.findZeroInDegreeFunctions(opts)
}

func (a *AuditAdapter) findZeroInDegreeFunctions(opts audit.FindOptions) ([]audit.AuditNode, error) {
	out := make([]audit.AuditNode, 0)
	ws := opts.WorkspaceID
	for n := range a.engine.store.NodesByKind(basetypes.KindFunction) {
		if n == nil || (ws != "" && n.WorkspaceID != ws) {
			continue
		}
		if len(a.engine.store.GetInEdges(n.ID)) == 0 {
			out = append(out, audit.NodeToAudit(n))
			if opts.MaxNodes > 0 && len(out) >= opts.MaxNodes {
				break
			}
		}
	}
	for n := range a.engine.store.NodesByKind(basetypes.KindMethod) {
		if n == nil || (ws != "" && n.WorkspaceID != ws) {
			continue
		}
		if len(a.engine.store.GetInEdges(n.ID)) == 0 {
			out = append(out, audit.NodeToAudit(n))
			if opts.MaxNodes > 0 && len(out) >= opts.MaxNodes {
				break
			}
		}
	}
	return out, nil
}

// FindHotspots 热点：按入度排序 topN。若后端实现 PageRanker 可用 PageRank。
func (a *AuditAdapter) FindHotspots(limit int, opts audit.FindOptions) ([]audit.AuditNode, error) {
	if limit <= 0 {
		limit = 20
	}
	type entry struct {
		node  *basetypes.Node
		inDeg int
	}
	entries := make([]entry, 0)
	ws := opts.WorkspaceID
	for n := range a.engine.store.NodesByKind(basetypes.KindFunction) {
		if n == nil || (ws != "" && n.WorkspaceID != ws) {
			continue
		}
		entries = append(entries, entry{n, len(a.engine.store.GetInEdges(n.ID))})
	}
	for n := range a.engine.store.NodesByKind(basetypes.KindMethod) {
		if n == nil || (ws != "" && n.WorkspaceID != ws) {
			continue
		}
		entries = append(entries, entry{n, len(a.engine.store.GetInEdges(n.ID))})
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].inDeg > entries[j].inDeg })
	if len(entries) > limit {
		entries = entries[:limit]
	}
	out := make([]audit.AuditNode, 0, len(entries))
	for _, e := range entries {
		out = append(out, audit.NodeToAudit(e.node))
	}
	return out, nil
}

// FindEntryPoints 入口点：入度为 0 的函数/方法（与死代码同集，语义不同：入口是预期不被调用的）。
func (a *AuditAdapter) FindEntryPoints(opts audit.FindOptions) ([]audit.AuditNode, error) {
	return a.findZeroInDegreeFunctions(opts)
}

// FindOrphanNodes 孤立节点：入度+出度均为 0。
func (a *AuditAdapter) FindOrphanNodes(opts audit.FindOptions) ([]audit.AuditNode, error) {
	out := make([]audit.AuditNode, 0)
	ws := opts.WorkspaceID
	for _, n := range a.engine.store.AllNodes() {
		if n == nil || (ws != "" && n.WorkspaceID != ws) {
			continue
		}
		if len(a.engine.store.GetInEdges(n.ID)) == 0 && len(a.engine.store.GetOutEdges(n.ID)) == 0 {
			out = append(out, audit.NodeToAudit(n))
			if opts.MaxNodes > 0 && len(out) >= opts.MaxNodes {
				break
			}
		}
	}
	return out, nil
}

// FindUnresolvedTargets 目标未解析的边关联节点。
func (a *AuditAdapter) FindUnresolvedTargets(opts audit.FindOptions) ([]audit.AuditNode, error) {
	out := make([]audit.AuditNode, 0)
	seen := map[string]bool{}
	for e := range a.engine.store.EdgesWithUnresolvedTarget() {
		if e == nil || !strings.HasPrefix(e.To, "unresolved::") {
			continue
		}
		rid := strings.TrimPrefix(e.To, "unresolved::")
		if seen[rid] {
			continue
		}
		seen[rid] = true
		if n := a.engine.store.GetNode(rid); n != nil {
			out = append(out, audit.NodeToAudit(n))
			if opts.MaxNodes > 0 && len(out) >= opts.MaxNodes {
				break
			}
		}
	}
	return out, nil
}

// ConnectivityReport 连通性健康报告。
func (a *AuditAdapter) ConnectivityReport() (audit.ConnectivityReport, error) {
	r := audit.ConnectivityReport{
		TotalNodes:       a.engine.store.NodeCount(),
		TotalEdges:       a.engine.store.EdgeCount(),
		UnresolvedByKind: map[string]int{},
	}
	for _, n := range a.engine.store.AllNodes() {
		if n == nil {
			continue
		}
		if len(a.engine.store.GetInEdges(n.ID)) == 0 && len(a.engine.store.GetOutEdges(n.ID)) == 0 {
			r.OrphanNodes++
		}
	}
	for e := range a.engine.store.EdgesWithUnresolvedTarget() {
		if e == nil {
			continue
		}
		r.UnresolvedByKind[string(e.Kind)]++
	}
	r.EntryPoints = r.OrphanNodes
	return r, nil
}

// ========== RuleDrivenAuditor ==========

// resolveRuleEndpoint 解析规则端点 ID。
// 优先用结构化 Package/Symbol 走 ResolveStub 精确匹配存根（消解同名歧义），
// 失败或结构化字段为空时，降级为 resolveNodeID(sym) 字符串通用解析
// （兼容人工规则、项目内符号、package.Func 别名形式）。
func (a *AuditAdapter) resolveRuleEndpoint(sym, pkg, symbol string) (string, error) {
	if pkg != "" && symbol != "" {
		if id, err := a.engine.ResolveStub(pkg, symbol); err == nil {
			return id, nil
		}
	}
	return a.engine.resolveNodeID(sym)
}

// findCallChainByID 按 ID 查找调用路径（跳过名称解析，供已解析端点复用）。
func (a *AuditAdapter) findCallChainByID(srcID, dstID string, opts audit.FindOptions) ([]audit.AuditPath, error) {
	depth := opts.MaxDepth
	if depth <= 0 {
		depth = 10
	}
	subs, err := findPaths(a.engine.store, srcID, dstID, WalkOptions{
		MaxDepth: depth, MaxNodes: opts.MaxNodes, EdgeKinds: []basetypes.EdgeKind{basetypes.EdgeCalls},
	})
	if err != nil {
		return nil, err
	}
	return collectPaths(subs, opts.MinTier), nil
}

// MatchCallFlow 执行单条方法流规则。
//
// 端点解析优先结构化（SeedPackage/SeedSymbol、TargetPackage/TargetSymbol）→
// ResolveStub 全路径精确匹配存根；失败降级字符串解析。这样 dangerous 清单
// 产生的规则（带完整 Package）能精确定位 os/exec::Command，不受项目内
// 同名函数干扰，也不在多个同名存根间随机取首。
func (a *AuditAdapter) MatchCallFlow(rule audit.CallFlowRule) (*audit.RuleResult, error) {
	res := &audit.RuleResult{Rule: rule}
	opts := audit.FindOptions{MaxDepth: rule.MaxDepth}
	seedID, err := a.resolveRuleEndpoint(rule.Seed, rule.SeedPackage, rule.SeedSymbol)
	if err != nil {
		res.Error = err.Error()
		return res, nil
	}
	targetID, err := a.resolveRuleEndpoint(rule.Target, rule.TargetPackage, rule.TargetSymbol)
	if err != nil {
		res.Error = err.Error()
		return res, nil
	}
	var paths []audit.AuditPath
	switch strings.ToLower(rule.Direction) {
	case "backward", "":
		paths, err = a.findCallChainByID(targetID, seedID, opts)
	default:
		paths, err = a.findCallChainByID(seedID, targetID, opts)
	}
	if err != nil {
		res.Error = err.Error()
		return res, nil
	}
	if len(paths) > 0 {
		res.Hit = true
		res.Path = &paths[0]
	}
	return res, nil
}

// MatchCallFlows 批量执行方法流规则。
func (a *AuditAdapter) MatchCallFlows(rules []audit.CallFlowRule) (*audit.AuditReport, error) {
	report := &audit.AuditReport{Results: make([]audit.RuleResult, 0, len(rules))}
	for _, rule := range rules {
		res, _ := a.MatchCallFlow(rule)
		if res != nil && res.Hit {
			report.Findings = append(report.Findings, audit.AuditFinding{
				Rule:     rule.Name,
				Severity: audit.SeverityMedium,
				Category: audit.CategoryCallFlow,
				Subject:  firstSubject(res.Path),
				Path:     res.Path,
				MinTier:  pathMinTierFromAudit(res.Path),
				Message:  fmt.Sprintf("rule %s hit: %s → %s", rule.Name, rule.Seed, rule.Target),
			})
		}
		report.Results = append(report.Results, *res)
	}
	return report, nil
}

// ========== 辅助 ==========

func max1(v, fallback int) int {
	if v > 0 {
		return v
	}
	return fallback
}

func collectPaths(subs []*SubGraph, minTier string) []audit.AuditPath {
	out := make([]audit.AuditPath, 0, len(subs))
	for _, sg := range subs {
		if p := subgraphToAuditPath(sg, minTier); p != nil {
			out = append(out, *p)
		}
	}
	return out
}

func firstSubject(p *audit.AuditPath) audit.AuditNode {
	if p != nil && len(p.Nodes) > 0 {
		return p.Nodes[0]
	}
	return audit.AuditNode{}
}

func pathMinTierFromAudit(p *audit.AuditPath) string {
	if p == nil || len(p.Edges) == 0 {
		return ""
	}
	min := 2
	for _, e := range p.Edges {
		if r := tierRankOf(e.Tier); r < min {
			min = r
		}
	}
	for tier, r := range tierRank {
		if r == min {
			return tier
		}
	}
	return ""
}
