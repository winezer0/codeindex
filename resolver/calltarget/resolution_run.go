// Resolution run orchestration and context construction.
package calltarget

import (
	"context"
	"reflect"
	"slices"
	"strings"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/graph/repoutils"
	"github.com/winezer0/codeindex/resolver/callresolution"
	"github.com/winezer0/codeindex/resolver/candidatepipeline"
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
	ctx.supersedeResolvedInterfaceCalls()
	count := 0
	var duplicateKeys []basetypes.EdgeKey
	resolvedCallsites := make(map[resolvedCallsiteKey]*basetypes.Edge)
	for _, edge := range edges {
		if isResolvedCallEdge(ctx, edge) {
			resolvedCallsites[resolvedCallsiteOf(edge)] = edge
		}
	}
	attributeChanges := make(map[*basetypes.Edge]struct{})
	recordMutation := func(edge *basetypes.Edge, oldKey basetypes.EdgeKey) {
		if _, discarded := ctx.discardedEdges[edge]; discarded {
			return
		}
		if isResolvedCallEdge(ctx, edge) {
			callsite := resolvedCallsiteOf(edge)
			if existing, exists := resolvedCallsites[callsite]; exists && existing != edge {
				mergeResolverEdgeEvidence(existing, edge)
				attributeChanges[existing] = struct{}{}
				if ctx.discardedEdges == nil {
					ctx.discardedEdges = make(map[*basetypes.Edge]basetypes.EdgeKey)
				}
				// Resolve persisted keys once from the chronological queue at publication.
				ctx.discardedEdges[edge] = oldKey
				delete(attributeChanges, edge)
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
		ctx.pendingReindexes = append(ctx.pendingReindexes, graph_store.NewEdgeReindex(edge, oldKey))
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
		if _, discarded := ctx.discardedEdges[e]; discarded {
			continue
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
		target := ctx.targetIdentity(e)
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
		if !repoutils.IsUnresolvedEdgeTarget(e) {
			if e.Kind == basetypes.EdgeCalls && target.SystemLayer == basetypes.SystemLayerBuiltin && basetypes.OriginScore(e.Origin) <= basetypes.OriginScore(basetypes.OriginASTResolved) {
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
		if e.Kind != basetypes.EdgeCalls || javaReturnChainMarked(e) || e.Meta[basetypes.MetaCallableParameterCandidate] == true {
			continue
		}
		if edgeReceiverType(e) != "" {
			// Explicit receiver evidence is a hard boundary. Import/name
			// fallback must not rewrite this edge after receiver resolution.
			continue
		}
		tn := ctx.targetIdentity(e)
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
		if shouldPreserveResolvedExternalCall(e, tn) || confirmedSourceCall(ctx, e) {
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
		if e.Kind != basetypes.EdgeCalls || javaReturnChainMarked(e) || e.Meta[basetypes.MetaCallableParameterCandidate] == true || !shouldResolveReceiverCall(ctx, e) {
			continue
		}
		targetName := resolvedEdgeTargetName(ctx, e)
		target := ctx.targetIdentity(e)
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
	javaSources := make(javaContextSources)
	for _, e := range edges {
		if ctx.isFilteredCall(e) {
			continue
		}
		if err := runCtx.Err(); err != nil {
			return count, err
		}
		oldKey := basetypes.EdgeKeyOf(e)
		resolved, err := r.resolveJavaContextEdge(ctx, e, javaSources)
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
		if call := lexicalProjectionCall(ctx, e); call != nil && call.HasUnresolvedTarget() {
			oldKey := basetypes.EdgeKeyOf(e)
			if alignLexicalUnknownArgument(ctx, e) {
				recordMutation(e, oldKey)
				count++
			}
			continue
		}
		tn := ctx.targetIdentity(e)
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
		if _, discarded := ctx.discardedEdges[edge]; discarded {
			continue
		}
		oldKey := basetypes.EdgeKeyOf(edge)
		if alignLexicalCallResult(ctx, edge) {
			recordMutation(edge, oldKey)
			count++
		}
	}
	if len(ctx.supersededInterfaceCallKeys) > 0 {
		removedKeys := make(map[basetypes.EdgeKey]struct{}, len(duplicateKeys)+len(ctx.supersededInterfaceCallKeys))
		for _, key := range duplicateKeys {
			removedKeys[key] = struct{}{}
		}
		for _, edge := range edges {
			if edge == nil {
				continue
			}
			key := basetypes.EdgeKeyOf(edge)
			if _, pending := ctx.supersededInterfaceCallKeys[key]; !pending {
				continue
			}
			if _, alreadyQueued := removedKeys[key]; alreadyQueued {
				continue
			}
			duplicateKeys = append(duplicateKeys, key)
			removedKeys[key] = struct{}{}
		}
	}
	if err := r.publishResolverMutations(ctx, duplicateKeys, attributeChanges); err != nil {
		return count, err
	}
	for _, edge := range edges {
		if _, discarded := ctx.discardedEdges[edge]; discarded {
			continue
		}
		if !clearResolvedParserMeta(edge) {
			continue
		}
		if err := r.graph.PersistEdgeAttributesContext(runCtx, edge); err != nil {
			return count, err
		}
	}
	if cleanupStats, err := passes.RemoveFilteredCalls(runCtx, r.graph, ctx.filteredCalls); err != nil {
		return count, err
	} else {
		r.filterStats.Merge(cleanupStats)
	}
	// The late passes only need the node lookup, not the detached resolver snapshot.
	finalNodeByID := ctx.nodeByID
	if _, err := passes.NormalizeExternalCallProvenance(runCtx, r.graph); err != nil {
		return count, err
	}
	finalEdges, err := graph_store.ReadAllEdgesStrict(runCtx, r.graph)
	if err != nil {
		return count, err
	}
	// Memory may return live edge pointers here. Publish only detached changes,
	// then hand those replacements to the remaining stabilization pass.
	privateFinalEdges := false
	for i, edge := range finalEdges {
		replacement, changed := cleanParserMarkers(edge, true)
		if !changed {
			continue
		}
		if err := r.graph.PersistEdgeAttributesContext(runCtx, replacement); err != nil {
			return count, err
		}
		// The Memory backend can also share the slice backing array.
		if !privateFinalEdges {
			finalEdges = slices.Clone(finalEdges)
			privateFinalEdges = true
		}
		finalEdges[i] = replacement
	}
	batch, err := r.stabilizeCandidateCallTargets(runCtx, finalEdges, finalNodeByID)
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

func buildResolverContext(runCtx context.Context, g graph_store.ContextReader) (*ResolverContext, error) {
	return buildResolverContextWithReuse(runCtx, g, nil)
}

// buildResolverContextWithReuse rebuilds mutable indexes while reusing detached lexical facts.
func buildResolverContextWithReuse(runCtx context.Context, g graph_store.ContextFactReader, previous map[string]resolverLexicalSnapshot) (*ResolverContext, error) {
	return buildResolverContextForPurpose(runCtx, g, previous, resolverContextFull)
}

type resolverContextPurpose uint8

const (
	resolverContextFull resolverContextPurpose = iota
	resolverContextPending
)

// buildResolverContextForPurpose preserves complete validation while ordering only consumed candidate sequences.
func buildResolverContextForPurpose(runCtx context.Context, g graph_store.ContextFactReader, previous map[string]resolverLexicalSnapshot, purpose resolverContextPurpose) (*ResolverContext, error) {
	if runCtx == nil {
		return nil, graph_store.ErrNilContext
	}
	ctx := &ResolverContext{
		context:              runCtx,
		nodeByID:             make(map[string]*basetypes.Node),
		nodesByName:          make(map[string][]*basetypes.Node),
		fileByPath:           make(map[string]*basetypes.Node),
		dirIndex:             make(map[string][]*basetypes.Node),
		depModuleIndex:       make(map[string][]depModuleEntry),
		reachableDirsByFile:  make(map[string]map[string]struct{}),
		importAliasesByFile:  make(map[importBindingFileKey]map[string]importedSymbol),
		bindingsByFile:       make(map[importBindingFileKey][]graph_store.ImportBinding),
		bindingsByLocal:      make(map[importBindingFileKey]map[string][]graph_store.ImportBinding),
		nodesByUnitAndName:   make(map[string][]*basetypes.Node),
		filesByUnit:          make(map[string][]*basetypes.Node),
		persistedImportFiles: make(map[importBindingFileKey]struct{}),
		workspaceRepos:       make(map[string]map[string]struct{}),
		repoWorkspaces:       make(map[string]string),
		typeParents:          make(map[string]map[string]struct{}),
		scopedTypeParents:    make(map[string]map[string]struct{}),
		methodSetParents:     make(map[string][]methodSetRelation),
		returnsToByFile:      make(map[string][]*basetypes.Edge),
		outEdgesByNode:       make(map[string][]*basetypes.Edge),
		inEdgesByNode:        make(map[string][]*basetypes.Edge),
		referencesByObject:   make(map[string][]*basetypes.Node),
		filteredKeys:         make(map[basetypes.EdgeKey]struct{}),
		callCandidateCache:   make(map[string]candidatepipeline.Evaluation),
		retargetedEdges:      make(map[*basetypes.Edge]struct{}),
	}
	edges, err := graph_store.ReadAllEdgesStrict(runCtx, g)
	if err != nil {
		return nil, err
	}
	if purpose == resolverContextFull {
		sortResolverEdges(edges)
	}
	ctx.callsBySite = buildCallsiteIndex(edges)
	if purpose == resolverContextPending {
		for _, calls := range ctx.callsBySite {
			sortResolverEdges(calls)
		}
	}
	ctx.edges = edges
	for _, edge := range edges {
		if edge == nil {
			continue
		}
		ctx.outEdgesByNode[edge.From] = append(ctx.outEdgesByNode[edge.From], edge)
		// Pending reads declaration ownership, but never reverse value-flow or callable bindings.
		if purpose == resolverContextFull || edge.Kind == basetypes.EdgeDefines {
			ctx.inEdgesByNode[edge.To] = append(ctx.inEdgesByNode[edge.To], edge)
		}
		if edge.Kind == basetypes.EdgeReturnsTo {
			// Kind and raw file identity stay stable in this context; endpoints use the current pointers.
			ctx.returnsToByFile[edge.SourceFile] = append(ctx.returnsToByFile[edge.SourceFile], edge)
		}
	}
	nodes, err := graph_store.ReadAllNodesStrict(runCtx, g)
	if err != nil {
		return nil, err
	}
	for _, n := range nodes {
		if n == nil {
			continue
		}
		ctx.nodeByID[n.ID] = n
		if purpose == resolverContextFull {
			if object, ok := n.Meta[basetypes.MetaMemoryLocation].(string); ok && object != "" && n.Meta[basetypes.MetaValueAccess] == basetypes.ValueAccessBind {
				ctx.referencesByObject[object] = append(ctx.referencesByObject[object], n)
			}
		}
		if n.Name != "" {
			ctx.nodesByName[n.Name] = append(ctx.nodesByName[n.Name], n)
			ctx.indexPHPNodeNames(n, purpose)
			if purpose == resolverContextFull && n.UnitID != "" {
				key := n.UnitID + "\x00" + n.Name
				ctx.nodesByUnitAndName[key] = append(ctx.nodesByUnitAndName[key], n)
			}
		}
		if n.Kind == basetypes.KindFile && n.UnitID != "" {
			ctx.filesByUnit[n.UnitID] = append(ctx.filesByUnit[n.UnitID], n)
		}
	}
	fileNodes, err := graph_store.ReadNodesByKindStrict(runCtx, g, basetypes.KindFile)
	if err != nil {
		return nil, err
	}
	for n := range fileNodes {
		if n == nil || n.FilePath == "" {
			continue
		}
		path := canonicalGraphPath(n.FilePath)
		if current := ctx.fileByPath[path]; current == nil || n.ID < current.ID {
			ctx.fileByPath[path] = n
		}
		dir := canonicalGraphDir(n.FilePath)
		ctx.dirIndex[dir] = append(ctx.dirIndex[dir], n)
	}
	contractNodes, err := graph_store.ReadNodesByKindStrict(runCtx, g, basetypes.KindContract)
	if err != nil {
		return nil, err
	}
	for n := range contractNodes {
		if n == nil {
			continue
		}
		mp := extractModulePath(n.ID)
		if mp == "" || strings.Contains(mp, "::") {
			continue
		}
		repo := n.PkgName
		if repo == "" {
			repo = n.RepoPrefix
		}
		ctx.depModuleIndex[repo] = append(ctx.depModuleIndex[repo], depModuleEntry{modulePath: mp, node: n})
	}
	if err := ctx.buildLexicalFacts(previous, purpose); err != nil {
		return nil, err
	}
	sortResolverContext(ctx)
	if purpose == resolverContextPending {
		sortPendingJavaParentEdges(ctx)
	}
	if err := ctx.buildReachabilityIndex(g); err != nil {
		return nil, err
	}
	if err := ctx.buildTypeRelationIndex(g); err != nil {
		return nil, err
	}
	if err := ctx.buildMethodSetIndex(g); err != nil {
		return nil, err
	}
	ctx.reader = resolverContextReader{ctx: ctx}
	return ctx, nil
}
