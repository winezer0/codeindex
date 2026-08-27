package resolver

import (
	"context"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/resolver/passes"
	"github.com/winezer0/codeindex/resolver/resolution"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/langmeta/stdlib"
)

type ResolverContext struct {
	context              context.Context
	edges                []*basetypes.Edge
	nodeByID             map[string]*basetypes.Node
	nodesByName          map[string][]*basetypes.Node
	fileByPath           map[string]*basetypes.Node
	dirIndex             map[string][]*basetypes.Node
	depModuleIndex       map[string][]depModuleEntry
	reachableDirsByFile  map[string]map[string]struct{}
	importAliasesByFile  map[importBindingFileKey]map[string]importedSymbol
	reexportsByFile      map[string][]*basetypes.Edge
	persistedImportFiles map[importBindingFileKey]struct{}
	workspaceRepos       map[string]map[string]struct{}
	repoWorkspaces       map[string]string
	typeParents          map[string]map[string]struct{}
	scopedTypeParents    map[string]map[string]struct{}
	methodSetParents     map[string][]methodSetRelation
	callsBySite          map[callsiteKey][]*basetypes.Edge
	outEdgesByNode       map[string][]*basetypes.Edge
	inEdgesByNode        map[string][]*basetypes.Edge
	filteredCalls        []passes.FilteredCall
	filteredKeys         map[basetypes.EdgeKey]struct{}
	pendingReindexes     []graph_store.EdgeReindex
	retargetedEdges      map[*basetypes.Edge]struct{}
}

type importBindingFileKey struct {
	scopeID  string
	filePath string
}

type depModuleEntry struct {
	modulePath string
	node       *basetypes.Node
}

func buildResolverContext(runCtx context.Context, g graph_store.ContextReader) (*ResolverContext, error) {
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
		reexportsByFile:      make(map[string][]*basetypes.Edge),
		persistedImportFiles: make(map[importBindingFileKey]struct{}),
		workspaceRepos:       make(map[string]map[string]struct{}),
		repoWorkspaces:       make(map[string]string),
		typeParents:          make(map[string]map[string]struct{}),
		scopedTypeParents:    make(map[string]map[string]struct{}),
		methodSetParents:     make(map[string][]methodSetRelation),
		outEdgesByNode:       make(map[string][]*basetypes.Edge),
		inEdgesByNode:        make(map[string][]*basetypes.Edge),
		filteredKeys:         make(map[basetypes.EdgeKey]struct{}),
		retargetedEdges:      make(map[*basetypes.Edge]struct{}),
	}
	edges, err := resolverEdges(runCtx, g)
	if err != nil {
		return nil, err
	}
	ctx.callsBySite = buildCallsiteIndex(edges)
	ctx.edges = edges
	for _, edge := range edges {
		if edge == nil {
			continue
		}
		ctx.outEdgesByNode[edge.From] = append(ctx.outEdgesByNode[edge.From], edge)
		ctx.inEdgesByNode[edge.To] = append(ctx.inEdgesByNode[edge.To], edge)
		if edge.Kind == basetypes.EdgeReExports {
			ctx.reexportsByFile[edge.From] = append(ctx.reexportsByFile[edge.From], edge)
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
		if n.Name != "" {
			ctx.nodesByName[n.Name] = append(ctx.nodesByName[n.Name], n)
		}
	}
	for _, edge := range edges {
		if edge != nil && edge.Kind == basetypes.EdgeImports {
			ctx.addImportAlias(edge)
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
	sortResolverContext(ctx)

	if err := ctx.buildReachabilityIndex(g); err != nil {
		return nil, err
	}
	if err := ctx.buildTypeRelationIndex(g); err != nil {
		return nil, err
	}
	if err := ctx.buildMethodSetIndex(g); err != nil {
		return nil, err
	}
	return ctx, nil
}

func (r *Resolver) buildResolverContextInSession(ctx context.Context) (*ResolverContext, error) {
	provider, ok := r.graph.(graph_store.ContextReadSessionProvider)
	if !ok {
		return buildResolverContext(ctx, r.graph)
	}
	var result *ResolverContext
	err := provider.WithContextReadSession(ctx, func(reader graph_store.ContextReader) error {
		var err error
		result, err = buildResolverContext(ctx, reader)
		return err
	})
	return result, err
}

// sortResolverContext makes candidate selection independent of graph storage iteration order.
func sortResolverContext(ctx *ResolverContext) {
	if ctx == nil {
		return
	}
	for name := range ctx.nodesByName {
		sort.SliceStable(ctx.nodesByName[name], func(i, j int) bool {
			return resolverNodeKey(ctx.nodesByName[name][i]) < resolverNodeKey(ctx.nodesByName[name][j])
		})
	}
	for dir := range ctx.dirIndex {
		sort.SliceStable(ctx.dirIndex[dir], func(i, j int) bool {
			return resolverNodeKey(ctx.dirIndex[dir][i]) < resolverNodeKey(ctx.dirIndex[dir][j])
		})
	}
	for repo := range ctx.depModuleIndex {
		sort.SliceStable(ctx.depModuleIndex[repo], func(i, j int) bool {
			left, right := ctx.depModuleIndex[repo][i], ctx.depModuleIndex[repo][j]
			if left.modulePath != right.modulePath {
				return left.modulePath < right.modulePath
			}
			return resolverNodeKey(left.node) < resolverNodeKey(right.node)
		})
	}
	for site := range ctx.callsBySite {
		sort.SliceStable(ctx.callsBySite[site], func(i, j int) bool {
			return resolverEdgeKey(ctx.callsBySite[site][i]) < resolverEdgeKey(ctx.callsBySite[site][j])
		})
	}
}

// resolverNodeKey returns a stable ordering key for resolver candidates.
func resolverNodeKey(node *basetypes.Node) string {
	if node == nil {
		return ""
	}
	return node.ID + "\x00" + string(node.Kind) + "\x00" + canonicalGraphPath(node.FilePath)
}

// resolverEdgeKey returns a stable ordering key for same-callsite dataflow edges.
func resolverEdgeKey(edge *basetypes.Edge) string {
	if edge == nil {
		return ""
	}
	return edge.From + "\x00" + edge.To + "\x00" + string(edge.Kind) + "\x00" + edge.SourceFile + "\x00" + strconv.Itoa(edge.Line) + "\x00" +
		strconv.Itoa(int(edge.TargetModuleClass)) + "\x00" + strconv.Itoa(int(edge.ResolutionState)) + "\x00" + strconv.Itoa(int(edge.TargetRelation)) + "\x00" +
		strconv.Itoa(int(edge.ResolutionEvidence)) + "\x00" + strconv.Itoa(int(edge.BoundaryKind)) + "\x00" + edge.Origin
}

// resolverEdges returns a stable graph-wide edge snapshot for resolver passes.
func resolverEdges(runCtx context.Context, g graph_store.ContextReader) ([]*basetypes.Edge, error) {
	if g == nil {
		return nil, nil
	}
	edges, err := graph_store.ReadAllEdgesStrict(runCtx, g)
	if err != nil {
		return nil, err
	}
	sort.SliceStable(edges, func(i, j int) bool {
		return resolverEdgeKey(edges[i]) < resolverEdgeKey(edges[j])
	})
	return edges, nil
}

func (r *Resolver) resolveEdge(ctx *ResolverContext, e *basetypes.Edge) (bool, error) {
	if basetypes.IsDynamicCallEdge(e) {
		return false, nil
	}
	request := newResolutionRequest(ctx, e)
	tn := request.Target
	if e.Kind == basetypes.EdgeCalls && e.TargetModuleClass == basetypes.ModuleStandardLibrary && !tn.IsResolved &&
		stdlib.IsStdLib(tn.Language, tn.PkgName) {
		// Keep structured standard-library calls unresolved until the external
		// synthesis pass can materialize the canonical external node. Import/name
		// Fallback must preserve standard-library module and external-boundary provenance.
		return false, nil
	}
	targetName := toNodeSymbolName(tn)
	if e.Kind == basetypes.EdgeComposes && !tn.IsResolved {
		if target := resolveCompositionTargetNode(ctx, e); target != nil {
			setResolvedTypeRelation(ctx, e, target)
			return true, nil
		}
		annotateCompositionTargetFailure(e, compositionTargetFailureReason(ctx, e), compositionTargetCandidates(ctx, e))
		return false, nil
	}
	if targetName != "" && !tn.IsResolved {
		// Receiver resolution must see the import-qualified type before the
		// unmatched-receiver fallback can materialize a synthetic target. This
		// also preserves the stronger receiver evidence for unqualified Go calls.
		if e.Kind == basetypes.EdgeCalls && hasReceiverHint(e) {
			receiverMethod := tn.Method
			if receiverMethod == "" {
				receiverMethod = targetName
			}
			if err := r.applyImportBinding(ctx, e, &tn); err != nil {
				return false, err
			}
			applyReceiverImportPath(e, tn.PkgName)
			request.Target = tn
			resolved, err := r.resolveReceiverCall(ctx, request, receiverMethod)
			if err != nil {
				return false, err
			}
			if resolved {
				return true, nil
			}
			if receiverConstraintModeFor(ctx, e) != receiverConstraintInactive {
				return r.resolveUnmatchedReceiverCall(ctx, e, tn, receiverMethod)
			}
		}
		if e.Kind == basetypes.EdgeCalls && r.resolveImportedFileCall(ctx, e, targetName) {
			return true, nil
		}
		if isTypeRelationEdge(e.Kind) {
			if r.resolveTypeRelation(ctx, e, targetName) {
				return true, nil
			}
			return r.resolveSyntheticTypeRelation(ctx, e, tn, targetName), nil
		}
		if imported, ok := importedSymbolFromRequest(request); ok {
			if r.resolveImportedSymbol(ctx, e, imported) {
				return true, nil
			}
			return r.resolveUnmatchedImportedSymbol(ctx, e, tn, imported), nil
		}
		if resolved, err := r.resolveBuiltinSymbol(ctx, e, tn, targetName); err != nil {
			return false, err
		} else if resolved {
			return true, nil
		}
		if e.Kind == basetypes.EdgeArgOf {
			if r.resolveArgOfByCallsite(ctx, e, targetName) {
				return true, nil
			}
			return r.resolveSyntheticUnresolved(ctx, e, tn, targetName), nil
		}
		if tn.PkgName != "" {
			if imported, ok := ctx.importedSymbolForEdge(e, tn.PkgName); ok {
				// Resolve package-qualified references through the import binding
				// before applying stdlib classification. The local package alias
				// "unsafe" must not shadow its full project import path.
				imported.name = targetName
				if r.resolveImportedSymbol(ctx, e, imported) {
					return true, nil
				}
				if imported.importPath != "" {
					tn.PkgName = imported.importPath
				}
			}
			request.Target = tn
			resolved, err := r.resolveImportedCall(ctx, request)
			if err != nil {
				return false, err
			}
			if resolved {
				return true, nil
			}
		}
		if e.Kind == basetypes.EdgeCalls && !hasReceiverHint(e) && r.resolveImplicitReceiverCall(ctx, e, targetName) {
			return true, nil
		}
		if r.resolveByName(ctx, request, targetName) {
			return true, nil
		}
		return r.resolveSyntheticUnresolved(ctx, e, tn, targetName), nil
	}

	return false, nil
}

// newResolutionRequest adapts one persisted main edge to the runtime resolver contract.
func newResolutionRequest(ctx *ResolverContext, edge *basetypes.Edge) resolution.Request {
	request := resolution.Request{Edge: edge}
	if edge == nil {
		return request
	}
	request.Target = basetypes.ParseUnifiedNodeID(edge.To)
	request.Call = resolution.CallShape{Kind: request.Target.NodeKind, ArgCount: edge.ArgCount}
	if ctx == nil {
		return request
	}
	request.Caller = ctx.nodeByID[edge.From]
	if request.Caller != nil {
		request.Scope = resolution.Scope{
			WorkspaceID: request.Caller.WorkspaceID, RepoPrefix: request.Caller.RepoPrefix,
			ProjectID: request.Caller.ProjectID, ScopeID: request.Caller.ScopeID,
			PackageName: callerPkgName(request.Caller),
		}
	}
	request.Receiver = resolution.ReceiverConstraint{TypeName: edgeReceiverType(edge), Evidence: receiverEvidenceSource(edge)}
	if imported, ok := ctx.importedSymbolForEdge(edge, toNodeSymbolName(request.Target)); ok {
		request.BindingTargetID = imported.targetFileID
		request.Binding = &graph_store.ImportBinding{
			WorkspaceID: request.Scope.WorkspaceID, RepoPrefix: request.Scope.RepoPrefix,
			ProjectID: request.Scope.ProjectID, ScopeID: request.Scope.ScopeID,
			FilePath: edge.SourceFile, ImportPath: imported.importPath,
			LocalName: toNodeSymbolName(request.Target), ImportedName: imported.name,
			ModuleClass: imported.moduleClass, ResolutionState: edge.ResolutionState,
		}
	}
	return request
}

// importedSymbolFromRequest restores the internal import candidate from the runtime request.
func importedSymbolFromRequest(request resolution.Request) (importedSymbol, bool) {
	if request.Binding == nil || request.Binding.ImportedName == "" {
		return importedSymbol{}, false
	}
	return importedSymbol{
		name: request.Binding.ImportedName, importPath: request.Binding.ImportPath,
		moduleClass: request.Binding.ModuleClass, targetFileID: request.BindingTargetID,
	}, true
}

func (r *Resolver) callerNode(ctx *ResolverContext, e *basetypes.Edge) *basetypes.Node {
	if n := ctx.nodeByID[e.From]; n != nil {
		return n
	}
	return nil
}

func pkgName(n *basetypes.Node) string {
	if n == nil {
		return ""
	}
	if n.PkgName != "" {
		return n.PkgName
	}
	return n.RepoPrefix
}

func callerFilePath(n *basetypes.Node, e *basetypes.Edge) string {
	if n != nil && n.FilePath != "" {
		return n.FilePath
	}
	return e.SourceFile
}

func callerPkgName(n *basetypes.Node) string {
	if n == nil {
		return ""
	}
	return pkgName(n)
}

func dirMatchesImport(dir, importPath string) bool {
	dir = canonicalGraphPath(dir)
	importPath = canonicalGraphPath(importPath)
	return dir == importPath || strings.HasSuffix(dir, "/"+importPath)
}

func (r *Resolver) resolveAll(runCtx context.Context) (int, error) {
	started := time.Now()
	if runCtx == nil {
		return 0, graph_store.ErrNilContext
	}
	ctx, err := r.buildResolverContextInSession(runCtx)
	if err != nil {
		return 0, err
	}
	defer func() {
		r.resolutionMetrics = summarizeResolutionMetrics(ctx.edges, time.Since(started))
	}()
	edges := ctx.edges
	activeEdges, duplicateInputKeys := deduplicateUnresolvedCallsites(edges)
	if len(duplicateInputKeys) > 0 {
		if _, err := r.graph.RemoveEdgesByKeyContext(runCtx, duplicateInputKeys); err != nil {
			return 0, err
		}
		edges = activeEdges
		ctx.edges = edges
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
		if ctx.isFilteredCall(e) {
			continue
		}
		if e.Kind == basetypes.EdgeImports {
			continue
		}
		if !isCanonicalUnresolvedTarget(e.To) {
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
		resolved, err := r.resolveEdge(ctx, e)
		if err != nil {
			return count, err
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
		if e.Kind != basetypes.EdgeCalls {
			continue
		}
		if edgeReceiverType(e) != "" {
			// Explicit receiver evidence is a hard boundary. Import/name
			// fallback must not rewrite this edge after receiver resolution.
			continue
		}
		tn := basetypes.ParseUnifiedNodeID(e.To)
		if shouldPreserveResolvedExternalCall(e, tn) {
			continue
		}
		request := newResolutionRequest(ctx, e)
		request.Target = tn
		if imported, ok := importedSymbolFromRequest(request); ok {
			oldKey := basetypes.EdgeKeyOf(e)
			if r.resolveImportedSymbol(ctx, e, imported) || r.resolveUnmatchedImportedSymbol(ctx, e, tn, imported) {
				recordMutation(e, oldKey)
				count++
				continue
			}
		}
		if !basetypes.IsExternalEdge(e) && e.BoundaryKind == basetypes.BoundaryCode && e.ResolutionEvidence&basetypes.EvidenceExplicitImport == 0 {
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
		if e.Kind != basetypes.EdgeCalls || !shouldResolveReceiverCall(ctx, e) {
			continue
		}
		targetName := resolvedEdgeTargetName(ctx, e)
		target := basetypes.ParseUnifiedNodeID(e.To)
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
		if e.Kind != basetypes.EdgeArgOf {
			continue
		}
		tn := basetypes.ParseUnifiedNodeID(e.To)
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
	if _, err := r.cleanupOrphanSyntheticNodes(runCtx); err != nil {
		return count, err
	}
	return count, nil
}

var _ = sync.WaitGroup{}
