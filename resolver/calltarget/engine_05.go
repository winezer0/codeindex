// Migrated declarations: builtin_symbols.go, callsite_index.go, lookup_indexes.go, method_set.go, orphan_cleanup.go, receiver_matching.go, resolve.go, resolve_factory_receiver.go, resolve_from.go, resolve_name.go.
package calltarget

import (
	"context"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/resolver/resolution"
	"github.com/winezer0/parser/basetypes"
	"sort"
	"strings"
)

func deduplicateUnresolvedCallsites(edges []*basetypes.Edge) ([]*basetypes.Edge, []basetypes.EdgeKey) {
	seen := make(map[unresolvedCallsiteKey]*basetypes.Edge)
	duplicates := make([]basetypes.EdgeKey, 0)
	active := make([]*basetypes.Edge, 0, len(edges))
	for _, edge := range edges {
		if edge == nil || edge.Kind != basetypes.EdgeCalls || !isCanonicalUnresolvedTarget(edge.To) {
			active = append(active, edge)
			continue
		}
		target := basetypes.ParseUnifiedNodeID(edge.To)
		method := toNodeSymbolName(target)
		if method == "" {
			method = edge.To
		}
		receiver := ""
		if edge.Meta != nil {
			receiver, _ = edge.Meta[basetypes.MetaReceiverType].(string)
		}
		argCount := ""
		if edge.ArgCount != nil {
			argCount = edge.ArgCount.String()
		}
		key := unresolvedCallsiteKey{
			from: edge.From, file: canonicalGraphPath(edge.SourceFile), line: edge.Line,
			method: method, receiver: simpleTypeName(receiver), argCount: argCount,
		}
		if winner, exists := seen[key]; exists {
			mergeResolverEdgeEvidence(winner, edge)
			duplicates = append(duplicates, basetypes.EdgeKeyOf(edge))
			continue
		}
		seen[key] = edge
		active = append(active, edge)
	}
	return active, duplicates
}

// cleanupOrphanSyntheticNodes removes synthetic nodes that no persisted edge targets.
// Retargeting an edge can leave the old synthetic target unreachable; retaining it
// pollutes name indexes and lets later resolver passes treat stale evidence as live.
func (r *Resolver) cleanupOrphanSyntheticNodes(ctx context.Context) (int, error) {
	if r == nil || r.graph == nil {
		return 0, nil
	}
	nodes, err := graph_store.ReadAllNodesStrict(ctx, r.graph)
	if err != nil {
		return 0, err
	}
	edges, err := graph_store.ReadAllEdgesStrict(ctx, r.graph)
	if err != nil {
		return 0, err
	}
	targeted := make(map[string]struct{}, len(edges))
	for _, edge := range edges {
		if edge != nil && edge.To != "" {
			targeted[edge.To] = struct{}{}
		}
	}
	orphans := make([]string, 0)
	for _, node := range nodes {
		if node == nil || node.ID == "" || !orphanSyntheticNode(node) {
			continue
		}
		if _, ok := targeted[node.ID]; !ok {
			orphans = append(orphans, node.ID)
		}
	}
	if len(orphans) == 0 {
		return 0, nil
	}
	nodesRemoved, _, err := r.graph.RemoveNodesByIDContext(ctx, orphans)
	return nodesRemoved, err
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
		if imported.importPath == "" && edge.Meta != nil {
			imported.importPath, _ = edge.Meta[basetypes.MetaImportPath].(string)
		}
		request.Import = &resolution.ImportConstraint{
			LocalName: imported.localName, ImportedName: imported.name, ImportPath: imported.importPath,
			DeclaredPackageName: imported.declaredPackageName, TargetFileID: imported.targetFileID,
			BindingKind: imported.bindingKind, ResolutionSource: imported.resolutionSource,
			Origin: imported.origin, ModuleClass: imported.moduleClass, ResolutionState: imported.resolutionState,
		}
		if request.Import.LocalName == "" {
			request.Import.LocalName = toNodeSymbolName(request.Target)
		}
	}
	return request
}

// uniqueFactoryBindings keeps only the latest unambiguous binding for one receiver.
func uniqueFactoryBindings(ctx *ResolverContext, call *basetypes.Edge, bindings map[*basetypes.Edge]struct{}) map[*basetypes.Edge]struct{} {
	if ctx == nil || call == nil || len(bindings) == 0 {
		return nil
	}
	groups := make(map[string][]*basetypes.Edge)
	for binding := range bindings {
		key := binding.To
		if node := ctx.nodeByID[binding.To]; node != nil && node.ID != "" {
			key = node.ID
		}
		groups[key] = append(groups[key], binding)
	}
	if len(groups) != 1 {
		return nil
	}
	var group []*basetypes.Edge
	for _, entries := range groups {
		group = entries
	}
	latestLine := -1
	var latest []*basetypes.Edge
	for _, binding := range group {
		if binding.Line > latestLine {
			latestLine = binding.Line
			latest = []*basetypes.Edge{binding}
		} else if binding.Line == latestLine {
			latest = append(latest, binding)
		}
	}
	if len(latest) != 1 {
		return nil
	}
	return map[*basetypes.Edge]struct{}{latest[0]: {}}
}

// resolveByName resolves names by repository, reachable directory, and workspace tier.
func (r *Resolver) resolveByName(ctx *ResolverContext, request resolution.Request, target string) bool {
	edge := request.Edge
	if edge != nil && edge.Kind == basetypes.EdgeCalls && hasReceiverHint(edge) && !receiverTypeIsInterface(ctx, edge) {
		return false
	}
	candidates := append([]*basetypes.Node(nil), ctx.nodesByName[target]...)
	caller := request.Caller
	candidates = filterCallCandidates(ctx, edge, candidates, languageHint(edge, caller))
	if len(candidates) == 0 {
		return false
	}
	sort.SliceStable(candidates, func(i, j int) bool { return candidates[i].ID < candidates[j].ID })
	callerRepo := request.Scope.PackageName
	if candidate := firstCallable(candidates, func(node *basetypes.Node) bool {
		return callerRepo != "" && pkgName(node) == callerRepo
	}); candidate != nil {
		return annotateCandidateEvidence(edge, []*basetypes.Node{candidate}, "repository", "resolve_by_name_repository", "", target)
	}
	callerFile := canonicalGraphPath(callerFilePath(caller, edge))
	if candidate := reachableCandidate(candidates, ctx.reachableDirsByFile[callerFile]); candidate != nil {
		return annotateCandidateEvidence(edge, []*basetypes.Node{candidate}, "reachable_path", "resolve_by_name_reachable_path", "", target)
	}
	if candidate, scoped := r.workspaceCandidate(request, candidates, true); scoped {
		if candidate == nil {
			return false
		}
		return annotateCandidateEvidence(edge, []*basetypes.Node{candidate}, "workspace", "resolve_by_name_workspace", "", target)
	}
	candidate := firstCallable(candidates, func(*basetypes.Node) bool { return true })
	if candidate == nil {
		return false
	}
	return annotateCandidateEvidence(edge, candidates, "name", "resolve_by_name_fallback", "", target)
}

// receiverCandidateScopeMatches checks exact package or scope evidence.
func receiverCandidateScopeMatches(ctx *ResolverContext, edge *basetypes.Edge, candidate *basetypes.Node, receiverType string) bool {
	if ctx == nil || edge == nil || candidate == nil {
		return false
	}
	rawReceiverType := receiverType
	if edge.Meta != nil {
		if raw, ok := edge.Meta[basetypes.MetaReceiverType].(string); ok && raw != "" {
			rawReceiverType = raw
		}
	}
	caller := ctx.nodeByID[edge.From]
	if caller == nil {
		qualifier := qualifiedReceiverPackage(rawReceiverType)
		candidatePkg := pkgName(candidate)
		return qualifier != "" && candidatePkg != "" &&
			(candidatePkg == qualifier || strings.HasSuffix(candidatePkg, "."+qualifier))
	}
	if qualifier := qualifiedReceiverPackage(rawReceiverType); qualifier != "" {
		candidatePkg := pkgName(candidate)
		if candidatePkg != "" {
			return candidatePkg == qualifier || strings.HasSuffix(candidatePkg, "."+qualifier)
		}
	}
	if caller.ScopeID != "" {
		return candidate.ScopeID != "" && caller.ScopeID == candidate.ScopeID
	}
	callerPkg := pkgName(caller)
	if callerPkg != "" {
		candidatePkg := pkgName(candidate)
		return candidatePkg != "" && callerPkg == candidatePkg
	}
	return false
}

func (r *Resolver) resolveUnresolvedFromCandidate(ctx *ResolverContext, e *basetypes.Edge, name string) (string, error) {
	switch e.Kind {
	case basetypes.EdgeArgOf:
		baseName := memberExpressionBase(name)
		if baseName != "" {
			if candidate := sameFileValueCandidate(ctx, e, baseName); candidate != nil {
				return candidate.ID, nil
			}
		}
		return r.resolveFromByCallsiteCandidate(ctx, e, name)
	case basetypes.EdgeReturnsTo:
		candidate, err := r.resolveFromByCallsiteCandidate(ctx, e, name)
		if err != nil || candidate != "" {
			return candidate, err
		}
		candidateNode := valueFlowTypeCandidate(ctx, e, name)
		if candidateNode == nil {
			return "", nil
		}
		return candidateNode.ID, nil
	case basetypes.EdgeValueFlow:
		candidate, err := r.resolveFromByCallsiteCandidate(ctx, e, name)
		if err != nil || candidate != "" {
			return candidate, err
		}
		candidateNode := valueFlowTypeCandidate(ctx, e, name)
		if candidateNode == nil {
			return "", nil
		}
		return candidateNode.ID, nil
	default:
		return "", nil
	}
}

// buildMethodSetIndex records Go embedding with concrete type-node identities.
func (ctx *ResolverContext) buildMethodSetIndex(g graph_store.ContextReader) error {
	edges, err := graph_store.ReadAllEdgesStrict(ctx.context, g)
	if err != nil {
		return err
	}
	for _, edge := range edges {
		if !promotesMethods(edge) {
			continue
		}
		child := ctx.nodeByID[edge.From]
		if !isMethodSetTypeNode(child) {
			continue
		}
		parent := resolveCompositionTargetNode(ctx, edge)
		if parent == nil || parent.ID == child.ID {
			continue
		}
		relation := methodSetRelation{targetID: parent.ID, pointer: embeddedPointer(edge)}
		ctx.methodSetParents[child.ID] = appendUniqueMethodSetRelation(ctx.methodSetParents[child.ID], relation)
	}
	for childID := range ctx.methodSetParents {
		sort.SliceStable(ctx.methodSetParents[childID], func(i, j int) bool {
			left, right := ctx.methodSetParents[childID][i], ctx.methodSetParents[childID][j]
			if left.targetID != right.targetID {
				return left.targetID < right.targetID
			}
			return !left.pointer && right.pointer
		})
	}
	return nil
}

// addPersistedImportBindings records structured bindings materialized by the indexer.
func (ctx *ResolverContext) addPersistedImportBindings(bindings []graph_store.ImportBinding) {
	for _, binding := range bindings {
		if binding.LocalName == "" || binding.ImportPath == "" {
			continue
		}
		key := importBindingFileKey{scopeID: binding.ScopeID, filePath: canonicalGraphPath(binding.FilePath)}
		aliases := ctx.importAliasesByFile[key]
		if aliases == nil {
			aliases = make(map[string]importedSymbol)
			ctx.importAliasesByFile[key] = aliases
		}
		if _, exists := aliases[binding.LocalName]; exists {
			continue
		}
		moduleClass := binding.ModuleClass
		if moduleClass == basetypes.ModuleUnknown {
			moduleClass = basetypes.ModuleDependency
			if strings.HasPrefix(binding.ImportPath, ".") || strings.HasPrefix(binding.ImportPath, "/") {
				moduleClass = basetypes.ModuleLocalProject
			}
		}
		aliases[binding.LocalName] = importedSymbol{
			localName: binding.LocalName, name: binding.ImportedName, importPath: binding.ImportPath,
			declaredPackageName: binding.DeclaredPackageName, bindingKind: binding.BindingKind,
			resolutionSource: binding.ResolutionSource, origin: binding.Origin,
			moduleClass: moduleClass, resolutionState: binding.ResolutionState,
		}
	}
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

func builtinTargetNodeKind(edgeKind basetypes.EdgeKind, builtinKind basetypes.NodeKind, target basetypes.ToNode) basetypes.NodeKind {
	if target.Method != "" || builtinKind == basetypes.KindMethod {
		return basetypes.KindMethod
	}
	switch builtinKind {
	case basetypes.KindType:
		return basetypes.KindType
	case basetypes.KindConstant:
		return basetypes.KindConstant
	case basetypes.KindFunction:
		return basetypes.KindFunction
	}
	if edgeKind == basetypes.EdgeCalls {
		return basetypes.KindFunction
	}
	return basetypes.KindFunction
}
