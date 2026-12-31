// Resolution evidence, policy diagnostics, and duplicate-edge merging.
package calltarget

import (
	"strings"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/graph/repoutils"
	"github.com/winezer0/codeindex/resolver/callablepolicy"
	"github.com/winezer0/codeindex/resolver/callfilter"
	"github.com/winezer0/codeindex/resolver/callresolution"
	"github.com/winezer0/codeindex/resolver/candidatepipeline"
	"github.com/winezer0/codeindex/resolver/passes"
	"github.com/winezer0/codeindex/resolver/resolution"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/langmeta/externalapi"
	"github.com/winezer0/parser/langmeta/stdlib"
)

// applyCallableCandidateEvaluation persists non-active policy diagnostics and returns retained candidates.
func applyCallableCandidateEvaluation(edge *basetypes.Edge, evaluation candidatepipeline.Evaluation) []*basetypes.Node {
	if edge == nil {
		return append([]*basetypes.Node(nil), evaluation.Retained...)
	}
	if edge.Meta == nil && len(evaluation.Rejected) == 0 && len(evaluation.Indeterminate) == 0 {
		return append([]*basetypes.Node(nil), evaluation.Retained...)
	}
	if edge.Meta == nil {
		edge.Meta = make(map[string]any)
	}
	setPolicyReasons(edge.Meta, basetypes.MetaCallablePolicyRejectedReasons, evaluation.Rejected)
	setPolicyReasons(edge.Meta, basetypes.MetaCallablePolicyIndeterminateReasons, evaluation.Indeterminate)
	setPolicyCount(edge.Meta, basetypes.MetaCallablePolicyRejectedCount, len(evaluation.Rejected))
	setPolicyCount(edge.Meta, basetypes.MetaCallablePolicyIndeterminateCount, len(evaluation.Indeterminate))
	setCandidateExclusions(edge.Meta, evaluation.Rejected)
	if evaluation.Truncated {
		decision := resolution.Decision{State: basetypes.ResolutionUnresolved, Evidence: basetypes.EvidenceHeuristic, Origin: basetypes.OriginTextMatched,
			Reason: basetypes.ResolverReasonCandidateLimitExceeded, Source: callablepolicy.MatchType,
			CandidateTotal: evaluation.Total, CandidateLimit: evaluation.Limit, Truncated: true}
		decision.Apply(edge)
		return nil
	}
	return append([]*basetypes.Node(nil), evaluation.Retained...)
}

func setCandidateExclusions(meta map[string]any, outcomes []candidatepipeline.Outcome) {
	values := make([]basetypes.CandidateExclusion, 0, len(outcomes))
	for _, outcome := range outcomes {
		if outcome.Candidate == nil || outcome.ExclusionReason == "" {
			continue
		}
		values = append(values, basetypes.CandidateExclusion{
			CandidateID: outcome.Candidate.ID, Evidence: outcome.Evidence,
			Reason: outcome.ExclusionReason, Detail: outcome.Reason,
		})
	}
	appendCandidateExclusions(meta, values)
}

func appendCandidateExclusions(meta map[string]any, incoming []basetypes.CandidateExclusion) {
	if meta == nil || len(incoming) == 0 {
		return
	}
	values, _ := basetypes.DecodeCandidateExclusions(meta[basetypes.MetaCandidateExclusions])
	frozen, err := basetypes.FreezeCandidateExclusions(append(values, incoming...))
	if err != nil || frozen == nil {
		return
	}
	meta[basetypes.MetaCandidateExclusions] = frozen
}

// receiverCandidateDecision ranks receiver candidates and records explicit conflicts.
func receiverCandidateDecision(ctx *ResolverContext, candidates []*basetypes.Node, receiverType string, edge *basetypes.Edge) (*basetypes.Node, string) {
	request := receiverResolutionRequest(ctx, edge, receiverType, candidates)
	var exclusions []basetypes.CandidateExclusion
	for _, candidate := range candidates {
		candidateType := request.Facts.CandidateType(candidate)
		if candidate == nil || candidateType == "" {
			continue
		}
		if _, _, ok := callresolution.RankReceiver(request, candidate); ok {
			continue
		}
		reason := basetypes.CandidateExclusionReceiverTypeConflict
		if candidateType == request.ReceiverType {
			reason = basetypes.CandidateExclusionScopeConflict
		}
		exclusions = append(exclusions, basetypes.CandidateExclusion{CandidateID: candidate.ID, Evidence: basetypes.EvidenceReceiverType, Reason: reason})
	}
	if edge != nil && len(exclusions) > 0 {
		if edge.Meta == nil {
			edge.Meta = make(map[string]any)
		}
		appendCandidateExclusions(edge.Meta, exclusions)
	}
	result := callresolution.SelectReceiver(request)
	return result.Candidate, result.Origin
}

// setPolicyCount writes a non-zero candidate outcome count.
func setPolicyCount(meta map[string]any, key string, count int) {
	if count == 0 {
		delete(meta, key)
		return
	}
	meta[key] = count
}

// setPolicyReasons writes stable unique policy reasons without creating active candidates.
func setPolicyReasons(meta map[string]any, key string, outcomes []candidatepipeline.Outcome) {
	reasons := make([]string, 0, len(outcomes))
	seen := make(map[string]struct{}, len(outcomes))
	for _, outcome := range outcomes {
		if outcome.Reason == "" {
			continue
		}
		if _, exists := seen[outcome.Reason]; exists {
			continue
		}
		seen[outcome.Reason] = struct{}{}
		reasons = append(reasons, outcome.Reason)
	}
	if len(reasons) == 0 {
		delete(meta, key)
		return
	}
	meta[key] = reasons
}

// confirmedSourceCall preserves the exact local declaration selected by semantic analysis.
func confirmedSourceCall(ctx *ResolverContext, edge *basetypes.Edge) bool {
	if edge.Kind != basetypes.EdgeCalls || edge.HasUnresolvedTarget() || !basetypes.IsResolvedEdge(edge) ||
		(edge.Origin != basetypes.OriginLSPResolved && edge.Origin != basetypes.OriginLSPDispatch) {
		return false
	}
	node := ctx.nodeByID[edge.To]
	return node != nil && node.FilePath != "" && basetypes.IsCallableNodeKind(node.Kind) && !basetypes.IsCandidateNode(node)
}

// clearResolvedParserMeta clears stale parser resolver markers on an owned edge.
func clearResolvedParserMeta(e *basetypes.Edge) bool {
	_, changed := cleanParserMarkers(e, false)
	return changed
}

// cleanParserMarkers detaches a borrowed edge only before a publishable mutation.
func cleanParserMarkers(e *basetypes.Edge, borrowed bool) (*basetypes.Edge, bool) {
	if e == nil {
		return nil, false
	}
	writable := func() {
		if borrowed {
			e = graph_store.CloneEdge(e)
			borrowed = false
		}
	}
	changed := false
	if e.Origin == basetypes.OriginASTInferredFallback && basetypes.IsResolvedTarget(e.To) {
		writable()
		e.Origin = basetypes.OriginASTInferred
		changed = true
	}
	if basetypes.IsResolvedTarget(e.To) && (e.Origin == basetypes.OriginLSPResolved || e.Origin == basetypes.OriginLSPDispatch) {
		_, hasReason := e.Meta[basetypes.MetaResolverReason]
		if hasReason || basetypes.HasCandidateEvidence(e) {
			writable()
			changed = true
		}
		// An owned snapshot may discard empty provisional keys in place. Do
		// not modify a live edge for a cleanup that will not be published.
		if !borrowed {
			basetypes.ClearCandidateEvidence(e)
			delete(e.Meta, basetypes.MetaResolverReason)
		}
	}
	if e.Meta == nil || basetypes.OriginScore(e.Origin) <= 0.4 {
		return e, changed
	}
	if e.Origin == basetypes.OriginASTResolved && basetypes.IsResolvedTarget(e.To) && !basetypes.HasCandidateEvidence(e) {
		if _, exists := e.Meta[basetypes.MetaSynthetic]; exists {
			writable()
			delete(e.Meta, basetypes.MetaSynthetic)
			changed = true
		}
	}
	if (e.Origin == basetypes.OriginASTResolved || e.Origin == basetypes.OriginLSPResolved) &&
		e.Meta[basetypes.MetaResolverReason] == basetypes.ResolverReasonCrossFileOrDynamic {
		writable()
		delete(e.Meta, basetypes.MetaResolverReason)
		changed = true
	}
	return e, changed
}
func annotateCompositionTargetFailure(edge *basetypes.Edge, reason string, candidates []*basetypes.Node) {
	if edge == nil {
		return
	}
	if edge.Meta == nil {
		edge.Meta = map[string]any{}
	}
	edge.Meta[basetypes.MetaResolverReason] = reason
	if len(candidates) == 0 {
		return
	}
	inputs := make([]resolution.Candidate, 0, len(candidates))
	for _, candidate := range candidates {
		inputs = append(inputs, resolution.Candidate{Node: candidate, Supports: []basetypes.CandidateSupport{
			resolution.Support(basetypes.CandidateMatchMethodSet, reason, edge.Origin, basetypes.EvidenceReceiverType|basetypes.EvidenceTypeInference, "", ""),
		}})
	}
	decision := resolution.DiscoveryDecision(inputs, basetypes.DefaultPersistedCandidateLimit, basetypes.EvidenceReceiverType|basetypes.EvidenceTypeInference, edge.Origin, reason)
	decision.Apply(edge)
}
func receiverTypeIsInterface(ctx *ResolverContext, e *basetypes.Edge) bool {
	if ctx == nil || e == nil {
		return false
	}
	typeName := simpleTypeName(edgeReceiverType(e))
	if typeName == "" {
		return false
	}
	var interfaces []*basetypes.Node
	for _, node := range ctx.nodesByName[typeName] {
		if node != nil && node.Kind == basetypes.KindInterface {
			interfaces = append(interfaces, node)
		}
	}
	if len(interfaces) == 1 {
		return true
	}
	for _, node := range interfaces {
		if receiverNodeScopeMatches(ctx, e, node) {
			return true
		}
	}
	return false
}

// resolveUnresolvedFromEdges resolves the From endpoint in dataflow edges that is still a placeholder.
func (r *Resolver) resolveUnresolvedFromEdges(ctx *ResolverContext) (int, error) {
	if r == nil || r.graph == nil || ctx == nil {
		return 0, nil
	}
	var edges []*basetypes.Edge
	for _, e := range ctx.edges {
		if ctx.isFilteredCall(e) || !needsFromResolution(e) {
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

// queueResolverRetarget applies a canonical target and defers one atomic index update for the resolver batch.
func queueResolverRetarget(ctx *ResolverContext, edge *basetypes.Edge, newTo string) bool {
	if ctx == nil || edge == nil {
		return false
	}
	if _, discarded := ctx.discardedEdges[edge]; discarded {
		return false
	}
	if basetypes.IsCandidateNode(ctx.nodeByID[newTo]) {
		return false
	}
	if candidate := ctx.nodeByID[newTo]; !callablePolicyAllowsResolution(ctx, edge, candidate) {
		return false
	}
	reindex, changed := graph_store.RetargetEdge(edge, newTo)
	if !changed {
		return false
	}
	if ctx.nodeByID[newTo] != nil || basetypes.IsResolvedTarget(newTo) {
		if edge.Origin == basetypes.OriginASTInferredFallback {
			edge.Origin = basetypes.OriginASTInferred
		}
	}
	ctx.deferResolverReindex(reindex)
	return true
}

// queueResolverUnresolvedTarget retains symbol facts when changing a virtual target.
func queueResolverUnresolvedTarget(ctx *ResolverContext, edge *basetypes.Edge, target basetypes.ToNode) bool {
	if ctx == nil || edge == nil {
		return false
	}
	if _, discarded := ctx.discardedEdges[edge]; discarded {
		return false
	}
	reindex, changed := graph_store.RetargetUnresolvedEdge(edge, target)
	if changed {
		ctx.deferResolverReindex(reindex)
	}
	return changed
}

func (ctx *ResolverContext) deferResolverReindex(reindex graph_store.EdgeReindex) {
	ctx.pendingReindexes = append(ctx.pendingReindexes, reindex)
	if ctx.retargetedEdges == nil {
		ctx.retargetedEdges = make(map[*basetypes.Edge]struct{})
	}
	ctx.retargetedEdges[reindex.Original] = struct{}{}
}
func (r *Resolver) removeDuplicateConstructorCall(ctx *ResolverContext, e *basetypes.Edge) bool {
	if e == nil {
		return false
	}
	target, ok := repoutils.ParseUnresolvedTarget(e.To)
	targetName := callresolution.ConstructorTarget(callresolution.ConstructorRequest{
		EdgeKind: e.Kind, Unresolved: ok, Target: target,
		Constructor: edgeHasBoolMeta(e, basetypes.MetaIsConstructor),
	})
	if targetName == "" {
		return false
	}
	if r.hasResolvedInstantiationTarget(ctx, e, targetName) {
		return r.discardResolverEdge(ctx, e)
	}
	return r.replaceConstructorCallWithInstantiation(ctx, e, targetName)
}
func (r *Resolver) matchBuiltinCall(ctx *ResolverContext, edge *basetypes.Edge, language string, layer basetypes.SystemLayer, packageName, symbol, typeName string) bool {
	filter, err := r.ensureCallFilter()
	if err != nil || filter == nil || edge == nil || edge.Kind != basetypes.EdgeCalls {
		return false
	}
	candidates := []string{strings.TrimSpace(symbol)}
	if strings.TrimSpace(typeName) != "" && strings.TrimSpace(symbol) != "" {
		candidates = append(candidates, strings.TrimSpace(typeName)+"."+strings.TrimSpace(symbol))
	}
	for _, candidate := range candidates {
		if match, ok := filter.MatchCall(edge, callfilter.CallHint{Language: language, Layer: layer, Package: packageName, Symbol: candidate}); ok {
			if ctx != nil {
				key := basetypes.EdgeKeyOf(edge)
				if _, exists := ctx.filteredKeys[key]; !exists {
					ctx.filteredKeys[key] = struct{}{}
					ctx.filteredCalls = append(ctx.filteredCalls, passes.FilteredCall{Key: key, Match: match})
				}
			}
			return true
		}
	}
	return false
}

// receiverHasScopedAncestor checks a real type relation using canonical node IDs.
func receiverHasScopedAncestor(ctx *ResolverContext, edge *basetypes.Edge, receiverType string, candidate *basetypes.Node) bool {
	if ctx == nil || edge == nil || candidate == nil {
		return false
	}
	owner := methodOwnerTypeNode(ctx, candidate)
	if owner == nil {
		// A strong receiver constraint may only use an actual owner node and
		// persisted type-relation path. Name-only ancestry is insufficient.
		return false
	}
	caller := ctx.nodeByID[edge.From]
	roots := callresolution.FilterTypeNodes(ctx.nodesByName[simpleTypeName(receiverType)])
	for _, root := range roots {
		if !receiverCallerScopeAllows(caller, root) || receiverTypePackageMismatch(receiverType, root) {
			continue
		}
		if scopedTypePathContains(ctx, root.ID, owner.ID, map[string]bool{}) {
			return true
		}
	}
	return false
}

// receiverLocalNode finds the local variable with the same name as the receiver within the call source function.
func (r *Resolver) receiverLocalNode(ctx *ResolverContext, e *basetypes.Edge, receiver string) *basetypes.Node {
	if r == nil || r.graph == nil || ctx == nil || e == nil {
		return nil
	}
	// Prefer parser-proven receiver value identities over a lexical name lookup.
	// Multiple receiver values are ambiguous and must not collapse to one local.
	values := basetypes.CallReceiverValues(e.Meta)
	if len(values) > 0 {
		if len(values) != 1 {
			return nil
		}
		local := ctx.nodeByID[values[0]]
		if receiverLocalInCall(local, e) && sameScopeTarget(ctx, local.ID, e.From) {
			return local
		}
		return nil
	}
	return r.receiverLocalByName(ctx, e, receiver)
}

// receiverLocalByName resolves a source identifier without applying receiver
// value identities that may describe a larger selector expression.
func (r *Resolver) receiverLocalByName(ctx *ResolverContext, e *basetypes.Edge, receiver string) *basetypes.Node {
	if r == nil || r.graph == nil || ctx == nil || e == nil || receiver == "" {
		return nil
	}
	if selected, applicable := lexicalReceiverLocal(ctx, e, receiver); applicable {
		return selected
	}
	var best *basetypes.Node
	bestLine := -1
	for _, edge := range ctx.inEdgesByNode[e.From] {
		node := receiverMemberLocal(ctx, edge, receiver, e)
		if node == nil {
			continue
		}
		line := node.StartLine
		if line <= 0 {
			line = edge.Line
		}
		if best == nil || (line <= e.Line && line > bestLine) {
			best = node
			bestLine = line
		}
	}
	return best
}
func lookupReceiverAPIByPath(language, packagePath, receiverType, methodName string) (resolverMethodSpec, bool) {
	if language == "" || packagePath == "" {
		return resolverMethodSpec{}, false
	}
	packagePath = catalogReceiverPackage(language, packagePath, receiverType)
	if method, ok := stdlib.LookupReceiverMethod(language, packagePath, receiverType, methodName); ok && method.ReceiverPackage == "" {
		return resolverMethodSpec{
			signatures: method.Signatures,
			language:   method.Language, packagePath: method.PackagePath,
			receiverType: method.ReceiverType, name: method.Name,
			argCount: method.ArgCount, paramTypes: method.ParamTypes, moduleClass: basetypes.ModuleStandardLibrary,
			origin: basetypes.OriginASTResolved,
		}, true
	}
	if method, ok := externalapi.LookupReceiverMethod(language, packagePath, receiverType, methodName); ok && method.ReceiverPackage == "" {
		return resolverMethodSpec{
			language: method.Language, packagePath: method.PackagePath,
			receiverType: method.ReceiverType, name: method.Name,
			argCount: method.ArgCount, paramTypes: method.ParamTypes, moduleClass: basetypes.ModuleDependency,
			origin: basetypes.OriginASTInferred,
		}, true
	}
	if method, ok := lookupImportedNestedReceiverAPI(language, packagePath, receiverType, methodName); ok {
		return resolverMethodSpec{
			language: method.Language, packagePath: method.PackagePath,
			receiverType: method.ReceiverType, name: method.Name,
			argCount: method.ArgCount, paramTypes: method.ParamTypes, moduleClass: basetypes.ModuleDependency,
			origin: basetypes.OriginASTInferred,
		}, true
	}
	return resolverMethodSpec{}, false
}

// lookupImportedNestedReceiverAPI resolves a nested JVM type only when the
// imported namespace and receiver/name pair identify one catalog method.
// For example, importing okhttp3 exposes the catalog declaration
// okhttp3.Request.Builder.url without widening the match beyond that namespace.
func lookupImportedNestedReceiverAPI(language, packagePath, receiverType, methodName string) (externalapi.Method, bool) {
	if (language != basetypes.LanguageJava && language != basetypes.LanguageKotlin) ||
		packagePath == "" || receiverType == "" || methodName == "" {
		return externalapi.Method{}, false
	}
	var selected externalapi.Method
	for _, candidate := range externalapi.FindReceiverMethodCandidatesByName(language, methodName) {
		method := candidate.Method
		if method.Language != language || method.ReceiverType != receiverType || method.Name != methodName ||
			(method.PackagePath != packagePath && !strings.HasPrefix(method.PackagePath, packagePath+".")) {
			continue
		}
		if selected.Name != "" {
			return externalapi.Method{}, false
		}
		selected = method
	}
	return selected, selected.Name != ""
}
func mergeResolverEdgeEvidence(existing, incoming *basetypes.Edge) {
	if existing == nil || incoming == nil {
		return
	}
	existing.Vias = basetypes.MergeVias(existing.Vias, incoming.Vias)
	if basetypes.OriginScore(incoming.Origin) > basetypes.OriginScore(existing.Origin) {
		existing.Origin = incoming.Origin
	}
	if len(incoming.Meta) == 0 {
		return
	}
	if existing.Meta == nil {
		existing.Meta = make(map[string]any, len(incoming.Meta))
	}
	for key, value := range incoming.Meta {
		if key == basetypes.MetaCandidateExclusions {
			existingValues, _ := basetypes.DecodeCandidateExclusions(existing.Meta[key])
			incomingValues, _ := basetypes.DecodeCandidateExclusions(value)
			merged, err := basetypes.FreezeCandidateExclusions(append(existingValues, incomingValues...))
			if err == nil && merged != nil {
				existing.Meta[key] = merged
			}
			continue
		}
		if key == basetypes.MetaCallablePolicyRejectedReasons || key == basetypes.MetaCallablePolicyIndeterminateReasons {
			existing.Meta[key] = callablepolicy.MergeReasons(existing.Meta[key], value)
			continue
		}
		if key == basetypes.MetaCallablePolicyRejectedCount || key == basetypes.MetaCallablePolicyIndeterminateCount {
			existing.Meta[key] = callablepolicy.MetadataCount(existing.Meta[key]) + callablepolicy.MetadataCount(value)
			continue
		}
		if _, exists := existing.Meta[key]; !exists {
			existing.Meta[key] = value
		}
	}
}
