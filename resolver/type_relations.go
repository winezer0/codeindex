package resolver

import (
	"path"
	"sort"
	"strings"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

func (ctx *ResolverContext) buildTypeRelationIndex(g graph_store.ContextReader) error {
	edges, err := graph_store.ReadAllEdgesStrict(ctx.context, g)
	if err != nil {
		return err
	}
	for _, edge := range edges {
		if edge == nil || (!isTypeRelationEdge(edge.Kind) && !isGoEmbeddedMethodRelation(ctx, edge)) {
			continue
		}
		child := typeNameFromNode(ctx.nodeByID[edge.From])
		parent := typeNameFromEdgeTarget(ctx, edge.To)
		if edge.Kind == basetypes.EdgeComposes {
			parent = embeddedTypeName(ctx, edge.To)
		}
		if child == "" || parent == "" {
			continue
		}
		ctx.addTypeParent(child, parent)
	}
	return nil
}

// isGoEmbeddedMethodRelation identifies Go struct embedding edges that participate in method lookup.
func isGoEmbeddedMethodRelation(ctx *ResolverContext, edge *basetypes.Edge) bool {
	if ctx == nil || edge == nil || edge.Kind != basetypes.EdgeComposes {
		return false
	}
	owner := ctx.nodeByID[edge.From]
	if owner == nil || owner.Kind != basetypes.KindType || owner.Language != basetypes.LanguageGo {
		return false
	}
	if target := ctx.nodeByID[edge.To]; target != nil {
		return target.Kind == basetypes.KindField && target.Language == basetypes.LanguageGo
	}
	target := basetypes.ParseUnifiedNodeID(edge.To)
	return target.Language == basetypes.LanguageGo && target.NodeKind == basetypes.KindType
}

// embeddedTypeName extracts the embedded type from a Go field node or unresolved type target.
func embeddedTypeName(ctx *ResolverContext, to string) string {
	if node := ctx.nodeByID[to]; node != nil && node.Kind == basetypes.KindField {
		if node.Name != "" {
			return simpleTypeName(node.Name)
		}
		if node.Meta != nil {
			if fieldType, ok := node.Meta[basetypes.MetaFieldType].(string); ok {
				return simpleTypeName(strings.TrimLeft(strings.TrimSpace(fieldType), "*"))
			}
		}
	}
	return typeNameFromEdgeTarget(ctx, to)
}

func (ctx *ResolverContext) addTypeParent(child, parent string) {
	child = simpleTypeName(child)
	parent = simpleTypeName(parent)
	if child == "" || parent == "" || child == parent {
		return
	}
	parents := ctx.typeParents[child]
	if parents == nil {
		parents = map[string]struct{}{}
		ctx.typeParents[child] = parents
	}
	parents[parent] = struct{}{}
}

func isTypeRelationEdge(kind basetypes.EdgeKind) bool {
	return kind == basetypes.EdgeExtends || kind == basetypes.EdgeImplements
}

func typeNameFromNode(node *basetypes.Node) string {
	if node == nil {
		return ""
	}
	if node.TypeName != "" {
		return simpleTypeName(node.TypeName)
	}
	return simpleTypeName(node.Name)
}

func typeNameFromEdgeTarget(ctx *ResolverContext, to string) string {
	if node := ctx.nodeByID[to]; node != nil {
		return typeNameFromNode(node)
	}
	target := basetypes.ParseUnifiedNodeID(to)
	if target.TypeName != "" {
		return simpleTypeName(target.TypeName)
	}
	if target.Name == "" && target.PkgName != "" {
		return simpleTypeName(target.PkgName)
	}
	return simpleTypeName(target.Name)
}

func (r *Resolver) resolveTypeRelation(ctx *ResolverContext, e *basetypes.Edge, targetName string) bool {
	candidates := typeRelationCandidates(ctx.nodesByName[targetName], e.Kind)
	if len(candidates) == 0 {
		return false
	}
	sort.SliceStable(candidates, func(i, j int) bool { return candidates[i].ID < candidates[j].ID })
	if candidate := relationCandidateInReachableDir(ctx, e, candidates); candidate != nil {
		setResolvedTypeRelation(e, candidate, 0.9)
		ctx.addTypeParent(typeNameFromNode(ctx.nodeByID[e.From]), typeNameFromNode(candidate))
		return true
	}
	if len(candidates) == 1 {
		setResolvedTypeRelation(e, candidates[0], 0.75)
		ctx.addTypeParent(typeNameFromNode(ctx.nodeByID[e.From]), typeNameFromNode(candidates[0]))
		return true
	}
	return false
}

func typeRelationCandidates(nodes []*basetypes.Node, kind basetypes.EdgeKind) []*basetypes.Node {
	out := make([]*basetypes.Node, 0, len(nodes))
	for _, node := range nodes {
		if node == nil || !typeRelationKindMatches(node.Kind, kind) {
			continue
		}
		out = append(out, node)
	}
	return out
}

func typeRelationKindMatches(nodeKind basetypes.NodeKind, edgeKind basetypes.EdgeKind) bool {
	if nodeKind == basetypes.KindType {
		return true
	}
	return edgeKind == basetypes.EdgeImplements && nodeKind == basetypes.KindInterface
}

func relationCandidateInReachableDir(ctx *ResolverContext, e *basetypes.Edge, candidates []*basetypes.Node) *basetypes.Node {
	callerFile := canonicalGraphPath(e.SourceFile)
	if callerFile == "" {
		callerFile = canonicalGraphPath(callerFilePath(ctx.nodeByID[e.From], e))
	}
	dirs := ctx.reachableDirsByFile[callerFile]
	for _, candidate := range candidates {
		if candidate == nil || candidate.FilePath == "" {
			continue
		}
		dir := path.Dir(canonicalGraphPath(candidate.FilePath))
		if _, ok := dirs[dir]; ok {
			return candidate
		}
	}
	return nil
}

func setResolvedTypeRelation(edge *basetypes.Edge, target *basetypes.Node, confidence float64) {
	edge.To = target.ID
	edge.Confidence = confidence
	edge.Origin = basetypes.OriginASTResolved
}

func (r *Resolver) removeDuplicateResolvedTypeEdge(ctx *ResolverContext, e *basetypes.Edge) bool {
	if e == nil || !isTypeRelationEdge(e.Kind) || !basetypes.IsUnresolvedTarget(e.To) {
		return false
	}
	targetName := typeNameFromEdgeTarget(ctx, e.To)
	if targetName == "" || !r.hasResolvedRelationTarget(ctx, e, targetName) {
		return false
	}
	removed, err := r.graph.RemoveEdgeContext(ctx.context, e.From, e.To, e.Kind)
	return err == nil && removed
}

func (r *Resolver) hasResolvedRelationTarget(ctx *ResolverContext, edge *basetypes.Edge, targetName string) bool {
	edges, err := graph_store.ReadOutEdgesStrict(ctx.context, r.graph, edge.From)
	if err != nil {
		return false
	}
	for _, other := range edges {
		if other == nil || other == edge || other.Kind != edge.Kind || basetypes.IsUnresolvedTarget(other.To) {
			continue
		}
		if typeNameFromEdgeTarget(ctx, other.To) == targetName {
			return true
		}
	}
	return false
}
