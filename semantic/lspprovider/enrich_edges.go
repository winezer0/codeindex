package lspprovider

import (
	"strings"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/parser/basetypes"
	"github.com/winezer0/codeindex/semantic/enrich"
	"github.com/winezer0/codeindex/semantic/lspclient"
	"github.com/winezer0/codeindex/semantic/semtypes"
)

// enrichMetrics 存储各增强阶段的统计信息。
type enrichMetrics struct {
	hoverOK   int
	hoverErr  int
	hoverNil  int
	typeEmpty int
	enriched  int
}

// applyImplementationLocations 将实现查询结果写入图。
func (p *Provider) applyImplementationLocations(g graph_store.Store, absRoot string, locator *nodeLocator, iface *basetypes.Node, impls []lspclient.Location, result *semtypes.EnrichResult) {
	if locator == nil || iface == nil || result == nil {
		return
	}
	for _, loc := range impls {
		implNode := locator.matchLocation(absRoot, loc)
		if implNode == nil {
			continue
		}
		existing := enrich.FindMatchingEdge(g, implNode.ID, iface.ID, basetypes.EdgeImplements)
		if existing != nil {
			if existing.Confidence < 1.0 {
				enrich.ConfirmEdge(existing, p.Name())
				result.EdgesConfirmed++
			}
			continue
		}
		upgraded := claimByExactName(g, implNode.ID, basetypes.EdgeImplements, iface.ID)
		if upgraded == nil {
			upgraded = claimByLineAndName(g, implNode.ID, basetypes.EdgeImplements, iface.ID, implNode.StartLine)
		}
		if upgraded != nil {
			enrich.ConfirmEdge(upgraded, p.Name())
			result.EdgesConfirmed++
			continue
		}
		enrich.AddSemanticEdge(g, implNode.ID, iface.ID, basetypes.EdgeImplements, implNode.FilePath, implNode.StartLine, p.Name())
		result.EdgesAdded++
	}
}

// applyReferenceLocations 将引用查询结果写入图。
// 对每条 LSP reference 返回的位置：
//  1. 检查是否命中调用方自身范围 → 确认原始边
//  2. 定位该引用所在的容器函数/方法 → fromNode
//  3. 根据目标节点类型分拣正确的 EdgeKind（import=跳过, local=reads, receiver=member_of）
//  4. 若已存在同类边则确认升级，否则创建新边
//
// 【去重规则】
//
//	LSP textDocument/references 不区分调用(calls)和引用(references)，同一位置可能被
//	两个阶段独立处理，产生 calls + references 重复边。由于 calls 的语义精度高于
//	references（调用⊆引用），若 (from, to) 之间已存在 EdgeCalls 边，则跳过
//	冗余的 references 边。
func (p *Provider) applyReferenceLocations(g graph_store.Store, locator *nodeLocator, absRoot string, caller *basetypes.Node, edge *basetypes.Edge, target *basetypes.Node, refs []lspclient.Location, result *semtypes.EnrichResult) {
	if caller == nil || edge == nil || target == nil || result == nil {
		return
	}
	confirmed := false
	for _, ref := range refs {
		refPath := uriToPath(ref.URI, absRoot)
		if refPath == "" {
			continue
		}
		refLine := ref.Range.Start.Line + 1
		if refPath == caller.FilePath && refLine >= caller.StartLine && refLine <= effectiveEndLine(caller) {
			confirmed = true
		}
		if locator == nil {
			continue
		}
		fromNode := locator.matchReferenceContainer(refPath, refLine)
		if fromNode == nil || fromNode.ID == target.ID {
			continue
		}
		// 分类引用目标节点，确定正确的关联边类型
		refKind := classifyReferenceTarget(fromNode, target)
		if refKind == "" {
			// 空字符串表示该目标不应生成引用边（如 import 节点）
			continue
		}
		// 去重：若 (from, to) 已存在 EdgeCalls 边，则跳过 references 边
		// calls 语义精度高于 references（调用是引用的子集），保留更精确的 Kind
		if refKind == basetypes.EdgeReferences &&
			enrich.FindMatchingEdge(g, fromNode.ID, target.ID, basetypes.EdgeCalls) != nil {
			continue
		}
		existing := enrich.FindMatchingEdge(g, fromNode.ID, target.ID, refKind)
		if existing != nil {
			if basetypes.OriginRank(existing.Origin) < basetypes.OriginRank(basetypes.OriginLSPResolved) {
				enrich.ConfirmEdge(existing, p.Name())
				result.EdgesConfirmed++
			}
			continue
		}
		enrich.AddSemanticEdge(g, fromNode.ID, target.ID, refKind, refPath, refLine, p.Name())
		result.EdgesAdded++
	}
	if confirmed {
		enrich.ConfirmEdge(edge, p.Name())
		result.EdgesConfirmed++
	}
}

// classifyReferenceTarget 根据引用目标节点类型，分拣正确的 EdgeKind。
//
// 分类规则（按优先级）：
//   - KindImport   → "" (跳过，导入是文件级关系，不应作为函数级引用)
//   - KindLocal    → EdgeReads  (局部变量使用为读取)
//   - KindMethod → KindType/KindInterface 且 ID 前缀匹配 → EdgeMemberOf
//   - 其他         → EdgeReferences (类型、函数等通用符号引用)
//
// 设计原理：LSP textDocument/references 返回的是"符号使用位置"列表，不携带语义关系类型。
// 本函数对目标节点做静态分类，将无类型的"使用位置"映射为有语义含义的图边类型。
// 局限性：无法区分 reads/writes（需要数据流分析），无法区分 import 的 caller/callee 关系。
func classifyReferenceTarget(fromNode, target *basetypes.Node) basetypes.EdgeKind {
	if target == nil {
		return ""
	}
	// 导入节点：导入是文件级关系（EdgeContains），不应作为函数/方法级引用边出现。
	// 跳过有助于减少图谱中的 import 类噪音边。
	if target.Kind == basetypes.KindImport {
		return ""
	}
	// 局部变量：函数内声明的变量被读取（LSP references 不携带 read/write 语义，统一归为 reads）
	if target.Kind == basetypes.KindLocal {
		return basetypes.EdgeReads
	}
	// 方法引用接收者类型：方法作为类型的成员，其内部对类型本身的引用属于 member_of
	// 例：InterfaceImpl.Run → InterfaceImpl（Run 是 InterfaceImpl 的方法）
	if fromNode != nil &&
		fromNode.Kind == basetypes.KindMethod &&
		(target.Kind == basetypes.KindType || target.Kind == basetypes.KindInterface) &&
		(strings.HasPrefix(fromNode.ID, target.ID+".") || strings.HasPrefix(fromNode.ID, target.ID+"#")) {
		return basetypes.EdgeMemberOf
	}
	// 默认：通用符号引用（类型、函数、接口等）
	return basetypes.EdgeReferences
}

// hierarchyCallLine 根据调用范围确定目标行号。
func hierarchyCallLine(ranges []lspclient.Range, fallback int) int {
	if len(ranges) == 0 {
		return fallback
	}
	line := ranges[0].Start.Line + 1
	if line <= 0 {
		return fallback
	}
	return line
}

// addOverrideEdges 批量生成子类方法指向父类同名方法的 EdgeOverrides 重写边。
// 通过 EdgeMemberOf 反向查找父类所有方法，仅匹配同名方法。
func addOverrideEdges(g graph_store.Store, child, parent *basetypes.Node, provider, origin string, result *semtypes.EnrichResult) {
	if child == nil || parent == nil || child.ID == parent.ID {
		return
	}
	parentMethods := map[string]*basetypes.Node{}
	for _, e := range g.GetInEdges(parent.ID) {
		if e.Kind != basetypes.EdgeMemberOf {
			continue
		}
		m := g.GetNode(e.From)
		if m == nil || m.Kind != basetypes.KindMethod {
			continue
		}
		parentMethods[m.Name] = m
	}
	if len(parentMethods) == 0 {
		return
	}
	for _, e := range g.GetInEdges(child.ID) {
		if e.Kind != basetypes.EdgeMemberOf {
			continue
		}
		m := g.GetNode(e.From)
		if m == nil || m.Kind != basetypes.KindMethod {
			continue
		}
		pm, ok := parentMethods[m.Name]
		if !ok || pm.ID == m.ID {
			continue
		}
		existing := enrich.FindMatchingEdge(g, m.ID, pm.ID, basetypes.EdgeOverrides)
		if existing != nil {
			if basetypes.OriginRank(existing.Origin) < basetypes.OriginRank(origin) {
				enrich.ConfirmEdge(existing, provider)
				existing.Origin = origin
				if result != nil {
					result.EdgesConfirmed++
				}
			}
			continue
		}
		ed := enrich.AddSemanticEdge(g, m.ID, pm.ID, basetypes.EdgeOverrides, m.FilePath, m.StartLine, provider)
		if ed != nil {
			ed.Origin = origin
		}
		if result != nil {
			result.EdgesAdded++
		}
	}
}
