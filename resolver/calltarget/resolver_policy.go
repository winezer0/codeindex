// Resolver policy, context ownership, metrics, and shared identity rules.
package calltarget

import (
	"path"
	"strings"
	"sync"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/resolver/callablepolicy"
	"github.com/winezer0/codeindex/resolver/callfilter"
	"github.com/winezer0/codeindex/resolver/callresolution"
	"github.com/winezer0/codeindex/resolver/resolution"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/modelutils/callable"
)

// callablePolicyDecision supplies graph ancestry and evaluates callable policy.
func callablePolicyDecision(ctx *ResolverContext, edge *basetypes.Edge, candidate *basetypes.Node, language string) callablepolicy.Decision {
	if language == basetypes.LanguageCpp {
		if declaration := cppCallDeclaration(ctx, edge, candidate); declaration != nil {
			decision := callablePolicyDecision(ctx, edge, declaration, language)
			if !cppSourceDeclarationProven(ctx, edge, declaration) {
				return callablepolicy.MergeDecisions(decision, callablepolicy.Decision{Compatibility: callablepolicy.Indeterminate, Reason: callablepolicy.ReasonVisibilityContextUnknown})
			}
			return decision
		}
	}
	caller := callerForPolicy(ctx, edge)
	subtype := callerSubtypeFact(ctx, caller, candidate)
	call := callablepolicy.ContextFromNodes(edge, caller, language, subtype)
	container := methodOwnerTypeNode(ctx, candidate)
	if language == basetypes.LanguageCSharp && csharpEnclosingPrivateOwner(ctx, caller, container) {
		call.CallerOwner = callablepolicy.Owner(candidate)
	}
	if language == basetypes.LanguageCpp && cppSameDeclaredOwner(ctx, caller, candidate) {
		call.CallerOwner = callablepolicy.Owner(candidate)
	}
	decision := callablepolicy.Evaluate(call, callablepolicy.FactsFromNode(candidate, container))
	if candidate != nil && candidate.TypeName != "" && (candidate.AccessScopeState == basetypes.AccessScopeStateIncomplete || candidate.AccessScopeState == basetypes.AccessScopeStateUnknown || candidate.AccessScopeState == basetypes.AccessScopeStateParsed) && container == nil && candidate.ResolutionState != basetypes.ResolutionExternal && candidate.DeclarationOrigin != basetypes.DeclarationSynthetic && !isSyntheticNode(candidate) {
		return callablepolicy.MergeDecisions(decision, callablepolicy.Decision{Compatibility: callablepolicy.Indeterminate, Reason: callablepolicy.ReasonContainerAccessUnknown})
	}
	if container == nil || container.ID == candidate.ID {
		return decision
	}
	if container.AccessScopeState == basetypes.AccessScopeStateIncomplete && candidatePublicWithoutBoundary(candidate) {
		return decision
	}
	return callablepolicy.MergeDecisions(decision, callablepolicy.Evaluate(call, callablepolicy.FactsFromNode(container, nil)))
}

func candidatePublicWithoutBoundary(candidate *basetypes.Node) bool {
	if candidate == nil || len(callable.AccessScopes(candidate)) != 0 || candidate.Meta == nil {
		return false
	}
	visibility, _ := candidate.Meta[basetypes.MetaVisibility].(string)
	return strings.EqualFold(strings.TrimSpace(visibility), basetypes.VisibilityPublic)
}

// callablePolicyAllowsResolution prevents unresolved constraints from becoming exact targets.
func callablePolicyAllowsResolution(ctx *ResolverContext, edge *basetypes.Edge, candidate *basetypes.Node) bool {
	if edge == nil || edge.Kind != basetypes.EdgeCalls || candidate == nil {
		return true
	}
	decision := callablePolicyDecision(ctx, edge, candidate, languageHint(edge, callerForPolicy(ctx, edge)))
	if decision.Compatibility == callablepolicy.Compatible {
		return true
	}
	if decision.Compatibility == callablepolicy.Indeterminate {
		annotateCandidateEvidence(ctx, edge, []*basetypes.Node{candidate}, callablepolicy.MatchType, decision.Reason, "", candidate.Name)
	} else {
		if edge.Meta == nil {
			edge.Meta = make(map[string]any)
		}
		edge.Meta[basetypes.MetaResolverReason] = decision.Reason
	}
	return false
}

// callerSubtypeFact derives scoped subtype compatibility from resolver indexes.
func callerSubtypeFact(ctx *ResolverContext, caller, candidate *basetypes.Node) callablepolicy.OptionalBool {
	if ctx != nil {
		callerOwnerNode := methodOwnerTypeNode(ctx, caller)
		candidateOwnerNode := methodOwnerTypeNode(ctx, candidate)
		if callerOwnerNode != nil && candidateOwnerNode != nil {
			return callablepolicy.OptionalBool{Known: true, Value: scopedTypePathContains(ctx, callerOwnerNode.ID, candidateOwnerNode.ID, make(map[string]bool))}
		}
	}
	callerOwner := simpleTypeName(callablepolicy.Owner(caller))
	candidateOwner := simpleTypeName(callablepolicy.Owner(candidate))
	if ctx == nil || callerOwner == "" || candidateOwner == "" {
		return callablepolicy.OptionalBool{}
	}
	return callablepolicy.OptionalBool{Known: true, Value: typeParentPathContains(ctx.typeParents, callerOwner, candidateOwner, make(map[string]bool))}
}

// typeParentPathContains checks the fallback simple-name inheritance graph.
func typeParentPathContains(parents map[string]map[string]struct{}, current, target string, seen map[string]bool) bool {
	if current == "" || seen[current] {
		return false
	}
	if current == target {
		return true
	}
	seen[current] = true
	for parent := range parents[current] {
		if typeParentPathContains(parents, parent, target, seen) {
			return true
		}
	}
	return false
}

// callablePolicyCacheKey includes normalized policy and graph ancestry facts.
func callablePolicyCacheKey(ctx *ResolverContext, edge *basetypes.Edge, candidate *basetypes.Node, language string) string {
	caller := callerForPolicy(ctx, edge)
	container := methodOwnerTypeNode(ctx, candidate)
	return callablepolicy.CacheKey(edge, caller, candidate, language, callerSubtypeFact(ctx, caller, candidate)) + "\x00" + callablepolicy.DeclarationCacheKey(container)
}

// callerForPolicy returns the call-site owner node.
func callerForPolicy(ctx *ResolverContext, edge *basetypes.Edge) *basetypes.Node {
	if ctx == nil || edge == nil {
		return nil
	}
	return ctx.nodeByID[edge.From]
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
func moduleFileMatchesImport(candidatePath, importPath string) bool {
	candidatePath = strings.TrimPrefix(canonicalGraphPath(candidatePath), "./")
	importPath = strings.TrimPrefix(canonicalGraphPath(importPath), "./")
	if candidatePath == "" || importPath == "" {
		return false
	}
	withoutExt := strings.TrimSuffix(candidatePath, path.Ext(candidatePath))
	return withoutExt == importPath
}

// firstCandidate returns the first candidate node satisfying the condition.

// TakeCallFilterStats returns and clears resolver-side filtering statistics.
func (r *Resolver) TakeCallFilterStats() callfilter.Stats {
	if r == nil {
		return callfilter.Stats{}
	}
	stats := r.filterStats.Clone()
	r.filterStats = callfilter.Stats{}
	return stats
}
func syntheticNodeMeta(extra map[string]any) map[string]any {
	meta := map[string]any{
		basetypes.MetaSynthetic: true,
	}
	for k, v := range extra {
		meta[k] = v
	}
	return meta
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
func syntheticTypeRelationNodeKind(edgeKind basetypes.EdgeKind, targetKind basetypes.NodeKind) basetypes.NodeKind {
	if targetKind != "" {
		return targetKind
	}
	if edgeKind == basetypes.EdgeImplements {
		return basetypes.KindInterface
	}
	return basetypes.KindType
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

type unresolvedCallsiteKey struct {
	from       string
	file       string
	line       int
	col        int
	site       string
	occurrence string
	method     string
	receiver   string
	argCount   string
}

// callsiteCalls returns calls emitted at the same location as edge.
func (ctx *ResolverContext) callsiteCalls(edge *basetypes.Edge) []*basetypes.Edge {
	if ctx == nil || edge == nil {
		return nil
	}
	key := callsiteKey{file: canonicalGraphPath(edge.SourceFile), line: edge.Line}
	calls := filterCallsiteCallsByColumn(ctx.callsBySite[key], edge.SourceCol)
	if len(ctx.discardedEdges) > 0 {
		active := make([]*basetypes.Edge, 0, len(calls))
		for _, call := range calls {
			if _, discarded := ctx.discardedEdges[call]; !discarded {
				active = append(active, call)
			}
		}
		calls = active
	}
	caller, _ := edge.Meta[basetypes.MetaCallerCallable].(string)
	callSite, _ := edge.Meta[basetypes.MetaCallSiteID].(string)
	occurrence, _ := edge.Meta[basetypes.MetaOccurrenceID].(string)
	if occurrence != "" {
		matched := make([]*basetypes.Edge, 0, 1)
		for _, call := range calls {
			if call == nil || caller != "" && call.From != caller || call.Meta[basetypes.MetaOccurrenceID] != occurrence {
				continue
			}
			if callSite != "" && call.Meta[basetypes.MetaCallSiteID] != callSite {
				continue
			}
			matched = append(matched, call)
		}
		return matched
	}
	if callSite == "" && caller == "" {
		return calls
	}
	matched := make([]*basetypes.Edge, 0, len(calls))
	for _, call := range calls {
		if call == nil || caller != "" && call.From != caller {
			continue
		}
		if callSite != "" && call.Meta[basetypes.MetaCallSiteID] != callSite {
			continue
		}
		matched = append(matched, call)
	}
	return matched
}
func methodOwnerTypeNode(ctx *ResolverContext, method *basetypes.Node) *basetypes.Node {
	if ctx == nil || method == nil {
		return nil
	}
	if method.Language == basetypes.LanguageCSharp {
		if owner := csharpDirectOwner(ctx, method); owner != nil {
			return owner
		}
	}
	return uniqueMethodSetTypeNode(callresolution.FilterTypeNodes(ctx.nodesByName[simpleTypeName(method.TypeName)]), func(candidate *basetypes.Node) bool {
		return callresolution.SameMethodSetNamespace(method, candidate)
	})
}
func appendUniqueMethodSetRelation(relations []methodSetRelation, relation methodSetRelation) []methodSetRelation {
	for _, existing := range relations {
		if existing == relation {
			return relations
		}
	}
	return append(relations, relation)
}

// edgeReceiverType returns the normalized receiver type evidence on an edge.
func edgeReceiverType(e *basetypes.Edge) string {
	if e == nil || e.Meta == nil {
		return ""
	}
	receiverType, _ := e.Meta[basetypes.MetaReceiverType].(string)
	return simpleTypeName(receiverType)
}

// receiverMatchedCandidate returns a candidate only when its evidence is strong.
func receiverMatchedCandidate(ctx *ResolverContext, candidates []*basetypes.Node, receiverType string, edge *basetypes.Edge) *basetypes.Node {
	candidate, origin := receiverCandidateDecision(ctx, candidates, receiverType, edge)
	if origin != basetypes.OriginASTResolved {
		return nil
	}
	return candidate
}

// receiverTypePackageMismatch rejects a candidate outside an explicit package.
func receiverTypePackageMismatch(receiverType string, candidate *basetypes.Node) bool {
	qualifier := qualifiedReceiverPackage(receiverType)
	if qualifier == "" || candidate == nil || candidate.PkgName == "" {
		return false
	}
	return candidate.PkgName != qualifier && !strings.HasSuffix(candidate.PkgName, "."+qualifier)
}

func uniqueTypeCandidateInFile(candidates []*basetypes.Node, targetFile *basetypes.Node) *basetypes.Node {
	return callresolution.ResolveScopedImport(callresolution.ScopedImportRequest{FileCandidates: candidatesInFile(callresolution.FilterTypeNodes(candidates), targetFile)})
}

// edgeReceiverName reads the receiver variable name from a member call.
func edgeReceiverName(e *basetypes.Edge) string {
	if e == nil || e.Meta == nil {
		return ""
	}
	receiver, _ := e.Meta[basetypes.MetaReceiver].(string)
	return strings.TrimSpace(receiver)
}

// edgeHasBoolMeta checks whether the edge metadata boolean flag is true.
func edgeHasBoolMeta(edge *basetypes.Edge, key string) bool {
	if edge == nil || edge.Meta == nil {
		return false
	}
	value, _ := edge.Meta[key].(bool)
	return value
}

type Resolver struct {
	graph                         graph_store.ContextGraphWriter
	workspaceMembership           WorkspaceMembership
	callFilter                    *callfilter.Filter
	callFilterErr                 error
	filterStats                   callfilter.Stats
	resolveMu                     sync.Mutex
	lexicalReuse                  resolverLexicalReuse
	stdlibCallableFallbackEnabled bool
}

// SetStdlibCallableFallbackEnabled controls low-confidence package-level callable materialization.
func (r *Resolver) SetStdlibCallableFallbackEnabled(enabled bool) {
	if r != nil {
		r.stdlibCallableFallbackEnabled = enabled
	}
}

// SetCallFilter installs the exact-match low-value call filter used by resolver passes.
func (r *Resolver) SetCallFilter(filter *callfilter.Filter) {
	if r == nil {
		return
	}
	r.callFilter = filter
	r.callFilterErr = nil
}

func markSyntheticEdge(edge *basetypes.Edge, reason string) {
	if edge.Meta == nil {
		edge.Meta = make(map[string]any)
	}
	edge.Meta[basetypes.MetaSynthetic] = true
	edge.Origin = basetypes.OriginSpeculative
	edge.Meta[basetypes.MetaResolverReason] = reason
}
func parseModulePath(target string) string {
	toNode := basetypes.ToNodeFromID(target)
	if toNode.NodeKind == basetypes.KindModule && toNode.PkgName != "" {
		return toNode.PkgName
	}
	return ""
}
func lastPathComp(path string) string {
	parts := strings.Split(path, "/")
	if len(parts) == 0 {
		return path
	}
	return parts[len(parts)-1]
}
func extractModulePath(id string) string {
	tn := basetypes.ToNodeFromID(id)
	if tn.NodeKind == basetypes.KindModule && tn.PkgName != "" {
		return tn.PkgName
	}
	return parseModulePath(id)
}
func (ctx *ResolverContext) isFilteredCall(edge *basetypes.Edge) bool {
	if ctx == nil || edge == nil {
		return false
	}
	// Merged duplicate objects must not re-enter later resolution passes.
	if _, discarded := ctx.discardedEdges[edge]; discarded {
		return true
	}
	key := basetypes.EdgeKeyOf(edge)
	if _, ok := ctx.filteredKeys[key]; ok {
		return true
	}
	_, ok := ctx.supersededInterfaceCallKeys[key]
	return ok
}
func embeddedPointer(edge *basetypes.Edge) bool {
	if edge == nil || edge.Meta == nil {
		return false
	}
	pointer, _ := edge.Meta[basetypes.MetaEmbeddedPointer].(bool)
	return pointer
}
func methodReceiverAllowed(method *basetypes.Node, pointer bool) bool {
	if method == nil || method.Meta == nil {
		return true
	}
	receiverPointer, _ := method.Meta[basetypes.MetaRecvIsPtr].(bool)
	return !receiverPointer || pointer
}
func orphanSyntheticNode(node *basetypes.Node) bool {
	if node == nil || node.Meta == nil {
		return false
	}
	if basetypes.IsCandidateNode(node) {
		return false
	}
	synthetic, _ := node.Meta[basetypes.MetaSynthetic].(bool)
	return synthetic
}

// resolverNodeKey returns a stable ordering key for resolver candidates.
func resolverNodeKey(node *basetypes.Node) string {
	if node == nil {
		return ""
	}
	return node.ID + "\x00" + string(node.Kind) + "\x00" + canonicalGraphPath(node.FilePath)
}
func uniqueTypeCandidate(candidates []*basetypes.Node, matches func(*basetypes.Node) bool) *basetypes.Node {
	matched := typeCandidatesMatching(candidates, matches)
	if len(matched) != 1 {
		return nil
	}
	return matched[0]
}

func copyEdgeResolution(target, source *basetypes.Edge) {
	target.TargetModuleClass = source.TargetModuleClass
	target.ResolutionState = source.ResolutionState
	target.TargetRelation = source.TargetRelation
	target.ResolutionEvidence = source.ResolutionEvidence
	target.CallBoundaryKind = source.CallBoundaryKind
}

// isPriorReturnsTo identifies a return binding that predates the method call.
func isPriorReturnsTo(edge *basetypes.Edge, call *basetypes.Edge) bool {
	if edge == nil || call == nil || edge.Kind != basetypes.EdgeReturnsTo {
		return false
	}
	return edge.Line <= call.Line || call.Line <= 0
}

// isValueNodeCandidate checks whether the node can serve as an expression value source.
func isValueNodeCandidate(node *basetypes.Node) bool {
	if node == nil {
		return false
	}
	return node.Kind == basetypes.KindLocal || node.Kind == basetypes.KindParam || node.Kind == basetypes.KindField
}

// unresolvedSymbolName preserves member expressions; otherwise returns the simple name.
func unresolvedSymbolName(name string) string {
	if strings.Contains(name, ".") {
		return strings.TrimPrefix(name, "*.")
	}
	return simpleTypeName(name)
}
func (r *Resolver) resolveReExportedSymbol(ctx *ResolverContext, request resolution.Request, imported importedSymbol) bool {
	candidate := findReExportedCandidate(ctx, request.Edge, imported)
	if candidate.node == nil {
		return false
	}
	return resolveAliasCandidate(ctx, request.Edge, candidate.node)
}

var _ = sync.WaitGroup{}
