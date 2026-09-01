// Migrated declarations: callsite_index.go, id_helpers.go, lookup_indexes.go, low_value_calls.go, method_set.go, orphan_cleanup.go, receiver_matching.go, receiver_scope.go, resolve.go, resolve_alias.go, resolve_argof.go, resolve_factory_receiver.go, resolve_from.go, resolve_name.go, resolve_receiver.go, resolve_reexports.go, resolver.go, synthetic_meta.go, synthetic_unresolved.go, type_relations.go.
package calltarget

import (
	"context"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/resolver/callfilter"
	"github.com/winezer0/codeindex/resolver/resolution"
	"github.com/winezer0/parser/basetypes"
	"path"
	"strings"
	"sync"
	"time"
)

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

// firstCallable returns the first callable node satisfying the condition.
func firstCallable(candidates []*basetypes.Node, matches func(*basetypes.Node) bool) *basetypes.Node {
	for _, candidate := range candidates {
		if candidate != nil && isCallableNode(candidate) && matches(candidate) {
			return candidate
		}
	}
	return nil
}

// firstCandidate returns the first candidate node satisfying the condition.
func firstCandidate(candidates []*basetypes.Node, matches func(*basetypes.Node) bool) *basetypes.Node {
	for _, candidate := range candidates {
		if candidate != nil && matches(candidate) {
			return candidate
		}
	}
	return nil
}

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
	from     string
	file     string
	line     int
	method   string
	receiver string
	argCount string
}

// callsiteCalls returns calls emitted at the same location as edge.
func (ctx *ResolverContext) callsiteCalls(edge *basetypes.Edge) []*basetypes.Edge {
	if ctx == nil || edge == nil {
		return nil
	}
	key := callsiteKey{file: canonicalGraphPath(edge.SourceFile), line: edge.Line}
	return ctx.callsBySite[key]
}
func methodOwnerTypeNode(ctx *ResolverContext, method *basetypes.Node) *basetypes.Node {
	if ctx == nil || method == nil {
		return nil
	}
	return uniqueMethodSetTypeNode(typeCandidates(ctx.nodesByName[simpleTypeName(method.TypeName)]), func(candidate *basetypes.Node) bool {
		return sameMethodSetNamespace(method, candidate)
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

// uniqueCallableCandidate returns the candidate when the match result is unique; does not resolve on ambiguity.
func uniqueCallableCandidate(candidates []*basetypes.Node, matches func(*basetypes.Node) bool) *basetypes.Node {
	matched := callableCandidates(candidates, matches)
	if len(matched) != 1 {
		return nil
	}
	return matched[0]
}
func uniqueTypeCandidateInFile(candidates []*basetypes.Node, targetFile *basetypes.Node) *basetypes.Node {
	if targetFile == nil || targetFile.FilePath == "" {
		return nil
	}
	return uniqueTypeCandidate(candidates, func(candidate *basetypes.Node) bool {
		return canonicalGraphPath(candidate.FilePath) == canonicalGraphPath(targetFile.FilePath)
	})
}

// resolveFromByCallsite aligns the dataflow source to the resolved call target at the same callsite.
func (r *Resolver) resolveFromByCallsite(ctx *ResolverContext, e *basetypes.Edge, targetName string) (bool, error) {
	candidate, err := r.resolveFromByCallsiteCandidate(ctx, e, targetName)
	if err != nil || candidate == "" {
		return false, err
	}
	return rewriteEdgeFrom(ctx.context, r.graph, e, candidate, basetypes.OriginASTResolved), nil
}

// resolveValueFlowFromType resolves constructor-style dataflow sources to concrete type nodes.
func (r *Resolver) resolveValueFlowFromType(ctx *ResolverContext, e *basetypes.Edge, typeName string) bool {
	candidate := valueFlowTypeCandidate(ctx, e, typeName)
	if candidate == nil {
		return false
	}
	return rewriteEdgeFrom(ctx.context, r.graph, e, candidate.ID, basetypes.OriginASTResolved)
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
	graph               graph_store.ContextGraphWriter
	workspaceMembership WorkspaceMembership
	callFilter          *callfilter.Filter
	callFilterErr       error
	filterStats         callfilter.Stats
	resolveMu           sync.Mutex
}

// SetCallFilter installs the exact-match low-value call filter used by resolver passes.
func (r *Resolver) SetCallFilter(filter *callfilter.Filter) {
	if r == nil {
		return
	}
	r.callFilter = filter
	r.callFilterErr = nil
}

// MeasureResolutionMetrics summarizes the final persisted call-edge state.
func MeasureResolutionMetrics(ctx context.Context, graph graph_store.ContextReader, duration time.Duration) (ResolutionMetrics, error) {
	edges, err := graph_store.ReadAllEdgesStrict(ctx, graph)
	if err != nil {
		return ResolutionMetrics{}, err
	}
	return SummarizeResolutionMetrics(edges, duration), nil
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
	toNode := basetypes.ParseToNode(target)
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
	tn := basetypes.ParseUnifiedNodeID(id)
	if tn.NodeKind == basetypes.KindModule && tn.PkgName != "" {
		return tn.PkgName
	}
	return parseModulePath(id)
}
func (ctx *ResolverContext) isFilteredCall(edge *basetypes.Edge) bool {
	if ctx == nil || edge == nil {
		return false
	}
	_, ok := ctx.filteredKeys[basetypes.EdgeKeyOf(edge)]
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
	if candidate, _ := node.Meta["candidate"].(bool); candidate {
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

// sameCallsite checks whether two edges originate from the same source callsite.
func sameCallsite(left, right *basetypes.Edge) bool {
	if left == nil || right == nil {
		return false
	}
	return canonicalGraphPath(left.SourceFile) == canonicalGraphPath(right.SourceFile) && left.Line == right.Line
}
func copyEdgeResolution(target, source *basetypes.Edge) {
	target.TargetModuleClass = source.TargetModuleClass
	target.ResolutionState = source.ResolutionState
	target.TargetRelation = source.TargetRelation
	target.ResolutionEvidence = source.ResolutionEvidence
	target.BoundaryKind = source.BoundaryKind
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
	candidate := findReExportedCandidate(ctx, request.Edge, imported, make(map[string]struct{}))
	if candidate.node == nil {
		return false
	}
	return resolveAliasCandidate(ctx, request.Edge, candidate.node)
}

var _ = sync.WaitGroup{}
