// Receiver candidate selection, context state, and import adaptation.
package calltarget

import (
	"context"
	"strings"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/resolver/callresolution"
	"github.com/winezer0/codeindex/resolver/candidatepipeline"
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
	if len(callresolution.FilterTypeNodes(ctx.nodesByName[name])) > 1 {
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
		setInferredOrigin(edge, basetypes.ResolverReasonArgOfCallsite)
		return true
	}
	target := ctx.nodeByID[edge.To]
	if target == nil {
		return false
	}
	if isBuiltinNode(target) || isSyntheticNode(target) {
		setInferredOrigin(edge, basetypes.ResolverReasonMaterializedTarget)
		return true
	}
	if edge.Kind == basetypes.EdgeCalls && concreteCallHasStructuralEvidence(ctx, edge, target) {
		edge.Origin = basetypes.OriginASTResolved
		setResolverReason(edge, basetypes.ResolverReasonStructuralTarget)
		return true
	}
	return false
}
func (r *Resolver) replaceConstructorCallWithInstantiation(ctx *ResolverContext, e *basetypes.Edge, targetName string) bool {
	candidate := constructorTypeCandidate(ctx, e, targetName)
	if candidate == nil {
		return false
	}
	replacement := &basetypes.Edge{
		From:               e.From,
		To:                 candidate.ID,
		Kind:               basetypes.EdgeInstantiates,
		SourceFile:         e.SourceFile,
		Line:               e.Line,
		SourceCol:          e.SourceCol,
		ArgCount:           e.ArgCount,
		TargetModuleClass:  e.TargetModuleClass,
		ResolutionState:    e.ResolutionState,
		TargetRelation:     e.TargetRelation,
		ResolutionEvidence: e.ResolutionEvidence,
		CallBoundaryKind:   e.CallBoundaryKind,
		Origin:             basetypes.OriginASTResolved,
	}
	if _, err := r.graph.ApplyEdgeMutationContext(ctx.context, basetypes.EdgeMutation{
		Replacements: []basetypes.EdgeReplacement{{OldKey: basetypes.EdgeKeyOf(e), New: replacement}},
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
	request := receiverResolutionRequest(ctx, edge, receiverType, nil)
	return callresolution.RankReceiver(request, candidate)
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
	if node != nil && node.Kind == basetypes.KindMethod && hasReceiverHint(edge) && receiverTypeIsInterface(ctx, edge) && inferConcreteInterfaceReceiverType(ctx, edge) != "" {
		return true
	}
	if node != nil && node.Kind == basetypes.KindMethod && hasReceiverHint(edge) && basetypes.OriginScore(edge.Origin) <= basetypes.OriginScore(basetypes.OriginASTResolved) && receiverHasReturnBinding(ctx, edge) {
		return true
	}
	if node != nil && node.Kind == basetypes.KindMethod && node.FilePath != "" && hasReceiverHint(edge) && basetypes.OriginScore(edge.Origin) < basetypes.OriginScore(basetypes.OriginASTResolved) {
		return true
	}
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

// receiverHasReturnBinding keeps derived receiver decisions eligible after upstream call reconciliation.
func receiverHasReturnBinding(ctx *ResolverContext, edge *basetypes.Edge) bool {
	for _, id := range basetypes.CallReceiverValues(edge.Meta) {
		for _, binding := range ctx.inEdgesByNode[id] {
			if binding.Kind == basetypes.EdgeReturnsTo && binding.Meta[basetypes.MetaReturnsToCall] == true {
				return true
			}
		}
	}
	return false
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

type receiverResolutionFacts struct {
	ctx  *ResolverContext
	edge *basetypes.Edge
}

// CandidateType returns the normalized declared receiver type of a method candidate.
func (facts receiverResolutionFacts) CandidateType(candidate *basetypes.Node) string {
	if candidate == nil {
		return ""
	}
	return simpleTypeName(candidate.TypeName)
}

// ExactScopeMatches reports whether an exact receiver type belongs to the expected scope.
func (facts receiverResolutionFacts) ExactScopeMatches(candidate *basetypes.Node, receiverType string) bool {
	return receiverCandidateScopeMatches(facts.ctx, facts.edge, candidate, receiverType)
}

// PromotedMethodDepth returns the shortest valid Go embedding path.
func (facts receiverResolutionFacts) PromotedMethodDepth(receiverType string, candidate *basetypes.Node) (int, bool) {
	if facts.ctx == nil {
		return 0, false
	}
	return facts.ctx.promotedMethodDepth(facts.edge, receiverType, candidate)
}

// CandidateLanguage returns the strongest language evidence for a candidate.
func (facts receiverResolutionFacts) CandidateLanguage(candidate *basetypes.Node) string {
	return receiverLanguage(facts.ctx, facts.edge, candidate)
}

// HasScopedAncestor reports whether the candidate owner is inherited by the receiver.
func (facts receiverResolutionFacts) HasScopedAncestor(receiverType string, candidate *basetypes.Node) bool {
	return receiverHasScopedAncestor(facts.ctx, facts.edge, receiverType, candidate)
}

// receiverResolutionRequest adapts resolver indexes to the read-only decision boundary.
func receiverResolutionRequest(ctx *ResolverContext, edge *basetypes.Edge, receiverType string, candidates []*basetypes.Node) callresolution.ReceiverRequest {
	if edgeLanguage(edge) == basetypes.LanguageRust {
		receiverType, _ = rustOuterTypeSuffix(receiverType)
	}
	return callresolution.ReceiverRequest{
		Candidates: candidates, ReceiverType: simpleTypeName(receiverType),
		Facts: receiverResolutionFacts{ctx: ctx, edge: edge},
	}
}

type ResolverContext struct {
	lexical                     *lexicalContext
	context                     context.Context
	reader                      graph_store.ContextGraphReader
	edges                       []*basetypes.Edge
	nodeByID                    map[string]*basetypes.Node
	nodesByName                 map[string][]*basetypes.Node
	fileByPath                  map[string]*basetypes.Node
	dirIndex                    map[string][]*basetypes.Node
	depModuleIndex              map[string][]depModuleEntry
	reachableDirsByFile         map[string]map[string]struct{}
	importAliasesByFile         map[importBindingFileKey]map[string]importedSymbol
	bindingsByFile              map[importBindingFileKey][]graph_store.ImportBinding
	bindingsByLocal             map[importBindingFileKey]map[string][]graph_store.ImportBinding
	nodesByUnitAndName          map[string][]*basetypes.Node
	filesByUnit                 map[string][]*basetypes.Node
	persistedImportFiles        map[importBindingFileKey]struct{}
	workspaceRepos              map[string]map[string]struct{}
	repoWorkspaces              map[string]string
	typeParents                 map[string]map[string]struct{}
	scopedTypeParents           map[string]map[string]struct{}
	methodSetParents            map[string][]methodSetRelation
	callsBySite                 map[callsiteKey][]*basetypes.Edge
	returnsToByFile             map[string][]*basetypes.Edge
	outEdgesByNode              map[string][]*basetypes.Edge
	inEdgesByNode               map[string][]*basetypes.Edge
	referencesByObject          map[string][]*basetypes.Node
	filteredCalls               []passes.FilteredCall
	filteredKeys                map[basetypes.EdgeKey]struct{}
	supersededInterfaceCallKeys map[basetypes.EdgeKey]struct{}
	pendingReindexes            []graph_store.EdgeReindex
	retargetedEdges             map[*basetypes.Edge]struct{}
	discardedEdges              map[*basetypes.Edge]basetypes.EdgeKey
	callCandidateCache          map[string]candidatepipeline.Evaluation
}

func (r *Resolver) resolveImportedFileCall(ctx *ResolverContext, edge *basetypes.Edge, name string) bool {
	if ctx == nil || edge == nil || name == "" {
		return false
	}
	candidates := filterCallCandidates(ctx, edge, ctx.nodesByName[name], languageHint(edge, r.callerNode(ctx, edge)))
	candidates = filterCandidatesByEdgeTargetKind(edge, candidates)
	files := make([][]*basetypes.Node, 0)
	for _, imported := range ctx.importAliasesByFile[ctx.importBindingFileKeyForEdge(edge)] {
		if imported.targetFileID == "" {
			continue
		}
		files = append(files, candidatesInFile(candidates, ctx.nodeByID[imported.targetFileID]))
	}
	matched := callresolution.ResolveImportedFiles(files)
	if matched == nil {
		return false
	}
	return resolveAliasCandidate(ctx, edge, matched)
}

type reExportIndexAdapter struct {
	ctx  *ResolverContext
	edge *basetypes.Edge
}

// ReExportEntries adapts persisted re-export bindings into traversal entries.
func (adapter reExportIndexAdapter) ReExportEntries(fileID, name string) []callresolution.ReExportEntry {
	if adapter.ctx == nil || adapter.edge == nil {
		return nil
	}
	entries := make([]callresolution.ReExportEntry, 0)
	for _, reexport := range adapter.ctx.reExportBindingsForFile(fileID) {
		if reexport.ExportedName != "*" && reexport.ExportedName != name {
			continue
		}
		targetFile := exactReExportBindingTargetFile(adapter.ctx, reexport)
		if targetFile == nil {
			continue
		}
		targetName := reexport.ImportedName
		if targetName == "" || targetName == "*" {
			targetName = name
		}
		candidate := directImportedCandidate(adapter.ctx, adapter.edge, targetFile, targetName)
		entries = append(entries, callresolution.ReExportEntry{TargetFileID: targetFile.ID, TargetName: targetName, Candidate: candidate.node})
	}
	return entries
}

func (ctx *ResolverContext) reExportBindingsForFile(fileID string) []graph_store.ImportBinding {
	if ctx == nil {
		return nil
	}
	owner := ctx.nodeByID[fileID]
	if owner == nil {
		return nil
	}
	path := canonicalGraphPath(owner.FilePath)
	var result []graph_store.ImportBinding
	for key, bindings := range ctx.bindingsByFile {
		if key.filePath != path || (owner.ScopeID != "" && key.scopeID != owner.ScopeID) {
			continue
		}
		for _, binding := range bindings {
			if binding.BindingKind == basetypes.ImportBindingKindReExport {
				result = append(result, binding)
			}
		}
	}
	return result
}
func applyReceiverImportBinding(edge *basetypes.Edge, localName, importPath string) {
	if edge == nil || edge.Meta == nil || localName == "" || importPath == "" {
		return
	}
	// Rust and Python imports identify modules separately from the type selected
	// by the lexical adapter. Replacing that type with the module loses the receiver.
	if edgeLanguage(edge) == basetypes.LanguageRust || edgeLanguage(edge) == basetypes.LanguagePython {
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
