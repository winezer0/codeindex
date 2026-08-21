package resolver

import "github.com/winezer0/parser/basetypes"

// upgradeWeakOrigin promotes a concrete edge when a later resolver pass has
// stronger structural evidence than the original text/name match. It never
// changes the target of a synthetic edge; synthetic targets remain inferred
// until a separate exact binding can identify their concrete declaration.
func upgradeWeakOrigin(ctx *ResolverContext, edge *basetypes.Edge) bool {
	if ctx == nil || edge == nil || edge.Origin != basetypes.OriginTextMatched {
		return false
	}
	if edge.Kind == basetypes.EdgeArgOf && hasStrongCallsiteEvidence(ctx, edge) {
		setInferredOrigin(edge, "arg_of_callsite")
		return true
	}
	target := ctx.nodeByID[edge.To]
	if target == nil {
		return false
	}
	if isBuiltinNode(target) || isSyntheticNode(target) {
		setInferredOrigin(edge, "materialized_target")
		return true
	}
	if edge.Kind == basetypes.EdgeCalls && concreteCallHasStructuralEvidence(ctx, edge, target) {
		edge.Origin = basetypes.OriginASTResolved
		if edge.Confidence < ConfidenceReceiverType {
			edge.Confidence = ConfidenceReceiverType
		}
		setResolverReason(edge, "structural_target")
		return true
	}
	return false
}

func isBuiltinNode(node *basetypes.Node) bool {
	if node == nil || node.Meta == nil {
		return false
	}
	builtin, _ := node.Meta[basetypes.MetaBuiltin].(bool)
	return builtin
}

func isSyntheticNode(node *basetypes.Node) bool {
	if node == nil || node.Meta == nil {
		return false
	}
	synthetic, _ := node.Meta[basetypes.MetaSynthetic].(bool)
	return synthetic
}

func setInferredOrigin(edge *basetypes.Edge, reason string) {
	if edge == nil {
		return
	}
	edge.Origin = basetypes.OriginASTInferred
	if edge.Confidence < ConfidenceRepositoryFallback {
		edge.Confidence = ConfidenceRepositoryFallback
	}
	setResolverReason(edge, reason)
}

func setResolverReason(edge *basetypes.Edge, reason string) {
	if edge == nil || reason == "" {
		return
	}
	if edge.Meta == nil {
		edge.Meta = make(map[string]any)
	}
	if _, exists := edge.Meta[basetypes.MetaResolverReason]; !exists {
		edge.Meta[basetypes.MetaResolverReason] = reason
	}
}

func concreteCallHasStructuralEvidence(ctx *ResolverContext, edge *basetypes.Edge, target *basetypes.Node) bool {
	if ctx == nil || edge == nil || target == nil || target.Kind != basetypes.KindMethod || target.FilePath == "" {
		return false
	}
	caller := ctx.nodeByID[edge.From]
	if caller == nil || caller.ScopeID == "" || target.ScopeID == "" || caller.ScopeID != target.ScopeID {
		return false
	}
	receiverType := edgeReceiverType(edge)
	if receiverType != "" {
		return simpleTypeName(target.TypeName) == receiverType || receiverHasAncestor(ctx, receiverType, simpleTypeName(target.TypeName), map[string]bool{})
	}
	if caller.Kind != basetypes.KindMethod || caller.TypeName == "" {
		return false
	}
	callerType := simpleTypeName(caller.TypeName)
	targetType := simpleTypeName(target.TypeName)
	return callerType == targetType || receiverHasAncestor(ctx, callerType, targetType, map[string]bool{})
}

func hasStrongCallsiteEvidence(ctx *ResolverContext, edge *basetypes.Edge) bool {
	if ctx == nil || edge == nil {
		return false
	}
	for _, candidate := range ctx.edges {
		if candidate == nil || candidate == edge || candidate.Kind != basetypes.EdgeCalls {
			continue
		}
		if candidate.SourceFile == edge.SourceFile && candidate.Line == edge.Line && candidate.Origin != basetypes.OriginTextMatched {
			return true
		}
	}
	return false
}
