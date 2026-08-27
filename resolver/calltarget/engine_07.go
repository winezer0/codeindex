// Migrated declarations: api_catalog.go, callsite_index.go, candidate_meta.go, constructor_calls.go, low_value_calls.go, method_set.go, receiver_matching.go, receiver_scope.go, resolve_alias.go, resolve_from.go, resolve_receiver.go, resolve_reexports.go, resolver.go, stdlib_receiver.go.
package calltarget

import (
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/graph/repoutils"
	"github.com/winezer0/codeindex/resolver/passes"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/langmeta/externalapi"
	"github.com/winezer0/parser/langmeta/stdlib"
	"reflect"
	"strings"
	"time"
)

// ResolutionMetrics summarizes the bounded cost and outcomes of the latest ResolveAll run.
type ResolutionMetrics struct {
	Edges                     int            `json:"edges"`
	Resolved                  int            `json:"resolved"`
	Ambiguous                 int            `json:"ambiguous"`
	Unresolved                int            `json:"unresolved"`
	Missing                   int            `json:"missing"`
	External                  int            `json:"external"`
	CandidateEdges            int            `json:"candidate_edges"`
	CandidateCount            int            `json:"candidate_count"`
	MaxCandidates             int            `json:"max_candidates"`
	CandidateMetadataBytes    int            `json:"candidate_metadata_bytes"`
	MaxCandidateMetadataBytes int            `json:"max_candidate_metadata_bytes"`
	CandidateSources          map[string]int `json:"candidate_sources,omitempty"`
	CandidateConflictEdges    int            `json:"candidate_conflict_edges"`
	CandidateTruncatedEdges   int            `json:"candidate_truncated_edges"`
	ReceiverEvidenceEdges     int            `json:"receiver_evidence_edges"`
	ImportEvidenceEdges       int            `json:"import_evidence_edges"`
	WorkspaceEvidenceEdges    int            `json:"workspace_evidence_edges"`
	DynamicEdges              int            `json:"dynamic_edges"`
	DynamicCandidateEdges     int            `json:"dynamic_candidate_edges"`
	DynamicTruncatedEdges     int            `json:"dynamic_truncated_edges"`
	CrossRepoCandidateEdges   int            `json:"cross_repo_candidate_edges"`
	ResolutionDuration        time.Duration  `json:"resolution_duration"`
}

// applyResolvedRelationDecision updates a non-call relation without entering call-target adjudication.
func applyResolvedRelationDecision(edge *basetypes.Edge, target *basetypes.Node, evidence basetypes.ResolutionEvidence, origin, reason string) bool {
	beforeTo, beforeState := edge.To, edge.ResolutionState
	beforeEvidence, beforeOrigin := edge.ResolutionEvidence, edge.Origin
	beforeMeta := cloneCandidateMetadata(edge)
	edge.To = target.ID
	edge.ResolutionState = basetypes.ResolutionResolved
	edge.ResolutionEvidence |= evidence
	if origin != "" {
		edge.Origin = origin
	}
	if edge.Meta == nil {
		edge.Meta = make(map[string]any)
	}
	for _, key := range []string{
		basetypes.MetaCandidateCount, basetypes.MetaCandidateIDs, basetypes.MetaCandidateSource,
		basetypes.MetaCandidateEvidence, basetypes.MetaCandidateStatus,
	} {
		delete(edge.Meta, key)
	}
	edge.Meta[basetypes.MetaResolverReason] = reason
	return beforeTo != edge.To || beforeState != edge.ResolutionState || beforeEvidence != edge.ResolutionEvidence ||
		beforeOrigin != edge.Origin || !reflect.DeepEqual(beforeMeta, cloneCandidateMetadata(edge))
}

// clearResolvedParserMeta clears stale parser resolver markers after exact resolution.
func clearResolvedParserMeta(e *basetypes.Edge) bool {
	if e == nil {
		return false
	}
	changed := false
	if e.Origin == basetypes.OriginASTInferredFallback && basetypes.IsResolvedTarget(e.To) {
		e.Origin = basetypes.OriginASTInferred
		changed = true
	}
	if e.Meta == nil || basetypes.OriginScore(e.Origin) <= 0.4 {
		return changed
	}
	if e.Meta[basetypes.MetaSpeculative] == true {
		delete(e.Meta, basetypes.MetaSpeculative)
		changed = true
	}
	if (e.Origin == basetypes.OriginASTResolved || e.Origin == basetypes.OriginLSPResolved) &&
		e.Meta[basetypes.MetaResolverReason] == basetypes.ResolverReasonCrossFileOrDynamic {
		delete(e.Meta, basetypes.MetaResolverReason)
		changed = true
	}
	return changed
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
	ids := candidateIDs(candidates)
	evidence := make([]basetypes.CandidateEvidence, 0, len(ids))
	for _, id := range ids {
		evidence = append(evidence, basetypes.CandidateEvidence{CandidateID: id, MatchType: "method_set", Reason: reason})
	}
	edge.ResolutionEvidence |= basetypes.EvidenceReceiverType | basetypes.EvidenceTypeInference
	edge.Meta[basetypes.MetaCandidateCount] = len(ids)
	edge.Meta[basetypes.MetaCandidateIDs] = ids
	edge.Meta[basetypes.MetaCandidateSource] = reason
	edge.Meta[basetypes.MetaCandidateEvidence] = evidence
	edge.Meta[basetypes.MetaCandidateStatus] = basetypes.CandidateStatusActive
	edge.Meta[basetypes.MetaResolverReason] = reason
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

func uniqueImportPathTypeCandidate(candidates []*basetypes.Node, importPath string) *basetypes.Node {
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
	exact := typeCandidatesMatching(candidates, func(candidate *basetypes.Node) bool {
		candidatePath := canonicalGraphPath(candidate.FilePath)
		return candidateMatchesImportPath(candidatePath, candidate.RepoPrefix, importPath)
	})
	if len(exact) == 1 {
		return exact[0]
	}
	if len(exact) > 1 {
		return nil
	}
	return nil
}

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

func reexportTargetName(edge *basetypes.Edge, fallback string) string {
	if edge == nil {
		return fallback
	}
	target := basetypes.ParseToNode(edge.To)
	if edge.Meta != nil {
		if name, ok := edge.Meta[basetypes.MetaImportedName].(string); ok && strings.TrimSpace(name) != "" {
			name = strings.TrimSpace(name)
			if name != "*" {
				return name
			}
		}
	}
	if target.Name == "*" {
		if strings.TrimSpace(edge.Alias) != "" && edge.Alias != "*" {
			return "*"
		}
		return fallback
	}
	if strings.TrimSpace(target.Name) != "" && target.Name != "*" {
		return target.Name
	}
	return fallback
}

// queueResolverRetarget applies a canonical target and defers one atomic index update for the resolver batch.
func queueResolverRetarget(ctx *ResolverContext, edge *basetypes.Edge, newTo string) bool {
	if ctx == nil || edge == nil {
		return false
	}
	reindex, changed := graph_store.RetargetEdge(edge, newTo)
	if !changed {
		return false
	}
	if basetypes.IsResolvedTarget(newTo) {
		if edge.Origin == basetypes.OriginASTInferredFallback {
			edge.Origin = basetypes.OriginASTInferred
		}
		if basetypes.OriginScore(edge.Origin) > basetypes.OriginScore(basetypes.OriginTextMatched) && edge.Meta != nil {
			delete(edge.Meta, basetypes.MetaSpeculative)
		}
	}
	ctx.pendingReindexes = append(ctx.pendingReindexes, reindex)
	if ctx.retargetedEdges == nil {
		ctx.retargetedEdges = make(map[*basetypes.Edge]struct{})
	}
	ctx.retargetedEdges[edge] = struct{}{}
	return true
}

func (r *Resolver) removeDuplicateConstructorCall(ctx *ResolverContext, e *basetypes.Edge) bool {
	if e == nil || e.Kind != basetypes.EdgeCalls || !repoutils.IsUnresolvedTarget(e.To) {
		return false
	}
	target, ok := repoutils.ParseUnresolvedTarget(e.To)
	if !ok {
		return false
	}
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
		removed, err := r.graph.RemoveEdgeContext(ctx.context, e.From, e.To, e.Kind)
		return err == nil && removed
	}
	return r.replaceConstructorCallWithInstantiation(ctx, e, target.Name)
}

func (r *Resolver) matchBuiltinCall(ctx *ResolverContext, edge *basetypes.Edge, language, packageName, symbol, typeName string) bool {
	filter, err := r.ensureCallFilter()
	if err != nil || filter == nil || edge == nil || edge.Kind != basetypes.EdgeCalls {
		return false
	}
	candidates := []string{strings.TrimSpace(symbol)}
	if strings.TrimSpace(typeName) != "" && strings.TrimSpace(symbol) != "" {
		candidates = append(candidates, strings.TrimSpace(typeName)+"."+strings.TrimSpace(symbol))
	}
	for _, candidate := range candidates {
		if match, ok := filter.MatchBuiltin(edge, language, packageName, candidate); ok {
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
	roots := typeCandidates(ctx.nodesByName[simpleTypeName(receiverType)])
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
	if r == nil || r.graph == nil || ctx == nil || e == nil || receiver == "" {
		return nil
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
	if method, ok := stdlib.LookupReceiverMethod(language, packagePath, receiverType, methodName); ok {
		return resolverMethodSpec{
			language: method.Language, packagePath: method.PackagePath,
			receiverType: method.ReceiverType, name: method.Name,
			argCount: method.ArgCount, moduleClass: basetypes.ModuleStandardLibrary,
			origin: basetypes.OriginASTResolved,
		}, true
	}
	if method, ok := externalapi.LookupReceiverMethod(language, packagePath, receiverType, methodName); ok {
		return resolverMethodSpec{
			language: method.Language, packagePath: method.PackagePath,
			receiverType: method.ReceiverType, name: method.Name,
			argCount: method.ArgCount, moduleClass: basetypes.ModuleDependency,
			origin: basetypes.OriginASTInferred,
		}, true
	}
	return resolverMethodSpec{}, false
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
		if _, exists := existing.Meta[key]; !exists {
			existing.Meta[key] = value
		}
	}
}
