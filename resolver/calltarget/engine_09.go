// Migrated declarations: callsite_index.go, candidate_meta.go, method_set.go, receiver_matching.go, receiver_scope.go, resolve_from.go, resolve_name.go, resolve_receiver.go, resolve_reexports.go, resolver.go, stdlib_receiver.go, synthetic_unresolved.go, type_relations.go, upgrade_weak_origins.go.
package calltarget

import (
	"context"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/resolver/resolution"
	"github.com/winezer0/parser/basetypes"
)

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

// annotateCandidateEvidence records weak candidates without changing the edge target.
func annotateCandidateEvidence(e *basetypes.Edge, candidates []*basetypes.Node, matchType, reason, importPath, importedName string) bool {
	if e == nil {
		return false
	}
	if e.Kind != basetypes.EdgeCalls {
		return annotateRelationCandidateEvidence(e, candidates, matchType, reason, importPath, importedName)
	}
	inputs := make([]resolution.Candidate, 0, len(candidates))
	for _, candidate := range candidates {
		inputs = append(inputs, resolution.Candidate{Node: candidate, MatchType: matchType, Reason: reason, ImportPath: importPath, ImportedName: importedName})
	}
	origin := e.Origin
	if origin == "" {
		origin = basetypes.OriginTextMatched
	}
	decision := resolution.CandidateDecision(inputs, basetypes.EvidenceHeuristic, origin, basetypes.ResolverReasonAmbiguousFallback)
	decision.Source = reason
	return decision.Apply(e).Changed
}
func uniqueStrictImportPathTypeCandidate(candidates []*basetypes.Node, importPath string) *basetypes.Node {
	importPath = strings.TrimPrefix(canonicalGraphPath(importPath), "./")
	fileExact := typeCandidatesMatching(candidates, func(candidate *basetypes.Node) bool {
		candidatePath := canonicalGraphPath(candidate.FilePath)
		return candidatePath == importPath || strings.HasSuffix(candidatePath, "/"+importPath)
	})
	if len(fileExact) == 1 {
		return fileExact[0]
	}
	if len(fileExact) > 1 {
		return nil
	}
	directoryExact := typeCandidatesMatching(candidates, func(candidate *basetypes.Node) bool {
		return dirMatchesImport(path.Dir(canonicalGraphPath(candidate.FilePath)), importPath)
	})
	if len(directoryExact) == 1 {
		return directoryExact[0]
	}
	return nil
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
		_, _, ok := receiverCandidateRank(ctx, target, receiverType, edge)
		return ok
	}
	if caller.Kind != basetypes.KindMethod || caller.TypeName == "" {
		return false
	}
	callerType := simpleTypeName(caller.TypeName)
	_, _, ok := receiverCandidateRank(ctx, target, callerType, edge)
	return ok
}

// scopedTypePathContains follows only same-scope type relation edges.
func scopedTypePathContains(ctx *ResolverContext, current, target string, seen map[string]bool) bool {
	if current == "" || seen[current] {
		return false
	}
	if current == target {
		return true
	}
	seen[current] = true
	for parent := range ctx.scopedTypeParents[current] {
		if !receiverRelationScopeAllows(ctx.nodeByID[current], ctx.nodeByID[parent]) {
			continue
		}
		if scopedTypePathContains(ctx, parent, target, seen) {
			return true
		}
	}
	return false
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

// workspaceCandidate returns candidates in the same workspace and whether the workspace constraint is active.
func (r *Resolver) workspaceCandidate(request resolution.Request, candidates []*basetypes.Node, excludeCaller bool) (*basetypes.Node, bool) {
	callerRepo := request.Scope.PackageName
	if r.workspaceMembership == nil || callerRepo == "" {
		return nil, false
	}
	callerWorkspace := r.workspaceMembership(callerRepo)
	if callerWorkspace == "" {
		return nil, false
	}
	candidate := firstCandidate(candidates, func(node *basetypes.Node) bool {
		repo := node.RepoPrefix
		if repo == "" {
			repo = node.PkgName
		}
		return repo != "" && (!excludeCaller || repo != callerRepo) && r.workspaceMembership(repo) == callerWorkspace
	})
	return candidate, true
}

// localTypedAsType reads the type name from the local variable's typed_as edge.
func (r *Resolver) localTypedAsType(ctx *ResolverContext, localID string) string {
	for _, edge := range ctx.outEdgesByNode[localID] {
		if edge == nil || edge.Kind != basetypes.EdgeTypedAs {
			continue
		}
		typeName := typeNameFromEdgeTarget(ctx, edge.To)
		if typeName == "" {
			continue
		}
		if typeName == "pointer" {
			if composed := composedTypeName(ctx, edge.To, edge); composed != "" {
				return composed
			}
		}
		return typeName
	}
	return ""
}

// ResolveAllResult resolves UNRS semantic edges and returns invocation-local metrics.
func (r *Resolver) ResolveAllResult(ctx context.Context) (RunResult, error) {
	if ctx == nil {
		return RunResult{}, graph_store.ErrNilContext
	}
	r.resolveMu.Lock()
	defer r.resolveMu.Unlock()
	if _, err := r.ensureCallFilter(); err != nil {
		return RunResult{}, err
	}
	started := time.Now()
	resolved, err := r.resolveAll(ctx)
	result := RunResult{Resolved: resolved}
	if err != nil {
		return result, err
	}
	result.Metrics, err = MeasureResolutionMetrics(ctx, r.graph, time.Since(started))
	return result, err
}

// ensureResolverNode persists a materialized target before deferred edge
// reindexes are flushed and exposes it to the current resolver context.
func ensureResolverNode(ctx *ResolverContext, graph graph_store.ContextGraphWriter, node *basetypes.Node) error {
	if ctx == nil || ctx.context == nil || graph == nil || node == nil {
		return graph_store.ErrNilContext
	}
	existing, err := graph_store.ReadNodeStrict(ctx.context, graph, node.ID)
	if err != nil {
		return err
	}
	if existing == nil {
		if err := graph.AddNodeContext(ctx.context, node); err != nil {
			return err
		}
		existing = node
	} else if basetypes.IsCandidateNode(existing) && !basetypes.IsCandidateNode(node) {
		if err := graph.AddNodeContext(ctx.context, node); err != nil {
			return err
		}
		existing = node
	}
	ctx.nodeByID[existing.ID] = existing
	return nil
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

// resolveCompositionTargetNode resolves the new EdgeComposes target schema for all consumers.
func resolveCompositionTargetNode(ctx *ResolverContext, edge *basetypes.Edge) *basetypes.Node {
	if ctx == nil || edge == nil {
		return nil
	}
	if target := ctx.nodeByID[edge.To]; isMethodSetTypeNode(target) {
		return target
	}
	target := basetypes.ParseUnifiedNodeID(edge.To)
	rawName := target.TypeName
	if rawName == "" {
		rawName = target.Name
	}
	if target.PkgName != "" && qualifiedReceiverPackage(rawName) == "" {
		rawName = target.PkgName + "." + rawName
	}
	return methodSetTypeNode(ctx, edge, rawName, ctx.nodeByID[edge.From])
}

// uniqueWeakReceiverCandidate identifies a legacy unscoped single candidate.
func uniqueWeakReceiverCandidate(ctx *ResolverContext, candidates []*basetypes.Node, receiverType string, edge *basetypes.Edge) bool {
	if ctx == nil || edge == nil || receiverType == "" || qualifiedReceiverPackage(receiverType) != "" {
		return false
	}
	caller := ctx.nodeByID[edge.From]
	if caller == nil || caller.ScopeID != "" || pkgName(caller) != "" {
		return false
	}
	count := 0
	for _, candidate := range candidates {
		if candidate != nil && candidate.Kind == basetypes.KindMethod &&
			simpleTypeName(candidate.TypeName) == simpleTypeName(receiverType) {
			count++
		}
	}
	return count == 1
}
func receiverRelationScopeAllows(left, right *basetypes.Node) bool {
	if left == nil || right == nil {
		return false
	}
	if left.ScopeID != "" || right.ScopeID != "" {
		return left.ScopeID != "" && left.ScopeID == right.ScopeID
	}
	if left.WorkspaceID != "" && right.WorkspaceID != "" && left.WorkspaceID != right.WorkspaceID {
		return false
	}
	if left.ProjectID != "" && right.ProjectID != "" && left.ProjectID != right.ProjectID {
		return false
	}
	if left.RepoPrefix != "" && right.RepoPrefix != "" && left.RepoPrefix != right.RepoPrefix {
		return false
	}
	return true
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
func findReExportedCandidate(ctx *ResolverContext, edge *basetypes.Edge, imported importedSymbol, visited map[string]struct{}) reexportCandidate {
	if ctx == nil || edge == nil || imported.targetFileID == "" {
		return reexportCandidate{}
	}
	if _, ok := visited[imported.targetFileID]; ok {
		return reexportCandidate{}
	}
	visited[imported.targetFileID] = struct{}{}
	candidates := make(map[string]reexportCandidate)
	collectReExportedCandidates(ctx, edge, imported, visited, candidates)
	if len(candidates) != 1 {
		return reexportCandidate{}
	}
	for _, candidate := range candidates {
		return candidate
	}
	return reexportCandidate{}
}

type callsiteKey struct {
	file string
	line int
}
