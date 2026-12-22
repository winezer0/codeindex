package calltarget

import "github.com/winezer0/parser/basetypes"

// supersedeInterfaceCallAtSite removes a stale LSP edge to the interface declaration
// when the same call occurrence has a proven concrete receiver target.
func (ctx *ResolverContext) supersedeInterfaceCallAtSite(interfaceMethod *basetypes.Node, call *basetypes.Edge) {
	if ctx == nil || call == nil || call.Kind != basetypes.EdgeCalls || interfaceMethod == nil || interfaceMethod.Kind != basetypes.KindMethod ||
		call.From == "" || call.SourceFile == "" || call.Line <= 0 || call.SourceCol <= 0 {
		return
	}
	site := callsiteKey{file: canonicalGraphPath(call.SourceFile), line: call.Line}
	if site.file == "" {
		return
	}
	callSite, _ := call.Meta[basetypes.MetaCallSiteID].(string)
	occurrence, _ := call.Meta[basetypes.MetaOccurrenceID].(string)
	for _, sibling := range ctx.callsBySite[site] {
		if sibling == nil || sibling == call || sibling.Kind != basetypes.EdgeCalls || sibling.From != call.From ||
			sibling.To != interfaceMethod.ID || sibling.Origin != basetypes.OriginLSPResolved || sibling.SourceCol != call.SourceCol ||
			canonicalGraphPath(sibling.SourceFile) != site.file || sibling.Line != call.Line {
			continue
		}
		if siblingSite, _ := sibling.Meta[basetypes.MetaCallSiteID].(string); callSite != "" && siblingSite != "" && callSite != siblingSite {
			continue
		}
		if siblingOccurrence, _ := sibling.Meta[basetypes.MetaOccurrenceID].(string); occurrence != "" && siblingOccurrence != "" && occurrence != siblingOccurrence {
			continue
		}
		if ctx.supersededInterfaceCallKeys == nil {
			ctx.supersededInterfaceCallKeys = make(map[basetypes.EdgeKey]struct{})
		}
		ctx.supersededInterfaceCallKeys[basetypes.EdgeKeyOf(sibling)] = struct{}{}
	}
}

// supersedeResolvedInterfaceCalls removes late abstract LSP calls already replaced by exact typed targets.
func (ctx *ResolverContext) supersedeResolvedInterfaceCalls() {
	if ctx == nil {
		return
	}
	for _, call := range ctx.edges {
		if !hasExactConcreteReceiverTarget(ctx, call) {
			continue
		}
		target := ctx.nodeByID[call.To]
		site := callsiteKey{file: canonicalGraphPath(call.SourceFile), line: call.Line}
		for _, sibling := range ctx.callsBySite[site] {
			if sibling == nil || sibling == call || sibling.Kind != basetypes.EdgeCalls || sibling.Origin != basetypes.OriginLSPResolved ||
				sibling.From != call.From || sibling.SourceCol != call.SourceCol || canonicalGraphPath(sibling.SourceFile) != site.file || sibling.Line != call.Line {
				continue
			}
			declaration := ctx.nodeByID[sibling.To]
			if declaration == nil || declaration.Kind != basetypes.KindMethod || declaration.Name != target.Name || !isInterfaceMethod(ctx, declaration) {
				continue
			}
			ctx.supersedeInterfaceCallAtSite(declaration, call)
		}
	}
}

// hasExactConcreteReceiverTarget recognizes only resolved calls with stable typed receiver proof.
func hasExactConcreteReceiverTarget(ctx *ResolverContext, edge *basetypes.Edge) bool {
	if ctx == nil || edge == nil || edge.Kind != basetypes.EdgeCalls || edge.Origin != basetypes.OriginASTResolved || edge.Meta == nil ||
		edge.Meta[basetypes.MetaResolverReason] != basetypes.ResolverReasonTypedReceiver ||
		edge.Meta[basetypes.MetaReceiverEvidence] != basetypes.ReceiverEvidenceTyped || edge.Meta[basetypes.MetaReceiverMayVary] == true ||
		len(basetypes.CallReceiverValues(edge.Meta)) != 1 || edge.SourceFile == "" || edge.Line <= 0 || edge.SourceCol <= 0 {
		return false
	}
	target := ctx.nodeByID[edge.To]
	return target != nil && target.Kind == basetypes.KindMethod && !isInterfaceMethod(ctx, target)
}

// isInterfaceMethod checks the persisted method owner instead of relying on names alone.
func isInterfaceMethod(ctx *ResolverContext, method *basetypes.Node) bool {
	if ctx == nil || method == nil || method.Kind != basetypes.KindMethod {
		return false
	}
	for _, edge := range ctx.outEdgesByNode[method.ID] {
		if edge == nil || edge.Kind != basetypes.EdgeMemberOf {
			continue
		}
		if owner := ctx.nodeByID[edge.To]; owner != nil && owner.Kind == basetypes.KindInterface {
			return true
		}
	}
	return false
}
