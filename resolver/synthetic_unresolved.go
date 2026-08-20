package resolver

import (
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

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
		IsResolved: true,
	}
	source := basetypes.SourceUnknown
	nodeID := toNode.ToNodeID()
	if ctx.nodeByID[nodeID] == nil {
		meta := syntheticNodeMeta(source, map[string]any{
			basetypes.MetaSpeculative:    true,
			basetypes.MetaResolverReason: basetypes.ResolverReasonCrossFileOrDynamic,
		})
		node := &basetypes.Node{
			ID:       nodeID,
			Kind:     nodeKind,
			Name:     targetName,
			TypeName: tn.TypeName,
			PkgName:  tn.PkgName,
			ScopeID:  tn.ScopeID,
			Language: language,
			Meta:     meta,
		}
		fallback := ctx.nodeByID[e.From]
		if fallback == nil {
			fallback = ctx.fileByPath[filepathKey(e.SourceFile)]
		}
		registry, _ := r.graph.(graph_store.ScopeRegistry)
		if err := graph_store.PopulateNodeScopeContext(ctx.context, registry, node, fallback); err != nil {
			return false
		}
		if err := r.graph.AddNodeContext(ctx.context, node); err != nil {
			return false
		}
		nodeID = node.ID
		ctx.nodeByID[nodeID] = node
	}
	e.To = nodeID
	e.Source = source
	e.Confidence = ConfidenceDynamicFallback
	e.Origin = basetypes.OriginASTInferred
	markSyntheticEdge(e, basetypes.ResolverReasonCrossFileOrDynamic)
	annotateSyntheticCandidates(ctx, e, targetName, nodeKind)
	return true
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
	annotateCandidateMeta(edge, candidates, "synthetic_unresolved_candidates")
}

func filepathKey(path string) string {
	return canonicalGraphPath(path)
}
