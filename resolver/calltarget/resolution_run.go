// Resolution run orchestration.
package calltarget

import (
	"context"
	"reflect"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/resolver/callresolution"
	"github.com/winezer0/codeindex/resolver/passes"
	"github.com/winezer0/parser/basetypes"
)

// resolveTypeRelation applies scoped candidate selection to a type edge.
func (r *Resolver) resolveTypeRelation(ctx *ResolverContext, e *basetypes.Edge, targetName string) bool {
	candidates := ctx.nodesByName[targetName]
	if e.Kind == basetypes.EdgeExtends && edgeLanguage(e) == basetypes.LanguageJava {
		child := ctx.nodeByID[e.From]
		parentName := ""
		if child != nil {
			parentName, _ = child.Meta[basetypes.MetaScopeParent].(string)
		}
		if parentName != "" {
			filtered := make([]*basetypes.Node, 0, len(candidates))
			for _, candidate := range candidates {
				if javaSameGraphScope(child, candidate) && javaParentNameMatches(ctx, child, parentName, candidate) {
					filtered = append(filtered, candidate)
				}
			}
			candidates = filtered
		}
	}
	candidate := callresolution.ResolveTypeRelation(typeRelationRequest(ctx, e, candidates))
	if candidate == nil {
		return false
	}
	setResolvedTypeRelation(ctx, e, candidate)
	ctx.addTypeParent(typeNameFromNode(ctx.nodeByID[e.From]), typeNameFromNode(candidate))
	ctx.addScopedTypeParent(ctx.nodeByID[e.From], candidate)
	return true
}

func (r *Resolver) resolveAll(runCtx context.Context) (int, error) {
	if runCtx == nil {
		return 0, graph_store.ErrNilContext
	}
	ctx, err := r.buildResolverContextInSession(runCtx)
	if err != nil {
		return 0, err
	}
	edges := ctx.edges
	activeEdges, duplicateInputKeys := deduplicateUnresolvedCallsites(edges)
	if len(duplicateInputKeys) > 0 {
		if _, err := r.graph.RemoveEdgesByKeyContext(runCtx, duplicateInputKeys); err != nil {
			return 0, err
		}
		edges = activeEdges
		ctx.edges = edges
		// Dedup removes only Calls, so the return-binding buckets retain every original entry.
		ctx.callsBySite = buildCallsiteIndex(edges)
	}
	count := 0
	var batch []graph_store.EdgeReindex
	var duplicateKeys []basetypes.EdgeKey
	resolvedCallsites := make(map[resolvedCallsiteKey]*basetypes.Edge)
	for _, edge := range edges {
		if isResolvedCallEdge(ctx, edge) {
			resolvedCallsites[resolvedCallsiteOf(edge)] = edge
		}
	}
	attributeChanges := make(map[*basetypes.Edge]struct{})
	recordMutation := func(edge *basetypes.Edge, oldKey basetypes.EdgeKey) {
		if isResolvedCallEdge(ctx, edge) {
			callsite := resolvedCallsiteOf(edge)
			if existing, exists := resolvedCallsites[callsite]; exists && existing != edge {
				mergeResolverEdgeEvidence(existing, edge)
				attributeChanges[existing] = struct{}{}
				duplicateKeys = append(duplicateKeys, oldKey)
				return
			}
			resolvedCallsites[callsite] = edge
		}
		if oldKey == basetypes.EdgeKeyOf(edge) {
			attributeChanges[edge] = struct{}{}
			return
		}
		if _, queued := ctx.retargetedEdges[edge]; queued {
			return
		}
		batch = append(batch, graph_store.NewEdgeReindex(edge, oldKey))
	}
	for _, e := range edges {
		if err := runCtx.Err(); err != nil {
			return count, err
		}
		if ctx.isFilteredCall(e) || e.Meta[basetypes.MetaAsyncCallbackInvocation] == true {
			continue
		}
		if lexicalProjectionCall(ctx, e) != nil {
			continue
		}
		if refreshLexicalDecision(ctx, e) {
			recordMutation(e, basetypes.EdgeKeyOf(e))
		}
		if refreshLiteralArguments(ctx, e) {
			recordMutation(e, basetypes.EdgeKeyOf(e))
		}
		previousKey := basetypes.EdgeKeyOf(e)
		if invalidateLexicalSourceTarget(ctx, e) {
			recordMutation(e, previousKey)
		}
		if canonical := canonicalCallableTarget(ctx, e); canonical != nil {
			oldKey := basetypes.EdgeKeyOf(e)
			if e.Meta == nil {
				e.Meta = make(map[string]any)
			}
			e.Meta[basetypes.MetaLexicalName] = ctx.nodeByID[e.To].Name
			if applyResolvedDecision(ctx, e, canonical, basetypes.EvidenceLexicalScope, basetypes.OriginASTResolved, basetypes.ResolverReasonResolvedTarget) {
				recordMutation(e, oldKey)
				count++
				continue
			}
		}
		target := basetypes.ToNodeFromID(e.To)
		if e.Kind == basetypes.EdgeCalls && !target.IsResolved && edgeLanguage(e) == basetypes.LanguageCpp && hasReceiverHint(e) {
			oldKey := basetypes.EdgeKeyOf(e)
			resolved, err := r.resolveIncludedCatalogMethod(ctx, e, target, target.Name)
			if err != nil {
				return count, err
			}
			if resolved {
				recordMutation(e, oldKey)
				count++
				continue
			}
		}
		if (!target.IsResolved || target.SystemLayer == basetypes.SystemLayerBuiltin || supportsLexicalLanguage(edgeLanguage(e))) && basetypes.OriginScore(e.Origin) <= basetypes.OriginScore(basetypes.OriginASTResolved) && lexicalBuiltinShadow(ctx, e, target.Name) {
			if _, builtin := lookupBuiltinKind(edgeLanguage(e), target.Name, basetypes.KindFunction); builtin || supportsLexicalLanguage(edgeLanguage(e)) {
				oldKey := basetypes.EdgeKeyOf(e)
				r.resolveVisibleSourceCallable(ctx, e, target.Name)
				recordMutation(e, oldKey)
				count++
				continue
			}
		}
		if !isCanonicalUnresolvedTarget(e.To) {
			if target := basetypes.ToNodeFromID(e.To); e.Kind == basetypes.EdgeCalls && target.SystemLayer == basetypes.SystemLayerBuiltin && basetypes.OriginScore(e.Origin) <= basetypes.OriginScore(basetypes.OriginASTResolved) {
				oldKey := basetypes.EdgeKeyOf(e)
				if r.resolveVisibleSourceCallable(ctx, e, target.Name) {
					recordMutation(e, oldKey)
					count++
				}
			}
			continue
		}
		if r.removeDuplicateResolvedTypeEdge(ctx, e) {
			count++
			continue
		}
		if r.removeDuplicateConstructorCall(ctx, e) {
			count++
			continue
		}
		oldKey := basetypes.EdgeKeyOf(e)
		before := graph_store.CloneEdge(e)
		resolved, err := r.resolveEdge(ctx, e)
		if err != nil {
			return count, err
		}
		// Unsuccessful target selection can still produce persistent diagnostics or candidates.
		if !resolved && !reflect.DeepEqual(before, e) {
			recordMutation(e, oldKey)
		}
		if resolved {
			if ctx.isFilteredCall(e) {
				continue
			}
			recordMutation(e, oldKey)
			count++
		}
	}
	for _, e := range edges {
		if err := runCtx.Err(); err != nil {
			return count, err
		}
		if ctx.isFilteredCall(e) {
			continue
		}
		if e.Kind != basetypes.EdgeCalls || javaReturnChainMarked(e) {
			continue
		}
		if edgeReceiverType(e) != "" {
			// Explicit receiver evidence is a hard boundary. Import/name
			// fallback must not rewrite this edge after receiver resolution.
			continue
		}
		tn := basetypes.ToNodeFromID(e.To)
		if lexicalBuiltinShadow(ctx, e, tn.Name) {
			continue
		}
		if tn.IsResolved && tn.NodeKind == basetypes.KindMethod && tn.TypeName == basetypes.ReceiverTypeWildcard && basetypes.IsExternalEdge(e) {
			oldKey := basetypes.EdgeKeyOf(e)
			resolved, err := r.resolveImportedExtension(ctx, e, resolvedEdgeTargetName(ctx, e))
			if err != nil {
				return count, err
			}
			if resolved {
				recordMutation(e, oldKey)
				count++
				continue
			}
		}
		if shouldPreserveResolvedExternalCall(e, tn) {
			continue
		}
		request := newResolutionRequest(ctx, e)
		request.Target = tn
		if imported, ok := importedSymbolFromRequest(request); ok {
			oldKey := basetypes.EdgeKeyOf(e)
			resolved := r.resolveImportedSymbol(ctx, e, imported)
			if !resolved {
				var err error
				resolved, err = r.resolveCatalogImportedCallable(ctx, e, tn, imported)
				if err != nil {
					return count, err
				}
			}
			if resolved || r.resolveUnmatchedImportedSymbol(ctx, e, tn, imported) {
				recordMutation(e, oldKey)
				count++
				continue
			}
		}
		if !basetypes.IsExternalEdge(e) && e.CallBoundaryKind == basetypes.CallBoundaryCode && e.ResolutionEvidence&basetypes.EvidenceExplicitImport == 0 {
			continue
		}
		if !tn.IsResolved {
			continue
		}
		oldKey := basetypes.EdgeKeyOf(e)
		resolved, err := r.resolveImportedCall(ctx, request)
		if err != nil {
			return count, err
		}
		if resolved {
			recordMutation(e, oldKey)
			count++
		}
	}
	for _, e := range edges {
		if ctx.isFilteredCall(e) {
			continue
		}
		if e.Kind != basetypes.EdgeCalls || javaReturnChainMarked(e) || !shouldResolveReceiverCall(ctx, e) {
			continue
		}
		targetName := resolvedEdgeTargetName(ctx, e)
		target := basetypes.ToNodeFromID(e.To)
		if lexicalBuiltinShadow(ctx, e, target.Name) {
			continue
		}
		if target.Method != "" {
			targetName = target.Method
		}
		oldKey := basetypes.EdgeKeyOf(e)
		resolved, err := r.resolveReceiverCall(ctx, newResolutionRequest(ctx, e), targetName)
		if err != nil {
			return count, err
		}
		if resolved || (edgeReceiverType(e) == "" && r.resolveImplicitReceiverCall(ctx, e, targetName)) {
			recordMutation(e, oldKey)
			count++
		}
	}
	for _, e := range edges {
		if ctx.isFilteredCall(e) {
			continue
		}
		if !javaReturnChainMarked(e) || (e.Kind != basetypes.EdgeReads && e.Kind != basetypes.EdgeWrites && e.Kind != basetypes.EdgeCalls) {
			continue
		}
		oldKey := basetypes.EdgeKeyOf(e)
		resolved, err := r.resolveJavaReturnChainEdge(ctx, e)
		if err != nil {
			return count, err
		}
		if resolved {
			recordMutation(e, oldKey)
			count++
		}
	}
	for _, e := range edges {
		if ctx.isFilteredCall(e) {
			continue
		}
		if e.Kind != basetypes.EdgeArgOf {
			continue
		}
		if call := lexicalProjectionCall(ctx, e); call != nil && basetypes.IsUnresolvedTarget(call.To) {
			oldKey := basetypes.EdgeKeyOf(e)
			if alignLexicalUnknownArgument(ctx, e) {
				recordMutation(e, oldKey)
				count++
			}
			continue
		}
		tn := basetypes.ToNodeFromID(e.To)
		targetName := resolvedEdgeTargetName(ctx, e)
		if targetName == "" {
			targetName = toNodeSymbolName(tn)
		}
		oldKey := basetypes.EdgeKeyOf(e)
		if r.resolveArgOfByCallsite(ctx, e, targetName) {
			recordMutation(e, oldKey)
			count++
		}
	}
	for _, e := range edges {
		if ctx.isFilteredCall(e) {
			continue
		}
		if e.Kind != basetypes.EdgeReturnsTo || e.Origin != basetypes.OriginTextMatched {
			continue
		}
		if r.promoteReturnsToByCallsite(ctx, e) {
			attributeChanges[e] = struct{}{}
			count++
		}
	}
	for _, e := range edges {
		if ctx.isFilteredCall(e) {
			continue
		}
		if upgradeWeakOrigin(ctx, e) {
			attributeChanges[e] = struct{}{}
			count++
		}
	}
	fromCount, err := r.resolveUnresolvedFromEdges(ctx)
	if err != nil {
		return count, err
	}
	count += fromCount
	for _, edge := range edges {
		oldKey := basetypes.EdgeKeyOf(edge)
		if alignLexicalCallResult(ctx, edge) {
			recordMutation(edge, oldKey)
			count++
		}
	}
	if len(duplicateKeys) > 0 {
		if _, err := r.graph.RemoveEdgesByKeyContext(runCtx, duplicateKeys); err != nil {
			return count, err
		}
	}
	batch = append(batch, ctx.pendingReindexes...)
	if len(batch) > 0 {
		if err := r.graph.ReindexEdgesContext(runCtx, batch); err != nil {
			return count, err
		}
	}
	for edge := range attributeChanges {
		if err := r.graph.PersistEdgeAttributesContext(runCtx, edge); err != nil {
			return count, err
		}
	}
	for _, edge := range clearResolvedParserMetaAll(edges) {
		if err := r.graph.PersistEdgeAttributesContext(runCtx, edge); err != nil {
			return count, err
		}
	}
	if cleanupStats, err := passes.RemoveFilteredCalls(runCtx, r.graph, ctx.filteredCalls); err != nil {
		return count, err
	} else {
		r.filterStats.Merge(cleanupStats)
	}
	if _, err := passes.NormalizeExternalCallProvenance(runCtx, r.graph); err != nil {
		return count, err
	}
	finalEdges, err := graph_store.ReadAllEdgesStrict(runCtx, r.graph)
	if err != nil {
		return count, err
	}
	for _, edge := range clearResolvedParserMetaAll(finalEdges) {
		if err := r.graph.PersistEdgeAttributesContext(runCtx, edge); err != nil {
			return count, err
		}
	}
	batch, err = r.stabilizeCandidateCallTargets(runCtx, finalEdges, ctx.nodeByID)
	if err != nil {
		return count, err
	}
	if len(batch) > 0 {
		if err := r.graph.ReindexEdgesContext(runCtx, batch); err != nil {
			return count, err
		}
	}
	if _, err := r.cleanupOrphanSyntheticNodes(runCtx); err != nil {
		return count, err
	}
	return count, nil
}
