// Resolver lookup indexes, name resolution, and synthetic cleanup.
package calltarget

import (
	"context"
	"sort"
	"strings"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/graph/repoutils"
	"github.com/winezer0/codeindex/resolver/callresolution"
	"github.com/winezer0/codeindex/resolver/resolution"
	"github.com/winezer0/parser/basetypes"
)

// filterCallsiteCallsByColumn prefers exact columns while accepting providers without columns.
func filterCallsiteCallsByColumn(calls []*basetypes.Edge, column int) []*basetypes.Edge {
	if column == 0 {
		return calls
	}
	matched := make([]*basetypes.Edge, 0, len(calls))
	legacy := make([]*basetypes.Edge, 0, 1)
	for _, call := range calls {
		if call == nil {
			continue
		}
		if call.SourceCol == column {
			matched = append(matched, call)
		} else if call.SourceCol == 0 {
			legacy = append(legacy, call)
		}
	}
	if len(matched) == 0 {
		return legacy
	}
	return matched
}

func deduplicateUnresolvedCallsites(edges []*basetypes.Edge) ([]*basetypes.Edge, []basetypes.EdgeKey) {
	seen := make(map[unresolvedCallsiteKey]*basetypes.Edge)
	duplicates := make([]basetypes.EdgeKey, 0)
	active := make([]*basetypes.Edge, 0, len(edges))
	for _, edge := range edges {
		if edge == nil || edge.Kind != basetypes.EdgeCalls || !repoutils.IsUnresolvedEdgeTarget(edge) {
			active = append(active, edge)
			continue
		}
		target := edge.TargetIdentity()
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
		site, _ := edge.Meta[basetypes.MetaCallSiteID].(string)
		occurrence, _ := edge.Meta[basetypes.MetaOccurrenceID].(string)
		col := edge.SourceCol
		key := unresolvedCallsiteKey{
			from: edge.From, file: canonicalGraphPath(edge.SourceFile), line: edge.Line, col: col,
			site: site, occurrence: occurrence, method: method, receiver: simpleTypeName(receiver), argCount: argCount,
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

// targetIdentity reads facts from authoritative scoped nodes and virtual targets.
func (ctx *ResolverContext) targetIdentity(edge *basetypes.Edge) basetypes.ToNode {
	if edge == nil {
		return basetypes.ToNode{}
	}
	if target, unresolved := edge.UnresolvedTargetInfo(); unresolved {
		return target
	}
	if ctx != nil {
		if node := ctx.nodeByID[edge.To]; node != nil {
			if _, err := basetypes.ParseNativeID(edge.To); node.ScopeID != "" || err == nil {
				return node.IdentityTarget()
			}
		}
	}
	return edge.TargetIdentity()
}

// lexicalLanguage retains the language of a resolved call across resolver passes.
func (ctx *ResolverContext) lexicalLanguage(edge *basetypes.Edge) string {
	if language := edgeLanguage(edge); language != "" || ctx == nil || edge == nil {
		return language
	}
	// Historical opaque graph placeholders do not establish a language.
	if _, err := basetypes.ParseNativeID(edge.To); err != nil {
		return ""
	}
	if node := ctx.nodeByID[edge.To]; node != nil && node.Language != "" {
		return node.Language
	}
	if caller := ctx.nodeByID[edge.From]; caller != nil {
		return caller.Language
	}
	return ""
}

// newResolutionRequest adapts one persisted main edge to the runtime resolver contract.
func newResolutionRequest(ctx *ResolverContext, edge *basetypes.Edge) resolution.Request {
	request := resolution.Request{Edge: edge}
	if edge == nil {
		return request
	}
	request.Target = ctx.targetIdentity(edge)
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
			TargetUnitID: imported.targetUnitID,
			BindingKind:  imported.bindingKind, ResolutionSource: imported.resolutionSource,
			Origin: imported.origin, ModuleClass: imported.moduleClass, ResolutionState: imported.resolutionState,
		}
		if request.Import.LocalName == "" {
			request.Import.LocalName = toNodeSymbolName(request.Target)
		}
	}
	return request
}

// resolveByName applies the read-only name decision and persists its outcome.
func (r *Resolver) resolveByName(ctx *ResolverContext, request resolution.Request, target string) bool {
	edge := request.Edge
	if edge != nil && edge.Kind == basetypes.EdgeCalls && hasReceiverHint(edge) && !receiverTypeIsInterface(ctx, edge) {
		return false
	}
	caller := request.Caller
	if caller == nil {
		caller = r.callerNode(ctx, edge)
	}
	result := callresolution.ResolveName(callresolution.NameRequest{
		Target: target, Caller: caller, Index: nameResolutionIndex{ResolverContext: ctx},
		Filter: func(candidates []*basetypes.Node, match callresolution.NameMatch) []*basetypes.Node {
			candidates = filterCallCandidates(ctx, edge, candidates, languageHint(edge, caller))
			candidates = filterCandidatesByEdgeTargetKind(edge, candidates)
			return candidates
		},
	})
	if result.Candidate != nil {
		return resolveAliasCandidate(ctx, edge, result.Candidate)
	}
	if result.Match == callresolution.MatchCurrentUnit {
		return annotateCandidateEvidence(ctx, edge, result.Candidates, basetypes.CandidateMatchCodeUnit, basetypes.ResolverReasonByNameCodeUnitAmbiguous, result.UnitID, target)
	}
	if result.Match != callresolution.MatchGlobalName {
		return false
	}
	changed := annotateCandidateEvidence(ctx, edge, result.Candidates, basetypes.CandidateMatchName, basetypes.ResolverReasonByNameRequiresCodeUnit, "", target)
	if edge != nil && edge.Kind == basetypes.EdgeCalls {
		return changed
	}
	return false
}

// nameResolutionIndex adapts persisted import bindings to read-only name facts.
type nameResolutionIndex struct {
	*ResolverContext
}

// BindingsFor returns normalized import-unit facts visible from a caller file.
func (index nameResolutionIndex) BindingsFor(caller *basetypes.Node) []callresolution.NameBinding {
	bindings := index.ResolverContext.BindingsFor(caller)
	result := make([]callresolution.NameBinding, 0, len(bindings))
	for _, binding := range bindings {
		result = append(result, callresolution.NameBinding{
			TargetUnitID:         binding.TargetUnitID,
			RequiresExplicitName: importBindingRequiresExplicitName(binding),
		})
	}
	return result
}

// BindingsFor returns persisted bindings visible from a caller file.
func (ctx *ResolverContext) BindingsFor(caller *basetypes.Node) []graph_store.ImportBinding {
	if ctx == nil || caller == nil {
		return nil
	}
	key := importBindingFileKey{scopeID: caller.ScopeID, filePath: canonicalGraphPath(caller.FilePath)}
	return ctx.bindingsByFile[key]
}

// NodesInUnit returns declarations with an exact code-unit and name identity.
func (ctx *ResolverContext) NodesInUnit(unitID, name string) []*basetypes.Node {
	if ctx == nil {
		return nil
	}
	return ctx.nodesByUnitAndName[unitID+"\x00"+name]
}

// NodesNamed returns declarations indexed by simple name.
func (ctx *ResolverContext) NodesNamed(name string) []*basetypes.Node {
	if ctx == nil {
		return nil
	}
	return ctx.nodesByName[name]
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
	if matched, applicable := rustReceiverImportScopeMatches(ctx, edge, candidate, rawReceiverType); applicable {
		return matched
	}
	if caller == nil {
		qualifier := qualifiedReceiverPackage(rawReceiverType)
		candidatePkg := pkgName(candidate)
		return qualifier != "" && candidatePkg != "" &&
			(candidatePkg == qualifier || strings.HasSuffix(candidatePkg, "."+qualifier))
	}
	if qualifier := qualifiedReceiverPackage(rawReceiverType); qualifier != "" {
		candidatePkg := pkgName(candidate)
		if candidatePkg != "" {
			if candidatePkg == qualifier || strings.HasSuffix(candidatePkg, "."+qualifier) {
				return true
			}
			return candidate.FilePath != "" && sameImportScope(caller, candidate) && candidateMatchesImportPath(canonicalGraphPath(candidate.FilePath), candidate.RepoPrefix, qualifier)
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
		return r.resolveArgOfSourceCandidate(ctx, e, name)
	case basetypes.EdgeReturnsTo:
		if call := lexicalProjectionCall(ctx, e); call != nil && !call.HasUnresolvedTarget() && ctx.nodeByID[call.To] != nil {
			return call.To, nil
		}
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
func (ctx *ResolverContext) buildMethodSetIndex(g graph_store.ContextSnapshotReader) error {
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
	if ctx.bindingsByFile == nil {
		ctx.bindingsByFile = make(map[importBindingFileKey][]graph_store.ImportBinding)
	}
	if ctx.bindingsByLocal == nil {
		ctx.bindingsByLocal = make(map[importBindingFileKey]map[string][]graph_store.ImportBinding)
	}
	for _, binding := range bindings {
		key := importBindingFileKey{scopeID: binding.ScopeID, filePath: canonicalGraphPath(binding.FilePath)}
		ctx.bindingsByFile[key] = append(ctx.bindingsByFile[key], binding)
		if binding.LocalName != "" {
			if ctx.bindingsByLocal[key] == nil {
				ctx.bindingsByLocal[key] = make(map[string][]graph_store.ImportBinding)
			}
			ctx.bindingsByLocal[key][binding.LocalName] = append(ctx.bindingsByLocal[key][binding.LocalName], binding)
		}
		if binding.LocalName == "" || binding.ImportPath == "" {
			continue
		}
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
		imported := importedSymbol{
			localName: binding.LocalName, name: binding.ImportedName, importPath: binding.ImportPath,
			declaredPackageName: binding.DeclaredPackageName, bindingKind: binding.BindingKind,
			resolutionSource: binding.ResolutionSource, origin: binding.Origin,
			moduleClass: moduleClass, resolutionState: binding.ResolutionState,
			targetUnitID: binding.TargetUnitID,
		}
		owner := ctx.fileOwnerForUnit(binding.TargetUnitID)
		if bindingProvidesTargetFile(ctx, binding, owner) {
			if owner != nil {
				imported.targetFileID = owner.ID
			}
		}
		aliases[binding.LocalName] = imported
	}
}

func bindingProvidesTargetFile(ctx *ResolverContext, binding graph_store.ImportBinding, owner *basetypes.Node) bool {
	if binding.LocalName != "" && binding.LocalName != binding.ImportedName {
		return true
	}
	switch binding.BindingKind {
	case basetypes.ImportBindingKindPackage, basetypes.ImportBindingKindNamespace, basetypes.ImportBindingKindInclude:
		return true
	}
	return ctx != nil && owner != nil && len(ctx.reExportBindingsForFile(owner.ID)) > 0
}

// fileOwnerForUnit returns a file only when one node identity owns the exact unit.
func (ctx *ResolverContext) fileOwnerForUnit(unitID string) *basetypes.Node {
	if ctx == nil || unitID == "" {
		return nil
	}
	var owner *basetypes.Node
	if ctx.filesByUnit != nil {
		for _, hint := range ctx.filesByUnit[unitID] {
			if hint == nil {
				continue
			}
			// The snapshot can contain repeated IDs; the current object remains authoritative.
			node := ctx.nodeByID[hint.ID]
			if node == nil || node.Kind != basetypes.KindFile || node.UnitID != unitID {
				continue
			}
			if owner != nil && owner.ID != node.ID {
				return nil
			}
			owner = node
		}
		return owner
	}
	for _, node := range ctx.nodeByID {
		if node == nil || node.Kind != basetypes.KindFile || node.UnitID != unitID {
			continue
		}
		if owner != nil && owner.ID != node.ID {
			return nil
		}
		owner = node
	}
	return owner
}
