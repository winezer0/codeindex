package resolver

import (
	"path"
	"sort"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/graph/repoutils"
	"github.com/winezer0/parser/basetypes"
)

func (ctx *ResolverContext) buildTypeRelationIndex(g graph_store.ContextReader) error {
	edges, err := graph_store.ReadAllEdgesStrict(ctx.context, g)
	if err != nil {
		return err
	}
	for _, edge := range edges {
		if edge == nil || !isTypeRelationEdge(edge.Kind) {
			continue
		}
		childNode := ctx.nodeByID[edge.From]
		child := typeNameFromNode(childNode)
		parent := typeNameFromEdgeTarget(ctx, edge.To)
		if child == "" || parent == "" {
			continue
		}
		ctx.addTypeParent(child, parent)
		if parentNode := relationTargetNode(ctx, edge, parent, childNode); parentNode != nil {
			ctx.addScopedTypeParent(childNode, parentNode)
		}
	}
	return nil
}

// relationTargetNode resolves a relation endpoint without crossing identity scope.
func relationTargetNode(ctx *ResolverContext, edge *basetypes.Edge, parent string, child *basetypes.Node) *basetypes.Node {
	if ctx == nil || edge == nil || child == nil {
		return nil
	}
	if target := ctx.nodeByID[edge.To]; typeRelationKindMatches(targetKind(target), edge.Kind) && relationScopeAllows(edge, child, target) {
		return target
	}
	candidates := typeRelationCandidates(ctx.nodesByName[simpleTypeName(parent)], edge.Kind)
	var match *basetypes.Node
	for _, candidate := range candidates {
		if !relationScopeAllows(edge, child, candidate) {
			continue
		}
		if match != nil && match.ID != candidate.ID {
			return nil
		}
		match = candidate
	}
	return match
}

func relationScopeAllows(edge *basetypes.Edge, child, parent *basetypes.Node) bool {
	if sameTypeRelationScope(child, parent) {
		return true
	}
	if edge == nil || child == nil || parent == nil || child.ScopeID != "" || parent.ScopeID != "" {
		return false
	}
	target := basetypes.ParseToNode(edge.To)
	return target.NodeKind == basetypes.KindImport
}

func targetKind(node *basetypes.Node) basetypes.NodeKind {
	if node == nil {
		return ""
	}
	return node.Kind
}

// addScopedTypeParent records a relation using canonical type node IDs.
func (ctx *ResolverContext) addScopedTypeParent(child, parent *basetypes.Node) {
	if ctx == nil || child == nil || parent == nil || child.ID == "" || parent.ID == "" || child.ID == parent.ID {
		return
	}
	parents := ctx.scopedTypeParents[child.ID]
	if parents == nil {
		parents = make(map[string]struct{})
		ctx.scopedTypeParents[child.ID] = parents
	}
	parents[parent.ID] = struct{}{}
}

func sameTypeRelationScope(child, parent *basetypes.Node) bool {
	if child == nil || parent == nil {
		return false
	}
	if child.ScopeID != "" || parent.ScopeID != "" {
		return child.ScopeID != "" && child.ScopeID == parent.ScopeID
	}
	if child.RepoPrefix != "" || parent.RepoPrefix != "" {
		return child.RepoPrefix != "" && child.RepoPrefix == parent.RepoPrefix
	}
	return true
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
		setResolvedTypeRelation(ctx, e, candidate)
		ctx.addTypeParent(typeNameFromNode(ctx.nodeByID[e.From]), typeNameFromNode(candidate))
		ctx.addScopedTypeParent(ctx.nodeByID[e.From], candidate)
		return true
	}
	if len(candidates) == 1 {
		setResolvedTypeRelation(ctx, e, candidates[0])
		ctx.addTypeParent(typeNameFromNode(ctx.nodeByID[e.From]), typeNameFromNode(candidates[0]))
		ctx.addScopedTypeParent(ctx.nodeByID[e.From], candidates[0])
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

func setResolvedTypeRelation(ctx *ResolverContext, edge *basetypes.Edge, target *basetypes.Node) {
	if ctx == nil || edge == nil || target == nil {
		return
	}
	queueResolverRetarget(ctx, edge, target.ID)
	if edge.To != target.ID {
		return
	}
	applyResolvedDecision(edge, target, basetypes.EvidenceTypeInference, basetypes.OriginASTResolved, "type_relation")
}

func (r *Resolver) removeDuplicateResolvedTypeEdge(ctx *ResolverContext, e *basetypes.Edge) bool {
	if e == nil || !isTypeRelationEdge(e.Kind) || !repoutils.IsUnresolvedTarget(e.To) {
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
		if other == nil || other == edge || other.Kind != edge.Kind || repoutils.IsUnresolvedTarget(other.To) {
			continue
		}
		if typeNameFromEdgeTarget(ctx, other.To) == targetName {
			return true
		}
	}
	return false
}
