package resolver

import "github.com/winezer0/parser/basetypes"

func (r *Resolver) resolveSyntheticUnresolved(ctx *ResolverContext, e *basetypes.Edge, tn basetypes.ToNode, targetName string) bool {
	if !syntheticEligibleEdge(e.Kind) || targetName == "" {
		return false
	}
	if ctx == nil {
		return false
	}
	language := tn.Language
	if language == "" {
		if caller := ctx.nodeByID[e.From]; caller != nil {
			language = caller.Language
		}
	}
	inheritSyntheticContext(ctx, e, &tn, &language)
	nodeKind := syntheticNodeKind(e.Kind, tn.NodeKind)
	toNode := basetypes.ToNode{
		NodeKind:   nodeKind,
		Name:       targetName,
		TypeName:   tn.TypeName,
		Method:     tn.Method,
		PkgName:    tn.PkgName,
		ScopeID:    tn.ScopeID,
		Language:   language,
		ArgCount:   tn.ArgCount,
		IsResolved: false,
	}
	source := basetypes.SourceUnknown
	newTo := toNode.ToNodeID()
	queueResolverRetarget(ctx, e, newTo)
	if e.To != newTo {
		return false
	}
	e.Source = source
	e.Origin = syntheticOrigin(e.Kind)
	markSyntheticEdge(e, syntheticResolverReason(e.Kind))
	annotateSyntheticCandidates(ctx, e, targetName, nodeKind)
	return true
}

// syntheticOrigin classifies unresolved synthetic edges by evidence shape rather than provider identity.
func syntheticOrigin(kind basetypes.EdgeKind) string {
	if kind == basetypes.EdgeReads {
		return basetypes.OriginSpeculative
	}
	return basetypes.OriginASTInferredFallback
}

// syntheticResolverReason explains whether an unresolved synthetic edge is dynamic or structurally incomplete.
func syntheticResolverReason(kind basetypes.EdgeKind) string {
	if kind == basetypes.EdgeReads {
		return basetypes.ResolverReasonCrossFileOrDynamic
	}
	return basetypes.ResolverReasonUnresolvedTarget
}

func (r *Resolver) resolveSyntheticTypeRelation(ctx *ResolverContext, e *basetypes.Edge, tn basetypes.ToNode, targetName string) bool {
	tn.NodeKind = syntheticTypeRelationNodeKind(e.Kind, tn.NodeKind)
	return r.resolveSyntheticUnresolved(ctx, e, tn, targetName)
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
	case basetypes.EdgeReads, basetypes.EdgeArgOf, basetypes.EdgeAnnotated,
		basetypes.EdgeComposes, basetypes.EdgeExtends, basetypes.EdgeImplements:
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

func syntheticTypeRelationNodeKind(edgeKind basetypes.EdgeKind, targetKind basetypes.NodeKind) basetypes.NodeKind {
	if targetKind != "" {
		return targetKind
	}
	if edgeKind == basetypes.EdgeImplements {
		return basetypes.KindInterface
	}
	return basetypes.KindType
}

func inheritSyntheticContext(ctx *ResolverContext, e *basetypes.Edge, tn *basetypes.ToNode, language *string) {
	if ctx == nil || e == nil || tn == nil {
		return
	}
	if caller := ctx.nodeByID[e.From]; caller != nil {
		inheritSyntheticNodeContext(tn, language, caller)
		return
	}
	if file := ctx.fileByPath[filepathKey(e.SourceFile)]; file != nil {
		inheritSyntheticNodeContext(tn, language, file)
	}
}

func inheritSyntheticNodeContext(tn *basetypes.ToNode, language *string, node *basetypes.Node) {
	if node == nil {
		return
	}
	if tn.PkgName == "" {
		tn.PkgName = pkgName(node)
	}
	if tn.ScopeID == "" {
		tn.ScopeID = node.ScopeID
	}
	if language != nil && *language == "" {
		*language = node.Language
	}
}

func annotateSyntheticCandidates(ctx *ResolverContext, edge *basetypes.Edge, name string, kind basetypes.NodeKind) {
	if ctx == nil || edge == nil || name == "" {
		return
	}
	candidates := make([]*basetypes.Node, 0, len(ctx.nodesByName[name]))
	for _, candidate := range ctx.nodesByName[name] {
		if candidate == nil {
			continue
		}
		if kind != "" && candidate.Kind != kind {
			continue
		}
		candidates = append(candidates, candidate)
	}
	if len(candidates) == 0 {
		return
	}
	annotateCandidateMeta(edge, candidates, "synthetic_unresolved_candidates")
}

func filepathKey(path string) string {
	return canonicalGraphPath(path)
}
