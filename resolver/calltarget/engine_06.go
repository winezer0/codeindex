// Migrated declarations: constructor_calls.go, import_bindings.go, lookup_indexes.go, method_set.go, receiver_matching.go, resolve.go, resolve_alias.go, resolve_factory_receiver.go, resolve_receiver.go, resolve_reexports.go, upgrade_weak_origins.go.
package calltarget

import (
	"context"
	"strings"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/resolver/passes"
	"github.com/winezer0/parser/basetypes"
)

func compositionTargetFailureReason(ctx *ResolverContext, edge *basetypes.Edge) string {
	if ctx == nil || edge == nil {
		return basetypes.ResolverReasonCompositionTargetUnresolved
	}
	target := basetypes.ToNodeFromID(edge.To)
	rawName := target.TypeName
	if rawName == "" {
		rawName = target.Name
	}
	rawName = strings.TrimLeft(strings.TrimSpace(rawName), "*")
	name := simpleTypeName(rawName)
	if name == "" {
		return basetypes.ResolverReasonCompositionTargetUnresolved
	}
	if target.PkgName != "" && qualifiedReceiverPackage(rawName) == "" {
		rawName = target.PkgName + "." + rawName
	}
	if qualifier := qualifiedReceiverPackage(rawName); qualifier != "" {
		if _, ok := ctx.importedSymbolForEdge(edge, qualifier); !ok {
			return basetypes.ResolverReasonCompositionTargetUnresolved
		}
	}
	if len(typeCandidates(ctx.nodesByName[name])) > 1 {
		return basetypes.ResolverReasonCompositionTargetAmbiguous
	}
	return basetypes.ResolverReasonCompositionTargetUnresolved
}
func interfaceReceiverCandidate(ctx *ResolverContext, edge *basetypes.Edge, methodName string) *basetypes.Node {
	if ctx == nil || edge == nil || methodName == "" {
		return nil
	}
	receiverType := simpleTypeName(edgeReceiverType(edge))
	qualifiedPackage := ""
	if edge.Meta != nil {
		if raw, ok := edge.Meta[basetypes.MetaReceiverType].(string); ok {
			qualifiedPackage = qualifiedReceiverPackage(raw)
		}
	}
	var matches []*basetypes.Node
	for _, candidate := range ctx.nodesByName[methodName] {
		if candidate == nil || candidate.Kind != basetypes.KindMethod || simpleTypeName(candidate.TypeName) != receiverType {
			continue
		}
		if qualifiedPackage != "" && candidate.PkgName != "" &&
			candidate.PkgName != qualifiedPackage && !strings.HasSuffix(candidate.PkgName, "."+qualifiedPackage) {
			continue
		}
		matches = append(matches, candidate)
	}
	if len(matches) == 1 {
		return matches[0]
	}
	return nil
}

// upgradeWeakOrigin promotes a concrete edge when a later resolver pass has
// stronger structural evidence than the original text/name match. It never
// changes the target of a synthetic edge; synthetic targets remain inferred
// until a separate exact binding can identify their concrete declaration.
func upgradeWeakOrigin(ctx *ResolverContext, edge *basetypes.Edge) bool {
	if ctx == nil || edge == nil || edge.Origin != basetypes.OriginTextMatched {
		return false
	}
	if edge.Kind == basetypes.EdgeArgOf && hasStrongCallsiteEvidence(ctx, edge) {
		setInferredOrigin(edge, "arg_of_callsite")
		return true
	}
	target := ctx.nodeByID[edge.To]
	if target == nil {
		return false
	}
	if isBuiltinNode(target) || isSyntheticNode(target) {
		setInferredOrigin(edge, "materialized_target")
		return true
	}
	if edge.Kind == basetypes.EdgeCalls && concreteCallHasStructuralEvidence(ctx, edge, target) {
		edge.Origin = basetypes.OriginASTResolved
		setResolverReason(edge, "structural_target")
		return true
	}
	return false
}
func (r *Resolver) replaceConstructorCallWithInstantiation(ctx *ResolverContext, e *basetypes.Edge, targetName string) bool {
	candidate := constructorTypeCandidate(ctx, e, targetName)
	if candidate == nil {
		return false
	}
	removed, err := r.graph.RemoveEdgeContext(ctx.context, e.From, e.To, e.Kind)
	if err != nil || !removed {
		return false
	}
	if err := r.graph.AddEdgeContext(ctx.context, &basetypes.Edge{
		From:               e.From,
		To:                 candidate.ID,
		Kind:               basetypes.EdgeInstantiates,
		SourceFile:         e.SourceFile,
		Line:               e.Line,
		TargetModuleClass:  e.TargetModuleClass,
		ResolutionState:    e.ResolutionState,
		TargetRelation:     e.TargetRelation,
		ResolutionEvidence: e.ResolutionEvidence,
		BoundaryKind:       e.BoundaryKind,
		Origin:             basetypes.OriginASTResolved,
	}); err != nil {
		return false
	}
	return true
}

// attachPersistedImportTarget enriches a structured binding with the concrete
// import edge target when the graph already resolved the module/file endpoint.
// The persisted side table deliberately stores no unstable target node ID.
func (ctx *ResolverContext) attachPersistedImportTarget(edge *basetypes.Edge) {
	if edge == nil || edge.SourceFile == "" {
		return
	}
	importPath := basetypes.ToNodeFromID(edge.To).PkgName
	if edge.Meta != nil {
		if value, ok := edge.Meta[basetypes.MetaImportPath].(string); ok && value != "" {
			importPath = value
		}
	}
	alias := edge.Alias
	if alias == "" {
		alias = lastPathComp(canonicalGraphPath(importPath))
	}
	if alias == "" {
		return
	}
	key := ctx.importBindingFileKeyForEdge(edge)
	targetNode := ctx.nodeByID[edge.To]
	if targetNode != nil && targetNode.UnitID != "" {
		bindings := ctx.bindingsByFile[key]
		for i := range bindings {
			if canonicalGraphPath(bindings[i].ImportPath) == canonicalGraphPath(importPath) {
				bindings[i].TargetUnitID = targetNode.UnitID
			}
		}
		ctx.bindingsByFile[key] = bindings
	}
	if binding, ok := ctx.importAliasesByFile[key][alias]; ok {
		binding.targetFileID = edge.To
		if targetNode != nil {
			binding.targetUnitID = targetNode.UnitID
		}
		ctx.importAliasesByFile[key][alias] = binding
	}
}

// receiverCandidateRank applies exact receiver matching and concrete-language
// method-set relations. Interface constraints never reach this function
// because the parser records them as none evidence.
func receiverCandidateRank(ctx *ResolverContext, candidate *basetypes.Node, receiverType string, edge *basetypes.Edge) (int, string, bool) {
	if candidate == nil {
		return 0, "", false
	}
	candidateType := simpleTypeName(candidate.TypeName)
	receiverType = simpleTypeName(receiverType)
	if candidateType == "" || receiverType == "" {
		return 0, "", false
	}
	if candidateType == receiverType {
		if receiverCandidateScopeMatches(ctx, edge, candidate, receiverType) {
			return 0, basetypes.OriginASTResolved, true
		}
		return 0, "", false
	}
	if depth, ok := ctx.promotedMethodDepth(edge, receiverType, candidate); ok && receiverLanguage(ctx, edge, candidate) == basetypes.LanguageGo {
		return depth, basetypes.OriginASTResolved, true
	}
	if receiverRelationLanguageAllows(ctx, edge, candidate) && receiverHasScopedAncestor(ctx, edge, receiverType, candidate) {
		return 1000, basetypes.OriginASTResolved, true
	}
	return 0, "", false
}

// shouldResolveReceiverCall includes synthetic calls that were materialized before receiver resolution.
func shouldResolveReceiverCall(ctx *ResolverContext, edge *basetypes.Edge) bool {
	if edge == nil {
		return false
	}
	if edge.Origin == basetypes.OriginTextMatched {
		return true
	}
	if ctx == nil {
		return false
	}
	node := ctx.nodeByID[edge.To]
	if receiverTargetNeedsResolution(ctx, edge, node) {
		return true
	}
	if node == nil {
		target := basetypes.ToNodeFromID(edge.To)
		return target.NodeKind == basetypes.KindMethod && target.Method != ""
	}
	if node.Kind != basetypes.KindMethod || node.Meta == nil {
		return false
	}
	synthetic, _ := node.Meta[basetypes.MetaSynthetic].(bool)
	return synthetic || node.ResolutionState == basetypes.ResolutionMissing
}
func isFactoryBindingForReceiver(ctx *ResolverContext, binding, call *basetypes.Edge, receiver string) bool {
	if binding == nil || binding.Kind != basetypes.EdgeReturnsTo || call == nil {
		return false
	}
	if !isPriorReturnsTo(binding, call) || binding.SourceFile != call.SourceFile {
		return false
	}
	targetNode := ctx.nodeByID[binding.To]
	if targetNode != nil {
		if receiver != "" && edgeNodeName(targetNode) != receiver {
			return false
		}
		if receiver == "" && targetNode.Kind != basetypes.KindLocal && targetNode.Kind != basetypes.KindVariable {
			return false
		}
		return sameScopeTarget(ctx, binding.To, call.From)
	}
	target := basetypes.ToNodeFromID(binding.To)
	if receiver != "" && target.Name != receiver {
		return false
	}
	if receiver == "" && target.NodeKind != basetypes.KindLocal && target.NodeKind != basetypes.KindVariable {
		return false
	}
	return sameScopeTarget(ctx, binding.To, call.From)
}

// receiverCandidateDecision ranks receiver candidates and rejects ties.
func receiverCandidateDecision(ctx *ResolverContext, candidates []*basetypes.Node, receiverType string, edge *basetypes.Edge) (*basetypes.Node, string) {
	var best *basetypes.Node
	bestRank := int(^uint(0) >> 1)
	bestOrigin := ""
	ambiguous := false
	for _, c := range candidates {
		if c == nil || c.Kind != basetypes.KindMethod {
			continue
		}
		rank, origin, ok := receiverCandidateRank(ctx, c, receiverType, edge)
		if ok && rank < bestRank {
			best = c
			bestRank = rank
			bestOrigin = origin
			ambiguous = false
		} else if ok && rank == bestRank && best != nil && c.ID != best.ID {
			ambiguous = true
		}
	}
	if ambiguous {
		return nil, ""
	}
	return best, bestOrigin
}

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
	bindingsByFile       map[importBindingFileKey][]graph_store.ImportBinding
	bindingsByLocal      map[importBindingFileKey]map[string][]graph_store.ImportBinding
	nodesByUnitAndName   map[string][]*basetypes.Node
	filesByUnit          map[string][]*basetypes.Node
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
	callCandidateCache   map[string][]*basetypes.Node
}

func (r *Resolver) resolveImportedFileCall(ctx *ResolverContext, edge *basetypes.Edge, name string) bool {
	if ctx == nil || edge == nil || name == "" {
		return false
	}
	candidates := filterCallCandidates(ctx, edge, ctx.nodesByName[name], languageHint(edge, r.callerNode(ctx, edge)))
	candidates = filterCandidatesByEdgeTargetKind(edge, candidates)
	var matched *basetypes.Node
	for _, imported := range ctx.importAliasesByFile[ctx.importBindingFileKeyForEdge(edge)] {
		if imported.targetFileID == "" {
			continue
		}
		candidate := uniqueCandidateInFile(candidates, ctx.nodeByID[imported.targetFileID])
		if candidate == nil {
			continue
		}
		if matched != nil && matched.ID != candidate.ID {
			return false
		}
		matched = candidate
	}
	if matched == nil {
		return false
	}
	return resolveAliasCandidate(ctx, edge, matched)
}

// uniqueImportPathCandidate accepts only exact module-file or module-directory matches.
func uniqueImportPathCandidate(candidates []*basetypes.Node, importPath string) *basetypes.Node {
	importPath = strings.TrimPrefix(canonicalGraphPath(importPath), "./")
	fileExact := callableCandidates(candidates, func(candidate *basetypes.Node) bool {
		candidatePath := canonicalGraphPath(candidate.FilePath)
		return candidatePath == importPath || strings.HasSuffix(candidatePath, "/"+importPath)
	})
	if len(fileExact) == 1 {
		return fileExact[0]
	}
	if len(fileExact) > 1 {
		return nil
	}
	exact := callableCandidates(candidates, func(candidate *basetypes.Node) bool {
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
func collectReExportedCandidates(ctx *ResolverContext, edge *basetypes.Edge, imported importedSymbol, visited map[string]struct{}, candidates map[string]reexportCandidate) {
	for _, reexport := range ctx.reexportsByFile[imported.targetFileID] {
		if !reexportMatchesName(reexport, imported.name) {
			continue
		}
		targetFile := exactReExportTargetFile(ctx, reexport)
		if targetFile == nil {
			continue
		}
		name := reexportTargetName(reexport, imported.name)
		candidate := directImportedCandidate(ctx, edge, targetFile, name)
		if candidate.node != nil {
			candidates[candidate.node.ID] = candidate
			continue
		}
		if _, seen := visited[targetFile.ID]; seen {
			continue
		}
		visited[targetFile.ID] = struct{}{}
		nested := imported
		nested.name = name
		nested.targetFileID = targetFile.ID
		collectReExportedCandidates(ctx, edge, nested, visited, candidates)
	}
}
func applyReceiverImportBinding(edge *basetypes.Edge, localName, importPath string) {
	if edge == nil || edge.Meta == nil || localName == "" || importPath == "" {
		return
	}
	if strings.HasPrefix(strings.TrimSpace(importPath), ".") {
		return
	}
	receiverType, _ := edge.Meta[basetypes.MetaReceiverType].(string)
	if simpleTypeName(receiverType) != localName {
		return
	}
	qualified := strings.ReplaceAll(strings.TrimSpace(importPath), "/", ".")
	if qualified != "" && qualified != localName {
		edge.Meta[basetypes.MetaReceiverType] = qualified
	}
}
