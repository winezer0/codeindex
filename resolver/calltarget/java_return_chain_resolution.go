package calltarget

import (
	"strings"

	"github.com/winezer0/parser/basetypes"
)

// javaReturnChainMarked identifies facts tied to an earlier Java invocation.
func javaReturnChainMarked(edge *basetypes.Edge) bool {
	if edge == nil || edgeLanguage(edge) != basetypes.LanguageJava || edge.Meta == nil {
		return false
	}
	// Exact receiver values use the shared return-binding resolver. The legacy
	// site-only path cannot distinguish nested invocations with the same start.
	if edge.Kind == basetypes.EdgeCalls && len(basetypes.CallReceiverValues(edge.Meta)) > 0 {
		return false
	}
	site, _ := edge.Meta[basetypes.MetaReceiverCallSite].(string)
	return site != ""
}

// javaReturnChainCall finds one resolved invocation in the same callable and source site.
func javaReturnChainCall(ctx *ResolverContext, edge *basetypes.Edge) *basetypes.Node {
	if ctx == nil || !javaReturnChainMarked(edge) {
		return nil
	}
	site, _ := edge.Meta[basetypes.MetaReceiverCallSite].(string)
	parts := strings.Split(site, "\x00")
	if len(parts) < 3 {
		return nil
	}
	suffix := strings.Join(parts[len(parts)-3:], "\x00")
	owner := edge.From
	if edge.Kind == basetypes.EdgeArgOf {
		owner, _ = edge.Meta[basetypes.MetaCallerCallable].(string)
	}
	var found *basetypes.Node
	for _, call := range ctx.edges {
		if call == nil || call.Kind != basetypes.EdgeCalls || call.From != owner || !basetypes.IsResolvedTarget(call.To) || javaReturnChainMarked(call) {
			continue
		}
		callSite, _ := call.Meta[basetypes.MetaCallSiteID].(string)
		if !strings.HasSuffix(callSite, suffix) {
			continue
		}
		candidate := ctx.nodeByID[call.To]
		if candidate == nil || candidate.Kind != basetypes.KindMethod || found != nil {
			return nil
		}
		found = candidate
	}
	return found
}

// javaReturnChainType selects one in-scope declaration by exact return type.
func javaReturnChainType(ctx *ResolverContext, method *basetypes.Node, raw string) *basetypes.Node {
	if ctx == nil || method == nil || raw == "" || strings.ContainsAny(raw, "<>[]? ") {
		return nil
	}
	name := raw[strings.LastIndex(raw, ".")+1:]
	var found *basetypes.Node
	for _, candidate := range ctx.nodesByName[name] {
		if candidate == nil || candidate.Kind != basetypes.KindType || !javaSameGraphScope(method, candidate) {
			continue
		}
		if strings.Contains(raw, ".") {
			if candidate.PkgName+"."+candidate.Name != raw {
				continue
			}
		} else if candidate.PkgName != method.PkgName {
			continue
		}
		if found != nil {
			return nil
		}
		found = candidate
	}
	return found
}

// javaReturnChainMember selects a uniquely declared and visible field.
func javaReturnChainMember(ctx *ResolverContext, caller, owner *basetypes.Node, name string) *basetypes.Node {
	field, declared := javaDeclaredMemberField(ctx, owner, name)
	if !declared || field == nil || !javaSameGraphScope(caller, field) ||
		!javaInheritedFieldVisible(field, caller.PkgName == owner.PkgName) {
		return nil
	}
	return field
}

// javaReturnChainReceiver follows the resolved call return and declared fields.
func javaReturnChainReceiver(ctx *ResolverContext, edge *basetypes.Edge) *basetypes.Node {
	method := javaReturnChainCall(ctx, edge)
	if method == nil {
		return nil
	}
	returnType, _ := method.Meta[basetypes.MetaReturnType].(string)
	current := javaReturnChainType(ctx, method, returnType)
	callerID := edge.From
	if edge.Kind == basetypes.EdgeArgOf {
		callerID, _ = edge.Meta[basetypes.MetaCallerCallable].(string)
	}
	caller := ctx.nodeByID[callerID]
	if current == nil || caller == nil {
		return nil
	}
	path, _ := edge.Meta[basetypes.MetaReceiverFieldPath].(string)
	if path == "" {
		return current
	}
	for _, name := range strings.Split(path, ".") {
		field := javaReturnChainMember(ctx, caller, current, name)
		if field == nil {
			return nil
		}
		raw, _ := field.Meta[basetypes.MetaFieldType].(string)
		current = javaReturnChainType(ctx, field, raw)
		if current == nil {
			return nil
		}
	}
	return current
}

// javaReturnChainField selects the final member from a proven receiver type.
func javaReturnChainField(ctx *ResolverContext, edge *basetypes.Edge, name string) *basetypes.Node {
	receiver := javaReturnChainReceiver(ctx, edge)
	callerID := edge.From
	if edge.Kind == basetypes.EdgeArgOf {
		callerID, _ = edge.Meta[basetypes.MetaCallerCallable].(string)
	}
	if receiver == nil || ctx.nodeByID[callerID] == nil {
		return nil
	}
	return javaReturnChainMember(ctx, ctx.nodeByID[callerID], receiver, name)
}

// resolveJavaReturnChainEdge confirms a field or method after the supplying call resolves.
func (r *Resolver) resolveJavaReturnChainEdge(ctx *ResolverContext, edge *basetypes.Edge) (bool, error) {
	if !javaReturnChainMarked(edge) || basetypes.IsResolvedTarget(edge.To) {
		return false, nil
	}
	name := toNodeSymbolName(basetypes.ToNodeFromID(edge.To))
	switch edge.Kind {
	case basetypes.EdgeReads, basetypes.EdgeWrites:
		if field := javaReturnChainField(ctx, edge, name); field != nil {
			return applyResolvedDecision(ctx, edge, field, basetypes.EvidenceModuleBinding, basetypes.OriginASTResolved, basetypes.ResolverReasonResolvedTarget), nil
		}
	case basetypes.EdgeCalls:
		receiver := javaReturnChainReceiver(ctx, edge)
		if receiver == nil {
			return false, nil
		}
		var target *basetypes.Node
		for _, candidate := range ctx.nodesByName[name] {
			if candidate == nil || candidate.Kind != basetypes.KindMethod || !javaSameGraphScope(receiver, candidate) ||
				!javaReturnChainMethodMember(ctx, candidate, receiver) {
				continue
			}
			if target != nil {
				return false, nil
			}
			target = candidate
		}
		if target != nil {
			return applyResolvedDecision(ctx, edge, target, basetypes.EvidenceReceiverType|basetypes.EvidenceModuleBinding, basetypes.OriginASTResolved, basetypes.ResolverReasonResolvedTarget), nil
		}
	}
	return false, nil
}

// javaReturnChainMethodMember requires an exact declaration ownership edge.
func javaReturnChainMethodMember(ctx *ResolverContext, method, owner *basetypes.Node) bool {
	if ctx == nil || method == nil || owner == nil {
		return false
	}
	for _, edge := range ctx.outEdgesByNode[method.ID] {
		if edge != nil && edge.Kind == basetypes.EdgeMemberOf && edge.To == owner.ID {
			return true
		}
	}
	return false
}
