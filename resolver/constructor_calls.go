package resolver

import (
	"context"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

func (r *Resolver) removeDuplicateConstructorCall(ctx *ResolverContext, e *basetypes.Edge) bool {
	if e == nil || e.Kind != basetypes.EdgeCalls || !basetypes.IsUnresolvedTarget(e.To) {
		return false
	}
	target := basetypes.ParseUnifiedNodeID(e.To)
	if target.Name == "" && target.Method != "" {
		target.Name = target.Method
	}
	if target.NodeKind != basetypes.KindType && !edgeHasBoolMeta(e, basetypes.MetaIsConstructor) {
		return false
	}
	if target.Name == "" {
		return false
	}
	if r.hasResolvedInstantiationTarget(ctx, e, target.Name) {
		removed, err := r.graph.RemoveEdgeContext(ctx.runContext(), e.From, e.To, e.Kind)
		return err == nil && removed
	}
	return r.replaceConstructorCallWithInstantiation(ctx, e, target.Name)
}

func (r *Resolver) replaceConstructorCallWithInstantiation(ctx *ResolverContext, e *basetypes.Edge, targetName string) bool {
	candidate := constructorTypeCandidate(ctx, e, targetName)
	if candidate == nil {
		return false
	}
	removed, err := r.graph.RemoveEdgeContext(ctx.runContext(), e.From, e.To, e.Kind)
	if err != nil || !removed {
		return false
	}
	if err := r.graph.AddEdgeContext(ctx.runContext(), &basetypes.Edge{
		From:       e.From,
		To:         candidate.ID,
		Kind:       basetypes.EdgeInstantiates,
		SourceFile: e.SourceFile,
		Line:       e.Line,
		Source:     e.Source,
		Origin:     basetypes.OriginASTResolved,
		Confidence: ConfidenceReceiverType,
	}); err != nil {
		return false
	}
	return true
}

func constructorTypeCandidate(ctx *ResolverContext, e *basetypes.Edge, targetName string) *basetypes.Node {
	candidates := typeRelationCandidates(ctx.nodesByName[targetName], basetypes.EdgeExtends)
	if candidate := relationCandidateInReachableDir(ctx, e, candidates); candidate != nil {
		return candidate
	}
	if len(candidates) == 1 {
		return candidates[0]
	}
	return nil
}

func (r *Resolver) hasResolvedInstantiationTarget(ctx *ResolverContext, edge *basetypes.Edge, targetName string) bool {
	edges, err := graph_store.ReadOutEdgesStrict(context.Background(), r.graph, edge.From)
	if err != nil {
		return false
	}
	for _, other := range edges {
		if other == nil || other.Kind != basetypes.EdgeInstantiates || other.Line != edge.Line {
			continue
		}
		if typeNameFromEdgeTarget(ctx, other.To) == targetName && !basetypes.IsUnresolvedTarget(other.To) {
			return true
		}
	}
	return false
}
