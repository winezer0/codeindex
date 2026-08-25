package resolver

import (
	"context"
	"path/filepath"
	"sort"
	"strings"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/graph/repoutils"
	"github.com/winezer0/parser/basetypes"
)

// resolveUnresolvedFromEdges resolves the From endpoint in dataflow edges that is still a placeholder.
func (r *Resolver) resolveUnresolvedFromEdges(ctx *ResolverContext) (int, error) {
	if r == nil || r.graph == nil || ctx == nil {
		return 0, nil
	}
	var edges []*basetypes.Edge
	for _, e := range ctx.edges {
		if !needsFromResolution(e) {
			continue
		}
		edges = append(edges, e)
	}
	count := 0
	for _, e := range edges {
		resolved, err := r.resolveUnresolvedFromEdge(ctx, e)
		if err != nil {
			return count, err
		}
		if resolved {
			count++
		}
	}
	return count, nil
}

// resolveUnresolvedFromEdge selects the From endpoint resolution strategy by edge type.
func (r *Resolver) resolveUnresolvedFromEdge(ctx *ResolverContext, e *basetypes.Edge) (bool, error) {
	name := unresolvedFromName(e.From)
	if name == "" {
		return false, nil
	}
	candidate, err := r.resolveUnresolvedFromCandidate(ctx, e, name)
	if err != nil || candidate == "" {
		return false, err
	}
	return rewriteEdgeFrom(ctx.context, r.graph, e, candidate, basetypes.OriginASTResolved), nil
}

func (r *Resolver) resolveUnresolvedFromCandidate(ctx *ResolverContext, e *basetypes.Edge, name string) (string, error) {
	switch e.Kind {
	case basetypes.EdgeArgOf:
		baseName := memberExpressionBase(name)
		if baseName != "" {
			if candidate := sameFileValueCandidate(ctx, e, baseName); candidate != nil {
				return candidate.ID, nil
			}
		}
		return r.resolveFromByCallsiteCandidate(ctx, e, name)
	case basetypes.EdgeReturnsTo:
		candidate, err := r.resolveFromByCallsiteCandidate(ctx, e, name)
		if err != nil || candidate != "" {
			return candidate, err
		}
		candidateNode := valueFlowTypeCandidate(ctx, e, name)
		if candidateNode == nil {
			return "", nil
		}
		return candidateNode.ID, nil
	case basetypes.EdgeValueFlow:
		candidate, err := r.resolveFromByCallsiteCandidate(ctx, e, name)
		if err != nil || candidate != "" {
			return candidate, err
		}
		candidateNode := valueFlowTypeCandidate(ctx, e, name)
		if candidateNode == nil {
			return "", nil
		}
		return candidateNode.ID, nil
	default:
		return "", nil
	}
}

// resolveArgOfFromMemberBase resolves the member call argument source to the base object variable in the same file.
func (r *Resolver) resolveArgOfFromMemberBase(ctx *ResolverContext, e *basetypes.Edge, exprName string) bool {
	baseName := memberExpressionBase(exprName)
	if baseName == "" {
		return false
	}
	candidate := sameFileValueCandidate(ctx, e, baseName)
	if candidate == nil {
		return false
	}
	return rewriteEdgeFrom(ctx.context, r.graph, e, candidate.ID, basetypes.OriginASTResolved)
}

// resolveFromByCallsite aligns the dataflow source to the resolved call target at the same callsite.
func (r *Resolver) resolveFromByCallsite(ctx *ResolverContext, e *basetypes.Edge, targetName string) (bool, error) {
	candidate, err := r.resolveFromByCallsiteCandidate(ctx, e, targetName)
	if err != nil || candidate == "" {
		return false, err
	}
	return rewriteEdgeFrom(ctx.context, r.graph, e, candidate, basetypes.OriginASTResolved), nil
}

func (r *Resolver) resolveFromByCallsiteCandidate(ctx *ResolverContext, e *basetypes.Edge, targetName string) (string, error) {
	for _, call := range ctx.callsiteCalls(e) {
		matches, err := r.resolvedCallTargetNameMatches(ctx, call, targetName)
		if err != nil {
			return "", err
		}
		if !matches {
			continue
		}
		// A canonical UNRS call target is only transient evidence. Keep legacy
		// opaque IDs usable for unscoped resolver unit graphs; scoped graph
		// writes still reject them at the persistence boundary.
		if basetypes.IsCanonicalUnresolvedTarget(call.To) {
			continue
		}
		return call.To, nil
	}
	return "", nil
}

// promoteReturnsToByCallsite promotes the returns-to edge source to the resolved call edge at the same callsite.
func (r *Resolver) promoteReturnsToByCallsite(ctx *ResolverContext, e *basetypes.Edge) bool {
	for _, call := range ctx.callsiteCalls(e) {
		if e.From != call.To {
			continue
		}
		return promoteEdgeResolutionFromCall(e, call)
	}
	return false
}

// resolvedCallTargetNameMatches checks whether the resolved call target matches the given name.
func (r *Resolver) resolvedCallTargetNameMatches(ctx *ResolverContext, call *basetypes.Edge, targetName string) (bool, error) {
	if resolvedCallTargetMatches(call, targetName) {
		return true, nil
	}
	node, err := graph_store.ReadNodeStrict(ctx.context, r.graph, call.To)
	if err != nil {
		return false, err
	}
	if node == nil {
		return false, nil
	}
	return node.Name == targetName || simpleTypeName(node.TypeName) == targetName, nil
}

// resolveValueFlowFromType resolves constructor-style dataflow sources to concrete type nodes.
func (r *Resolver) resolveValueFlowFromType(ctx *ResolverContext, e *basetypes.Edge, typeName string) bool {
	candidate := valueFlowTypeCandidate(ctx, e, typeName)
	if candidate == nil {
		return false
	}
	return rewriteEdgeFrom(ctx.context, r.graph, e, candidate.ID, basetypes.OriginASTResolved)
}

// valueFlowTypeCandidate returns the unique safe candidate for the dataflow source type.
func valueFlowTypeCandidate(ctx *ResolverContext, e *basetypes.Edge, typeName string) *basetypes.Node {
	candidates := typeNodeCandidates(ctx.nodesByName[typeName])
	if len(candidates) == 0 {
		return nil
	}
	sort.SliceStable(candidates, func(i, j int) bool { return candidates[i].ID < candidates[j].ID })
	if c := sameFileCandidate(e.SourceFile, candidates); c != nil {
		return c
	}
	if c := relationCandidateInReachableDir(ctx, e, candidates); c != nil {
		return c
	}
	if c := sameRepoCandidate(ctx.nodeByID[e.To], candidates); c != nil {
		return c
	}
	if len(candidates) == 1 {
		return candidates[0]
	}
	return nil
}

// typeNodeCandidates filters type candidates that can serve as constructor sources.
func typeNodeCandidates(nodes []*basetypes.Node) []*basetypes.Node {
	out := make([]*basetypes.Node, 0, len(nodes))
	for _, node := range nodes {
		if node == nil {
			continue
		}
		if node.Kind == basetypes.KindType || node.Kind == basetypes.KindInterface {
			out = append(out, node)
		}
	}
	return out
}

// sameFileCandidate returns the unique candidate in the same source file.
func sameFileCandidate(sourceFile string, candidates []*basetypes.Node) *basetypes.Node {
	if sourceFile == "" {
		return nil
	}
	var found *basetypes.Node
	for _, candidate := range candidates {
		if candidate == nil || filepath.ToSlash(candidate.FilePath) != filepath.ToSlash(sourceFile) {
			continue
		}
		if found != nil {
			return nil
		}
		found = candidate
	}
	return found
}

// sameRepoCandidate returns the unique candidate in the same repository as the receiving variable.
func sameRepoCandidate(anchor *basetypes.Node, candidates []*basetypes.Node) *basetypes.Node {
	repo := pkgName(anchor)
	if repo == "" {
		return nil
	}
	var found *basetypes.Node
	for _, candidate := range candidates {
		if pkgName(candidate) != repo {
			continue
		}
		if found != nil {
			return nil
		}
		found = candidate
	}
	return found
}

// sameFileValueCandidate returns the value node candidate in the same file that is closest to the call site.
func sameFileValueCandidate(ctx *ResolverContext, e *basetypes.Edge, name string) *basetypes.Node {
	var found *basetypes.Node
	for _, candidate := range ctx.nodesByName[name] {
		if !isValueNodeCandidate(candidate) {
			continue
		}
		if filepath.ToSlash(candidate.FilePath) != filepath.ToSlash(e.SourceFile) {
			continue
		}
		if candidate.StartLine > e.Line && e.Line > 0 {
			continue
		}
		if found == nil || candidate.StartLine > found.StartLine {
			found = candidate
		}
	}
	return found
}

// isValueNodeCandidate checks whether the node can serve as an expression value source.
func isValueNodeCandidate(node *basetypes.Node) bool {
	if node == nil {
		return false
	}
	return node.Kind == basetypes.KindLocal || node.Kind == basetypes.KindParam || node.Kind == basetypes.KindField
}

// needsFromResolution checks whether the From endpoint of the edge is still an unresolved placeholder.
func needsFromResolution(e *basetypes.Edge) bool {
	if e == nil {
		return false
	}
	if e.Kind != basetypes.EdgeArgOf && e.Kind != basetypes.EdgeValueFlow && e.Kind != basetypes.EdgeReturnsTo {
		return false
	}
	return isUnresolvedEndpoint(e.From)
}

// isUnresolvedEndpoint checks whether an arbitrary endpoint ID is in unresolved form.
func isUnresolvedEndpoint(id string) bool {
	return repoutils.IsUnresolvedTarget(id)
}

// unresolvedFromName extracts the symbol name from the From endpoint placeholder.
func unresolvedFromName(from string) string {
	tn, ok := repoutils.ParseUnresolvedTarget(from)
	if !ok {
		return ""
	}
	if tn.TypeName != "" {
		return simpleTypeName(tn.TypeName)
	}
	if tn.Name != "" {
		return unresolvedSymbolName(tn.Name)
	}
	if tn.Method != "" {
		return unresolvedSymbolName(tn.Method)
	}
	return ""
}

// unresolvedSymbolName preserves member expressions; otherwise returns the simple name.
func unresolvedSymbolName(name string) string {
	if strings.Contains(name, ".") {
		return strings.TrimPrefix(name, "*.")
	}
	return simpleTypeName(name)
}

// memberExpressionBase extracts the base object name from a member expression.
func memberExpressionBase(name string) string {
	name = strings.TrimPrefix(name, "*.")
	idx := strings.Index(name, ".")
	if idx <= 0 {
		return ""
	}
	return simpleTypeName(name[:idx])
}

// rewriteEdgeFrom safely rewrites the From endpoint of an edge by deleting and re-adding.
func rewriteEdgeFrom(ctx context.Context, g graph_store.MutationWriter, e *basetypes.Edge, newFrom, origin string) bool {
	if e == nil || newFrom == "" || e.From == newFrom {
		return false
	}
	oldFrom := e.From
	clone := *e
	clone.From = newFrom
	if origin != "" {
		clone.Origin = origin
	}
	removed, err := g.RemoveEdgeContext(ctx, oldFrom, e.To, e.Kind)
	if err != nil || !removed {
		return false
	}
	return g.AddEdgeContext(ctx, &clone) == nil
}
