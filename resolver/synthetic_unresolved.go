package resolver

import "github.com/winezer0/parser/basetypes"

func (r *Resolver) resolveSyntheticUnresolved(e *basetypes.Edge, tn basetypes.ToNode, targetName string) bool {
	if !syntheticEligibleEdge(e.Kind) || targetName == "" {
		return false
	}
	language := tn.Language
	if language == "" {
		language = resolverCallerLanguage(r.graph, e.From)
	}
	nodeKind := syntheticNodeKind(e.Kind, tn.NodeKind)
	toNode := basetypes.ToNode{
		NodeKind:   nodeKind,
		Name:       targetName,
		TypeName:   tn.TypeName,
		Method:     tn.Method,
		PkgName:    tn.PkgName,
		Language:   language,
		ArgCount:   tn.ArgCount,
		IsResolved: true,
	}
	source := basetypes.SourceUnknown
	nodeID := toNode.ToNodeID()
	if r.graph.GetNode(nodeID) == nil {
		meta := syntheticNodeMeta(source, map[string]any{
			basetypes.MetaSpeculative:    true,
			basetypes.MetaResolverReason: basetypes.ResolverReasonCrossFileOrDynamic,
		})
		r.graph.AddNode(&basetypes.Node{
			ID:       nodeID,
			Kind:     nodeKind,
			Name:     targetName,
			TypeName: tn.TypeName,
			PkgName:  tn.PkgName,
			Language: language,
			Meta:     meta,
		})
	}
	e.To = nodeID
	e.Source = source
	e.Confidence = ConfidenceDynamicFallback
	e.Origin = basetypes.OriginASTInferred
	markSyntheticEdge(e, basetypes.ResolverReasonCrossFileOrDynamic)
	return true
}

func markSyntheticEdge(edge *basetypes.Edge, reason string) {
	if edge.Meta == nil {
		edge.Meta = make(map[string]any)
	}
	edge.Meta[basetypes.MetaSynthetic] = true
	edge.Meta[basetypes.MetaSpeculative] = true
	edge.Meta[basetypes.MetaResolverReason] = reason
}

func syntheticEligibleEdge(kind basetypes.EdgeKind) bool {
	switch kind {
	case basetypes.EdgeReads, basetypes.EdgeArgOf, basetypes.EdgeAnnotated, basetypes.EdgeComposes:
		return true
	default:
		return false
	}
}

func syntheticNodeKind(edgeKind basetypes.EdgeKind, targetKind basetypes.NodeKind) basetypes.NodeKind {
	if targetKind != "" {
		return targetKind
	}
	switch edgeKind {
	case basetypes.EdgeReads:
		return basetypes.KindField
	case basetypes.EdgeAnnotated:
		return basetypes.KindType
	case basetypes.EdgeComposes:
		return basetypes.KindType
	default:
		return basetypes.KindFunction
	}
}
