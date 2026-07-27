package resolver

import "github.com/winezer0/parser/basetypes"

func (r *Resolver) resolveSyntheticUnresolved(ctx *ResolverContext, e *basetypes.Edge, tn basetypes.ToNode, targetName string) bool {
	if !syntheticEligibleEdge(e.Kind) || targetName == "" {
		return false
	}
	language := tn.Language
	if language == "" {
		language = resolverCallerLanguage(r.graph, e.From)
	}
	nodeKind := syntheticNodeKind(e.Kind, tn.NodeKind)

	// When PkgName is empty, try to reuse an existing resolved node with the same name
	// that already carries PkgName information, to avoid creating hollow synthetic nodes.
	if tn.PkgName == "" && ctx != nil {
		if existing := findBestResolvedNode(ctx, targetName, nodeKind, tn.Method); existing != nil {
			e.To = existing.ID
			e.Source = basetypes.SourceUnknown
			e.Confidence = ConfidenceDynamicFallback
			e.Origin = basetypes.OriginASTInferred
			markSyntheticEdge(e, basetypes.ResolverReasonCrossFileOrDynamic)
			return true
		}
	}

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

// findBestResolvedNode searches for an existing resolved node with the given name and kind
// that carries PkgName information. For method nodes, it also tries to match by Method hint.
// This avoids creating hollow synthetic nodes with empty PkgName when a richer node already exists.
func findBestResolvedNode(ctx *ResolverContext, name string, kind basetypes.NodeKind, methodHint string) *basetypes.Node {
	candidates := ctx.nodesByName[name]
	if len(candidates) == 0 {
		return nil
	}
	var best *basetypes.Node
	for _, c := range candidates {
		if c == nil || c.PkgName == "" {
			continue
		}
		if kind != "" && c.Kind != kind {
			continue
		}
		// Prefer method match when hint is available
		if methodHint != "" {
			if m, ok := c.Meta[basetypes.MetaMethod].(string); ok && m == methodHint {
				return c
			}
		}
		if best == nil {
			best = c
		}
	}
	return best
}
