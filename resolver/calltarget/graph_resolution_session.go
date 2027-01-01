// Graph session loading, persisted facts, and public synthesis entry points.
package calltarget

import (
	"context"
	"strings"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/resolver/passes"
	"github.com/winezer0/codeindex/resolver/resolution"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/modelutils/dynamicdispatch"
)

// stabilizeCandidateCallTargets promotes compiler-confirmed external targets and rejects all other candidate targets.
func (r *Resolver) stabilizeCandidateCallTargets(runCtx context.Context, edges []*basetypes.Edge, nodes map[string]*basetypes.Node) ([]graph_store.EdgeReindex, error) {
	batch := make([]graph_store.EdgeReindex, 0)
	for _, edge := range edges {
		if edge == nil || edge.Kind != basetypes.EdgeCalls || edge.HasUnresolvedTarget() {
			continue
		}
		target := nodes[edge.To]
		if !basetypes.IsCandidateNode(target) {
			continue
		}
		if authoritativeExternalCandidateCall(edge) {
			canonical := graph_store.CloneNode(target)
			delete(canonical.Meta, basetypes.MetaCandidate)
			if err := r.graph.AddNodeContext(runCtx, canonical); err != nil {
				return batch, err
			}
			nodes[canonical.ID] = canonical
			continue
		}
		targetRef := target.IdentityTarget()
		targetRef.IsResolved = false
		targetRef.ID = ""
		targetRef.FilePath = ""
		targetRef.StartLine = 0
		targetRef.StartCol = 0
		replacement := graph_store.CloneEdge(edge)
		update, changed := graph_store.RetargetUnresolvedEdge(replacement, targetRef)
		if !changed {
			continue
		}
		// The final read may borrow live graph edges. Never write back to that pointer.
		update.Original = nil
		replacement.ResolutionState = basetypes.ResolutionUnresolved
		replacement.TargetModuleClass = basetypes.ModuleUnknown
		replacement.ResolutionEvidence = basetypes.EvidenceHeuristic
		replacement.Origin = basetypes.OriginTextMatched
		annotateCandidateEvidence(nil, replacement, []*basetypes.Node{target}, basetypes.CandidateMatchName, basetypes.ResolverReasonCandidateTargetRejected, "", "")
		batch = append(batch, update)
	}
	return batch, nil
}

func authoritativeExternalCandidateCall(edge *basetypes.Edge) bool {
	if edge == nil || !basetypes.IsExternalEdge(edge) {
		return false
	}
	return edge.Origin == basetypes.OriginLSPResolved || edge.Origin == basetypes.OriginLSPDispatch
}

// callArity reads the argument range at the call site from the edge or unresolved target.
func callArity(e *basetypes.Edge) (basetypes.ArityRange, bool) {
	if e == nil {
		return basetypes.ArityRange{}, false
	}
	if e.ArgCount != nil {
		return *e.ArgCount, true
	}
	target := e.TargetIdentity()
	if target.ArgCount == nil {
		return basetypes.ArityRange{}, false
	}
	return *target.ArgCount, true
}

// localImportModulePath returns the package path of a local import module.
func localImportModulePath(ctx context.Context, g graph_store.ContextReader, edge *basetypes.Edge) (string, error) {
	if edge == nil || basetypes.IsExternalEdge(edge) {
		return "", nil
	}
	target, err := graph_store.ReadNodeStrict(ctx, g, edge.To)
	if err != nil {
		return "", err
	}
	if target == nil || target.Kind != basetypes.KindModule {
		return "", nil
	}
	return canonicalGraphPath(target.PkgName), nil
}

// receiverTargetConflicts reports whether a persisted method target violates hard receiver evidence.
func receiverTargetConflicts(edge *basetypes.Edge, targetNode *basetypes.Node) bool {
	if receiverConstraintModeOf(edge) != receiverConstraintHard {
		return false
	}
	targetType := ""
	if targetNode != nil {
		targetType = simpleTypeName(targetNode.TypeName)
	}
	if targetType == "" && edge != nil {
		targetType = simpleTypeName(edge.TargetIdentity().TypeName)
	}
	return targetType != "" && targetType != edgeReceiverType(edge)
}
func receiverNodeScopeMatches(ctx *ResolverContext, edge *basetypes.Edge, node *basetypes.Node) bool {
	if ctx == nil || edge == nil || node == nil {
		return false
	}
	caller := ctx.nodeByID[edge.From]
	if caller == nil {
		return true
	}
	if caller.ScopeID != "" {
		return node.ScopeID == "" || node.ScopeID == caller.ScopeID
	}
	callerPkg := pkgName(caller)
	return callerPkg == "" || node.PkgName == "" || node.PkgName == callerPkg
}

// resolverEdges returns a stable graph-wide edge snapshot for resolver passes.
// resolvedCallTargetNameMatches checks whether the resolved call target matches the given name.
func (r *Resolver) resolvedCallTargetNameMatches(ctx *ResolverContext, call *basetypes.Edge, targetName string) (bool, error) {
	if resolvedCallTargetMatches(ctx, call, targetName) {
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

// resolveImplicitReceiverCall resolves implicit this method calls through the owning type of the call source method.
func (r *Resolver) resolveImplicitReceiverCall(ctx *ResolverContext, e *basetypes.Edge, methodName string) bool {
	if dynamicdispatch.IsEdge(e) {
		return false
	}
	receiverType := r.implicitReceiverType(ctx, e)
	if receiverType == "" || methodName == "" {
		return false
	}
	candidates := filterCallCandidates(ctx, e, ctx.nodesByName[methodName], languageHint(e, r.callerNode(ctx, e)))
	if candidate, origin := receiverCandidateDecision(ctx, candidates, receiverType, e); candidate != nil {
		applyResolvedDecision(ctx, e, candidate, basetypes.EvidenceReceiverType, origin, basetypes.ResolverReasonImplicitReceiver)
		return e.To == candidate.ID && e.ResolutionState == basetypes.ResolutionResolved
	}
	return false
}
func inheritSyntheticNodeContext(tn *basetypes.ToNode, language *string, node *basetypes.Node) {
	if node == nil {
		return
	}
	if tn.PkgName == "" {
		tn.PkgName = pkgName(node)
	}
	if tn.ScopeID == "" {
		tn.ScopeID = node.ScopeID
	}
	if language != nil && *language == "" {
		*language = node.Language
	}
}

// hasStrongCallsiteEvidence reads the existing line bucket without narrowing legacy evidence by column.
func hasStrongCallsiteEvidence(ctx *ResolverContext, edge *basetypes.Edge) bool {
	if ctx == nil || edge == nil {
		return false
	}
	key := callsiteKey{file: canonicalGraphPath(edge.SourceFile), line: edge.Line}
	for _, candidate := range ctx.callsBySite[key] {
		if candidate == nil || candidate == edge || candidate.Kind != basetypes.EdgeCalls {
			continue
		}
		if candidate.SourceFile == edge.SourceFile && candidate.Line == edge.Line && candidate.Origin != basetypes.OriginTextMatched {
			return true
		}
	}
	return false
}
func materializeBuiltinSymbolNode(ctx context.Context, g graph_store.ContextGraphWriter, tn basetypes.ToNode, fallback *basetypes.Node) (*basetypes.Node, error) {
	node, err := graph_store.MaterializeResolvedNode(tn)
	if err != nil {
		return nil, err
	}
	// Catalog builtins have no source container visibility boundary.
	node.AccessScopeState = basetypes.AccessScopeStateComplete
	node.AccessScopes = []basetypes.AccessScopeFact{{Scope: basetypes.AccessScopeUnrestricted, Origin: basetypes.AccessScopeOriginDeclaration}}
	registry, _ := g.(graph_store.ScopeRegistry)
	if err := graph_store.PopulateNodeScopeContext(ctx, registry, node, fallback); err != nil {
		return nil, err
	}
	node.InitNodeID()
	return node, nil
}
func cloneCandidateMetadata(edge *basetypes.Edge) map[string]any {
	if edge == nil || edge.Meta == nil {
		return nil
	}
	return map[string]any{
		basetypes.MetaCandidateCount:     edge.Meta[basetypes.MetaCandidateCount],
		basetypes.MetaCandidateTotal:     edge.Meta[basetypes.MetaCandidateTotal],
		basetypes.MetaCandidateLimit:     edge.Meta[basetypes.MetaCandidateLimit],
		basetypes.MetaCandidateTruncated: edge.Meta[basetypes.MetaCandidateTruncated],
		basetypes.MetaCandidateSource:    edge.Meta[basetypes.MetaCandidateSource],
		basetypes.MetaCandidateEvidence:  edge.Meta[basetypes.MetaCandidateEvidence],
		basetypes.MetaCandidateStatus:    edge.Meta[basetypes.MetaCandidateStatus],
		basetypes.MetaResolverReason:     edge.Meta[basetypes.MetaResolverReason],
	}
}
func (ctx *ResolverContext) importBindingFileKeyForEdge(edge *basetypes.Edge) importBindingFileKey {
	if edge == nil {
		return importBindingFileKey{}
	}
	key := importBindingFileKey{filePath: canonicalGraphPath(edge.SourceFile)}
	if node := ctx.nodeByID[edge.From]; node != nil {
		key.scopeID = node.ScopeID
		if key.filePath == "" {
			key.filePath = canonicalGraphPath(node.FilePath)
		}
	}
	if key.scopeID == "" && key.filePath != "" {
		var matched importBindingFileKey
		for candidate := range ctx.importAliasesByFile {
			if candidate.filePath != key.filePath {
				continue
			}
			if matched.scopeID != "" && matched.scopeID != candidate.scopeID {
				return key
			}
			matched = candidate
		}
		if matched.scopeID != "" {
			return matched
		}
	}
	return key
}
func uniqueMethodSetTypeNode(candidates []*basetypes.Node, matches func(*basetypes.Node) bool) *basetypes.Node {
	var result *basetypes.Node
	for _, candidate := range candidates {
		if !isMethodSetTypeNode(candidate) || !matches(candidate) {
			continue
		}
		if result != nil && result.ID != candidate.ID {
			return nil
		}
		result = candidate
	}
	return result
}

// buildResolverContextInSession isolates fresh mutable indexes and optional immutable fact reuse.
func (r *Resolver) buildResolverContextInSession(ctx context.Context) (*ResolverContext, error) {
	reuse := &r.lexicalReuse
	reuse.mu.Lock()
	if reuse.users == 0 {
		reuse.mu.Unlock()
		return r.buildResolverContextSnapshot(ctx, nil)
	}
	defer reuse.mu.Unlock()
	result, err := r.buildResolverContextSnapshot(ctx, reuse.decoded)
	if err == nil && result != nil {
		reuse.decoded = result.lexical.decoded
	}
	return result, err
}

// buildResolverContextSnapshot reads all mutable facts from one fresh backend snapshot.
func (r *Resolver) buildResolverContextSnapshot(ctx context.Context, previous map[string]resolverLexicalSnapshot) (*ResolverContext, error) {
	var result *ResolverContext
	err := graph_store.WithContextFactSession(ctx, r.graph, func(reader graph_store.ContextFactReader) error {
		var err error
		result, err = buildResolverContextWithReuse(ctx, reader, previous)
		return err
	})
	return result, err
}

// importedSymbolFromRequest restores the internal import candidate from the runtime request.
func importedSymbolFromRequest(request resolution.Request) (importedSymbol, bool) {
	if request.Import == nil || request.Import.ImportedName == "" {
		return importedSymbol{}, false
	}
	return importedSymbol{
		localName: request.Import.LocalName, name: request.Import.ImportedName,
		importPath: request.Import.ImportPath, declaredPackageName: request.Import.DeclaredPackageName,
		targetFileID: request.Import.TargetFileID, targetUnitID: request.Import.TargetUnitID, bindingKind: request.Import.BindingKind,
		resolutionSource: request.Import.ResolutionSource, origin: request.Import.Origin,
		moduleClass: request.Import.ModuleClass, resolutionState: request.Import.ResolutionState,
	}, true
}

// receiverLocalInCall limits factory inference to locals owned by the call's function and scope.
func receiverLocalInCall(local *basetypes.Node, call *basetypes.Edge) bool {
	if local == nil || call == nil {
		return false
	}
	if local.Kind != basetypes.KindLocal && local.Kind != basetypes.KindVariable {
		return false
	}
	if local.FilePath != "" && call.SourceFile != "" && local.FilePath != call.SourceFile {
		return false
	}
	return local.StartLine <= call.Line || call.Line <= 0
}

func simpleTypeName(name string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		return ""
	}
	if idx := strings.LastIndex(name, "."); idx >= 0 {
		name = name[idx+1:]
	}
	if idx := strings.LastIndex(name, "::"); idx >= 0 {
		name = name[idx+2:]
	}
	return strings.TrimSpace(name)
}

// SynthesizeExternalCalls creates placeholder nodes for external calls.
func (r *Resolver) SynthesizeExternalCalls(ctx context.Context) (int, error) {
	if ctx == nil {
		return 0, graph_store.ErrNilContext
	}
	filter, err := r.ensureCallFilter()
	if err != nil {
		return 0, err
	}
	count, stats, err := passes.SynthesizeExternalCallsWithFilterOptions(ctx, r.graph, filter, passes.ExternalCallOptions{EnableStdlibCallableFallback: r.stdlibCallableFallbackEnabled})
	r.filterStats.Merge(stats)
	return count, err
}

// exactImportPath extracts the exact package path carried by parser/import binding metadata.
func exactImportPath(edge *basetypes.Edge) string {
	if edge == nil {
		return ""
	}
	if edge.Meta != nil {
		if path, ok := edge.Meta[basetypes.MetaImportPath].(string); ok && strings.TrimSpace(path) != "" {
			return strings.TrimSpace(path)
		}
	}
	target := edge.TargetIdentity()
	return strings.TrimSpace(target.PkgName)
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
	if _, exists := parents[parent]; exists {
		return
	}
	parents[parent] = struct{}{}
	clear(ctx.callCandidateCache)
}

// typeNameFromEdgeTarget reads a materialized declaration or its attached target facts.
func typeNameFromEdgeTarget(ctx *ResolverContext, edge *basetypes.Edge) string {
	if edge == nil {
		return ""
	}
	if node := ctx.nodeByID[edge.To]; node != nil {
		return typeNameFromNode(node)
	}
	return typeNameFromTarget(ctx.targetIdentity(edge))
}

// typeNameFromTarget uses structured type facts without decoding an opaque identity.
func typeNameFromTarget(target basetypes.ToNode) string {
	if target.TypeName != "" {
		return simpleTypeName(target.TypeName)
	}
	if target.Name == "" && target.PkgName != "" {
		return simpleTypeName(target.PkgName)
	}
	return simpleTypeName(target.Name)
}

// FilterCallCandidatesByArity removes callable candidates incompatible with the call arity.
// It is shared with resolver paths that do not build a full ResolverContext.
func FilterCallCandidatesByArity(e *basetypes.Edge, candidates []*basetypes.Node) []*basetypes.Node {
	return filterCallCandidates(nil, e, candidates, "")
}
