package lspprovider

import (
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/parser/basetypes"
	"github.com/winezer0/codeindex/semantic/enrich"
	"github.com/winezer0/codeindex/semantic/lspclient"
	"github.com/winezer0/codeindex/semantic/semtypes"
)

// enrichPhaseCallHierarchy 执行调用层级查询阶段：遍历 function/method 节点，升级 stub calls 并补充缺失的 calls 边。
//
// 【已知设计选择】
//
//  1. 函数值引用被记为 calls 边（如 main → execHandler 通过 http.HandleFunc 注册）
//     根因：LSP call hierarchy 协议返回所有调用者/被调用者，不区分直接函数调用与函数值传递。
//     代码中 `http.HandleFunc("/exec", execHandler)` 将 execHandler 作为函数值注册，
//     但 gopls 仍将其记录为主函数的 incoming call → 最终生成 calls 边。
//     这是协议层面的固有限制，不做硬编码过滤（如排除 HandleFunc 类特定函数名），
//     因为这类过滤会随语言/框架变化而失效，且从安全分析角度保留此类引用仍有价值。
//
//  2. 接口派发调用可能产生冗余 calls 边（如 RunByInterface → VulnChild.Run）
//     当调用通过接口类型变量发起时（如 `runner.Run(cmd)`，runner 为 iface.VulnRunner），
//     gopls 的 outgoingCalls 会返回所有实现该接口方法的类型实例。
//     例如 InterfaceImpl 内嵌 VulnChild 且两者均有 Run 方法，gopls 会同时返回两者。
//     运行时目标仅为 InterfaceImpl.Run（Go 方法集不提升嵌入类型的同名方法），
//     但 VulnChild.Run 的边对接口实现遍历分析仍有参考价值。
//     后续可通过以下方案分级处理：
//     方案A：检测调用是否通过接口类型变量 → origin 降级为 lsp_dispatch（置信度 0.85）
//     方案B：检测目标是否有同名方法在更精准的类中 → 追加 dispatched_via 元数据标记
//     方案C：外部分析时按 origin 级别过滤边（lsp_resolved 优先于 lsp_dispatch）
//     当前默认采用 OriginLSPResolved，待方案A/B/C落定后按需调整。
func (p *Provider) enrichPhaseCallHierarchy(g graph_store.Store, loc *nodeLocator, absRoot string, result *semtypes.EnrichResult) {
	for _, n := range g.AllNodes() {
		if n.Kind != basetypes.KindFunction && n.Kind != basetypes.KindMethod {
			continue
		}
		if !p.languageMatches(n.Language) {
			continue
		}
		handle, err := p.AcquireDoc(absRoot, n.FilePath)
		if err != nil {
			continue
		}
		src := p.GetSource(absRoot, n.FilePath)
		col := identifierColumn(src, n.StartLine, n.Name)
		items, err := p.PrepareCallHierarchy(absRoot, n.FilePath, n.StartLine-1, col)
		_ = p.ReleaseDoc(handle)
		if err != nil || len(items) == 0 {
			continue
		}
		for _, item := range items {
			calls, err := p.OutgoingCalls(absRoot, item)
			if err == nil {
				for _, c := range calls {
					p.recordHierarchyCall(g, absRoot, loc, n, c.To, c.FromRanges, true, result)
				}
			}
			incoming, err := p.IncomingCalls(absRoot, item)
			if err == nil {
				for _, ic := range incoming {
					p.recordHierarchyCall(g, absRoot, loc, n, ic.From, ic.FromRanges, false, result)
				}
			}
		}
	}
}

// recordHierarchyCall 将单次调用层级结果写入图。
//
// 过滤规则：
//   - 跳过接口类型节点：LSP call hierarchy 可能将方法所属的接口类型声明作为目标返回，
//     但接口类型本身不可被调用（被调用的是接口上的方法），应过滤 KindInterface 目标
//     以避免产生形如 RunByInterface --calls--> VulnRunner 的无效边。
func (p *Provider) recordHierarchyCall(g graph_store.Store, absRoot string, loc *nodeLocator, n *basetypes.Node, other lspclient.CallHierarchyItem, callRanges []lspclient.Range, asOutgoing bool, result *semtypes.EnrichResult) {
	if loc == nil || n == nil || result == nil {
		return
	}
	otherNode := loc.matchCallHierarchyItem(absRoot, other)
	if otherNode == nil {
		return
	}
	// 接口类型节点不可被调用：接口声明定义的是方法签名，而非可执行实体
	// caller 实际调用的是具体类型实现的接口方法，该关系由 outgoingCalls 的其他条目覆盖
	if otherNode.Kind == basetypes.KindInterface {
		return
	}
	if n.Kind == basetypes.KindInterface {
		return
	}
	from, to := n, otherNode
	if !asOutgoing {
		from, to = otherNode, n
	}
	if from.ID == to.ID {
		return
	}
	edgeLine := hierarchyCallLine(callRanges, from.StartLine)
	existing := enrich.FindMatchingEdge(g, from.ID, to.ID, basetypes.EdgeCalls)
	if existing != nil {
		if basetypes.OriginRank(existing.Origin) < basetypes.OriginRank(basetypes.OriginLSPResolved) {
			enrich.ConfirmEdge(existing, p.Name())
			existing.Origin = basetypes.OriginLSPResolved
			result.EdgesConfirmed++
		}
		return
	}
	upgraded := claimByLineAndName(g, from.ID, basetypes.EdgeCalls, to.ID, edgeLine)
	if upgraded == nil {
		upgraded = claimByExactName(g, from.ID, basetypes.EdgeCalls, to.ID)
	}
	if upgraded != nil {
		enrich.ConfirmEdge(upgraded, p.Name())
		result.EdgesConfirmed++
		return
	}
	enrich.AddSemanticEdge(g, from.ID, to.ID, basetypes.EdgeCalls, from.FilePath, edgeLine, p.Name())
	result.EdgesAdded++
}
