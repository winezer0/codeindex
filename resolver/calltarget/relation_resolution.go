// Type-relation, callsite, and unresolved method resolution.
package calltarget

import (
	"context"
	"path"
	"path/filepath"
	"time"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/graph/graphquery/typecandidate"
	"github.com/winezer0/codeindex/resolver/argumentcompat"
	"github.com/winezer0/codeindex/resolver/callresolution"
	"github.com/winezer0/codeindex/resolver/catalogcandidate"
	"github.com/winezer0/codeindex/resolver/resolution"
	"github.com/winezer0/codeindex/resolver/resolutionmetrics"
	"github.com/winezer0/codeindex/resolver/syntheticresolve"
	"github.com/winezer0/parser/basetypes"
)

// resolveUnresolvedMethodCandidates records catalog candidates when a method
// call has a name and arity but its receiver type is not known yet.
func (r *Resolver) resolveUnresolvedMethodCandidates(ctx *ResolverContext, edge *basetypes.Edge, methodName string) (bool, error) {
	if r == nil || ctx == nil || edge == nil || edge.Kind != basetypes.EdgeCalls || methodName == "" {
		return false, nil
	}
	plan := catalogcandidate.PlanCandidates(catalogcandidate.FindMethods(edgeLanguage(edge), methodName, exactImportPath(edge), receiverCallArgCount(edge), argumentcompat.EdgeTypes(edge)), resolution.DefaultCandidateLimit)
	candidates, err := catalogcandidate.Materialize(plan, func(spec catalogcandidate.Method) (*basetypes.Node, error) {
		return r.materializeExternalMethodCandidate(ctx, edge, spec)
	})
	if err != nil {
		return false, err
	}
	if plan.Truncated {
		return applyCatalogCandidateLimit(edge, plan.Total, plan.Limit, basetypes.ResolverReasonAPIMethodNameArity), nil
	}
	if len(candidates) == 0 {
		return false, nil
	}
	matchType, reason := basetypes.CandidateMatchMethodNameArity, basetypes.ResolverReasonAPIMethodNameArity
	if argumentcompat.HasEvidence(edge) {
		matchType, reason = basetypes.CandidateMatchMethodNameArityArgTypes, basetypes.ResolverReasonAPIMethodNameArityArgTypes
	}
	changed := annotateCandidateEvidence(ctx, edge, candidates, matchType, reason, "", methodName)
	return changed || len(candidates) > 0, nil
}

// materializeExternalMethodCandidate persists a method candidate without confirming the call edge.
func (r *Resolver) materializeExternalMethodCandidate(ctx *ResolverContext, edge *basetypes.Edge, spec catalogcandidate.Method) (*basetypes.Node, error) {
	if r == nil || r.graph == nil || ctx == nil || edge == nil || spec.PackagePath == "" || spec.ReceiverType == "" || spec.Name == "" {
		return nil, nil
	}
	fallback := ctx.nodeByID[edge.From]
	if fallback == nil {
		var err error
		fallback, err = graph_store.ReadNodeStrict(ctx.context, r.graph, edge.From)
		if err != nil {
			return nil, err
		}
	}
	persisted, err := syntheticresolve.MethodCandidate(ctx.context, r.graph, fallback, spec)
	if err != nil || persisted == nil {
		return nil, err
	}
	if err := ensureResolverNode(ctx, r.graph, persisted); err != nil {
		return nil, err
	}
	return persisted, nil
}

// importedCandidateRequest adapts graph and workspace facts for imported-call selection.
func importedCandidateRequest(r *Resolver, ctx *ResolverContext, request resolution.Request, candidates []*basetypes.Node, importPath string) callresolution.ImportedCandidateRequest {
	callerRepo := request.Scope.PackageName
	dirs := ctx.reachableDirsByFile[canonicalGraphPath(callerFilePath(request.Caller, request.Edge))]
	callerWorkspace := ""
	if r.workspaceMembership != nil && callerRepo != "" {
		callerWorkspace = r.workspaceMembership(callerRepo)
	}
	result := callresolution.ImportedCandidateRequest{WorkspaceScoped: callerWorkspace != "", Facts: make([]callresolution.ImportedCandidateFact, 0, len(candidates))}
	for _, candidate := range candidates {
		fact := callresolution.ImportedCandidateFact{Node: candidate}
		if candidate != nil {
			fact.PathMatch = candidate.FilePath != "" && sameImportScope(request.Caller, candidate) && candidateMatchesImportPath(canonicalGraphPath(candidate.FilePath), candidate.RepoPrefix, importPath)
			_, fact.Reachable = dirs[path.Dir(canonicalGraphPath(candidate.FilePath))]
			repo := candidate.RepoPrefix
			if repo == "" {
				repo = candidate.PkgName
			}
			fact.SameRepository = callerRepo != "" && (candidate.RepoPrefix == callerRepo || candidate.PkgName == callerRepo)
			fact.CallerRepo = repo == callerRepo
			fact.SameWorkspace = callerWorkspace != "" && repo != "" && r.workspaceMembership(repo) == callerWorkspace
		}
		result.Facts = append(result.Facts, fact)
	}
	return result
}

// relationTargetNode resolves a relation endpoint without crossing identity scope.
func relationTargetNode(ctx *ResolverContext, edge *basetypes.Edge, parent string, child *basetypes.Node) *basetypes.Node {
	if ctx == nil || edge == nil || child == nil {
		return nil
	}
	target := ctx.nodeByID[edge.To]
	facts := make([]callresolution.RelationTargetFact, 0, len(ctx.nodesByName[simpleTypeName(parent)]))
	for _, candidate := range ctx.nodesByName[simpleTypeName(parent)] {
		facts = append(facts, callresolution.RelationTargetFact{Node: candidate, Allowed: relationScopeAllows(edge, child, candidate)})
	}
	return callresolution.ResolveRelationTarget(edge.Kind,
		callresolution.RelationTargetFact{Node: target, Allowed: relationScopeAllows(edge, child, target)}, facts)
}

// annotateCandidateEvidence records weak candidates without changing the edge target.
func annotateCandidateEvidence(ctx *ResolverContext, e *basetypes.Edge, candidates []*basetypes.Node, matchType, reason, importPath, importedName string) bool {
	if e == nil {
		return false
	}
	if e.Kind != basetypes.EdgeCalls {
		return annotateRelationCandidateEvidence(e, candidates, matchType, reason, importPath, importedName)
	}
	inputs := make([]resolution.Candidate, 0, len(candidates))
	evidence := candidateMatchEvidence(matchType)
	for _, candidate := range candidates {
		inputs = append(inputs, resolution.Candidate{Node: candidate, Rank: structuralCandidateRank(e, candidate, importPath), Supports: []basetypes.CandidateSupport{
			resolution.Support(matchType, reason, "", evidence, importPath, importedName),
		}})
	}
	return annotateRankedCandidateEvidence(ctx, e, inputs, reason)
}

func candidateMatchEvidence(matchType string) basetypes.ResolutionEvidence {
	switch matchType {
	case basetypes.CandidateMatchImportPath:
		return basetypes.EvidenceExplicitImport
	case basetypes.CandidateMatchReceiverType:
		return basetypes.EvidenceReceiverType
	case basetypes.CandidateMatchCodeUnit:
		return basetypes.EvidenceLexicalScope
	default:
		return basetypes.EvidenceHeuristic
	}
}

// annotateRankedCandidateEvidence records ordered call candidates without confirming a target.
func annotateRankedCandidateEvidence(ctx *ResolverContext, e *basetypes.Edge, inputs []resolution.Candidate, reason string) bool {
	if e == nil || e.Kind != basetypes.EdgeCalls {
		return false
	}
	origin := e.Origin
	if origin == "" {
		origin = basetypes.OriginTextMatched
	}
	decision := resolution.DiscoveryDecision(inputs, resolution.DefaultCandidateLimit, basetypes.EvidenceHeuristic, origin, basetypes.ResolverReasonAmbiguousFallback)
	decision.Source = reason
	if decision.State == basetypes.ResolutionResolved && decision.Target != nil {
		return applyResolvedDecision(ctx, e, decision.Target, decision.Evidence, decision.Origin, decision.Reason)
	}
	return decision.Apply(e).Changed
}
func (r *Resolver) resolveTypeRelation(ctx *ResolverContext, e *basetypes.Edge, targetName string) bool {
	candidate := callresolution.ResolveTypeRelation(typeRelationRequest(ctx, e, ctx.nodesByName[targetName]))
	if candidate == nil {
		return false
	}
	setResolvedTypeRelation(ctx, e, candidate)
	ctx.addTypeParent(typeNameFromNode(ctx.nodeByID[e.From]), typeNameFromNode(candidate))
	ctx.addScopedTypeParent(ctx.nodeByID[e.From], candidate)
	return true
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
		if basetypes.IsCanonicalUnresolvedTarget(call.To) {
			continue
		}
		target := ctx.nodeByID[call.To]
		if target == nil {
			target, err = graph_store.ReadNodeStrict(ctx.context, r.graph, call.To)
			if err != nil {
				return "", err
			}
		}
		if target == nil || target.ResolutionState == basetypes.ResolutionMissing {
			continue
		}
		return call.To, nil
	}
	return "", nil
}

// sameFileValueCandidate returns the value node candidate in the same file that is closest to the call site.
func sameFileValueCandidate(ctx *ResolverContext, e *basetypes.Edge, name string) *basetypes.Node {
	var found *basetypes.Node
	callerID := edgeCallerCallableID(e)
	for _, candidate := range ctx.nodesByName[name] {
		if !isValueNodeCandidate(candidate) {
			continue
		}
		if callerID != "" && !valueCandidateBelongsToCaller(ctx, candidate.ID, callerID) {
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

func edgeCallerCallableID(edge *basetypes.Edge) string {
	if edge == nil || edge.Meta == nil {
		return ""
	}
	callerID, _ := edge.Meta[basetypes.MetaCallerCallable].(string)
	return callerID
}

func valueCandidateBelongsToCaller(ctx *ResolverContext, candidateID, callerID string) bool {
	if ctx == nil || candidateID == "" || callerID == "" {
		return false
	}
	for _, edge := range ctx.outEdgesByNode[candidateID] {
		if edge == nil || (edge.Kind != basetypes.EdgeMemberOf && edge.Kind != basetypes.EdgeParamOf) {
			continue
		}
		if edge.To == callerID {
			return true
		}
	}
	return false
}

// localReceiverFlowType reads the unique type supported by bounded receiver value flow.
func (r *Resolver) localReceiverFlowType(ctx *ResolverContext, localID string) (string, bool) {
	if r == nil || r.graph == nil || ctx == nil || localID == "" {
		return "", false
	}
	reader := ctx.reader
	if reader == nil {
		reader = r.graph
	}
	resolution, err := typecandidate.ResolveReceiverValueFlow(ctx.context, reader, localID)
	if err != nil || resolution.Truncated {
		return "", resolution.Truncated
	}
	selected, ok := typecandidate.SelectUniqueEffectiveType(resolution.Resolution, typecandidate.CanonicalTypeKey)
	if !ok {
		return "", false
	}
	typeName := selected.Target.Name
	if typeName == "" {
		typeName = typeNameFromEdgeTarget(ctx, selected.TargetID())
	}
	return simpleTypeName(typeName), false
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
	result.Metrics, err = resolutionmetrics.Measure(ctx, r.graph, time.Since(started))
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
	annotateCandidateMeta(ctx, edge, candidates, basetypes.CandidateSourceSyntheticUnresolved)
}

// resolveCompositionTargetNode resolves the new EdgeComposes target schema for all consumers.
func resolveCompositionTargetNode(ctx *ResolverContext, edge *basetypes.Edge) *basetypes.Node {
	if ctx == nil || edge == nil {
		return nil
	}
	if target := ctx.nodeByID[edge.To]; isMethodSetTypeNode(target) {
		return target
	}
	target := basetypes.ToNodeFromID(edge.To)
	rawName := target.TypeName
	if rawName == "" {
		rawName = target.Name
	}
	if target.PkgName != "" && qualifiedReceiverPackage(rawName) == "" {
		rawName = target.PkgName + "." + rawName
	}
	return methodSetTypeNode(ctx, edge, rawName, ctx.nodeByID[edge.From])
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

func findReExportedCandidate(ctx *ResolverContext, edge *basetypes.Edge, imported importedSymbol) reexportCandidate {
	return reexportCandidate{node: callresolution.ResolveReExport(imported.targetFileID, imported.name, reExportIndexAdapter{ctx: ctx, edge: edge})}
}

type callsiteKey struct {
	file string
	line int
}
