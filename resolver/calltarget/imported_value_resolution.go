// Imported symbol, value-flow, and relation target resolution.
package calltarget

import (
	"context"
	"path"
	"sort"
	"strings"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/graph/repoutils"
	"github.com/winezer0/codeindex/resolver/callresolution"
	"github.com/winezer0/codeindex/resolver/importresolve"
	"github.com/winezer0/parser/basetypes"
)

// candidateIDs extracts deduplicated and sorted candidate node IDs.
func candidateIDs(candidates []*basetypes.Node) []string {
	seen := make(map[string]struct{})
	ids := make([]string, 0, len(candidates))
	for _, candidate := range candidates {
		if candidate == nil || candidate.ID == "" {
			continue
		}
		if _, ok := seen[candidate.ID]; ok {
			continue
		}
		seen[candidate.ID] = struct{}{}
		ids = append(ids, candidate.ID)
	}
	sort.Strings(ids)
	return ids
}
func (ctx *ResolverContext) importedSymbolForEdge(edge *basetypes.Edge, name string) (importedSymbol, bool) {
	if edge == nil {
		return importedSymbol{}, false
	}
	key := ctx.importBindingFileKeyForEdge(edge)
	bindings := ctx.bindingsByLocal[key][name]
	if binding, ok := importresolve.SelectBindingAt(bindings, edge.Line, edge.SourceCol); ok {
		imported := importedSymbolFromBinding(binding)
		owner := ctx.fileOwnerForUnit(binding.TargetUnitID)
		if bindingProvidesTargetFile(ctx, binding, owner) && owner != nil {
			imported.targetFileID = owner.ID
		}
		if edgeImport, exists := ctx.importAliasesByFile[key][name]; exists && edgeImport.importPath == imported.importPath && edgeImport.name == imported.name {
			imported.targetFileID = edgeImport.targetFileID
		}
		return imported, true
	}
	imported, ok := ctx.importAliasesByFile[key][name]
	return imported, ok && len(bindings) == 0
}

func importedSymbolFromBinding(binding graph_store.ImportBinding) importedSymbol {
	moduleClass := binding.ModuleClass
	if moduleClass == basetypes.ModuleUnknown {
		moduleClass = basetypes.ModuleDependency
		if strings.HasPrefix(binding.ImportPath, ".") || strings.HasPrefix(binding.ImportPath, "/") {
			moduleClass = basetypes.ModuleLocalProject
		}
	}
	return importedSymbol{localName: binding.LocalName, name: binding.ImportedName, importPath: binding.ImportPath,
		declaredPackageName: binding.DeclaredPackageName, bindingKind: binding.BindingKind,
		resolutionSource: binding.ResolutionSource, origin: binding.Origin, moduleClass: moduleClass,
		resolutionState: binding.ResolutionState, targetUnitID: binding.TargetUnitID}
}

func (r *Resolver) resolveImportedUnitCandidate(ctx *ResolverContext, edge *basetypes.Edge, imported importedSymbol) (bool, bool) {
	if ctx == nil || imported.targetUnitID == "" {
		return false, false
	}
	candidates := filterCandidatesByEdgeTargetKind(edge, filterCallCandidates(ctx, edge,
		ctx.nodesByUnitAndName[imported.targetUnitID+"\x00"+imported.name], languageHint(edge, r.callerNode(ctx, edge))))
	if candidate := uniqueImportedValueDeclaration(edge, imported, candidates); candidate != nil {
		return true, resolveAliasCandidate(ctx, edge, candidate)
	}
	if len(candidates) == 1 {
		return true, resolveAliasCandidate(ctx, edge, candidates[0])
	}
	if len(candidates) > 1 {
		return true, annotateCandidateEvidence(ctx, edge, candidates, basetypes.CandidateMatchCodeUnit,
			basetypes.ResolverReasonByNameCodeUnitAmbiguous, imported.targetUnitID, imported.name)
	}
	return false, false
}

// uniqueImportedValueDeclaration selects the package declaration behind an imported value read.
func uniqueImportedValueDeclaration(edge *basetypes.Edge, imported importedSymbol, candidates []*basetypes.Node) *basetypes.Node {
	if edge == nil || edge.Kind != basetypes.EdgeReads {
		return nil
	}
	var selected *basetypes.Node
	for _, candidate := range candidates {
		if candidate == nil || (candidate.Kind != basetypes.KindVariable && candidate.Kind != basetypes.KindConstant && candidate.Kind != basetypes.KindEnumMember) {
			continue
		}
		if imported.declaredPackageName != "" && candidate.PkgName != imported.declaredPackageName {
			continue
		}
		if selected != nil && selected.ID != candidate.ID {
			return nil
		}
		selected = candidate
	}
	return selected
}

// unresolvedFromName extracts the symbol name from the From endpoint placeholder.
func unresolvedFromName(from string) string {
	tn, ok := repoutils.ParseUnresolvedTarget(from)
	if !ok {
		return ""
	}
	return virtualSourceName(tn)
}

// virtualSourceName projects the symbol used to find a source candidate.
func virtualSourceName(tn basetypes.ToNode) string {
	if tn.TypeName != "" {
		return simpleTypeName(tn.TypeName)
	}
	if tn.Name != "" {
		return unresolvedSymbolName(tn.Name)
	}
	if tn.Method != "" {
		return unresolvedSymbolName(tn.Method)
	}
	return ""
}

// rewriteEdgeFrom safely rewrites the From endpoint of an edge by deleting and re-adding.
func rewriteEdgeFrom(ctx context.Context, g graph_store.MutationWriter, e *basetypes.Edge, newFrom, origin string) bool {
	if e == nil || newFrom == "" || e.From == newFrom {
		return false
	}
	oldKey := basetypes.EdgeKeyOf(e)
	clone := *e
	clone.SetSourceID(newFrom)
	if origin != "" {
		clone.Origin = origin
	}
	if _, err := g.ApplyEdgeMutationContext(ctx, basetypes.EdgeMutation{
		Replacements: []basetypes.EdgeReplacement{{OldKey: oldKey, New: &clone}},
	}); err != nil {
		return false
	}
	*e = clone
	return true
}

// receiverMemberLocal checks whether the member_of inbound edge points to the specified receiver local variable.
func receiverMemberLocal(ctx *ResolverContext, edge *basetypes.Edge, receiver string, call *basetypes.Edge) *basetypes.Node {
	if edge == nil || (edge.Kind != basetypes.EdgeMemberOf && edge.Kind != basetypes.EdgeParamOf) || edge.From == "" {
		return nil
	}
	node := ctx.nodeByID[edge.From]
	if node == nil || node.Name != receiver || node.FilePath != call.SourceFile {
		return nil
	}
	if node.Kind == basetypes.KindParam && edgeLanguage(call) != basetypes.LanguageGo {
		return nil
	}
	if node.Kind != basetypes.KindLocal && node.Kind != basetypes.KindVariable && node.Kind != basetypes.KindParam {
		return nil
	}
	return node
}

// typeRelationRequest adapts graph reachability facts to the resolution boundary.
func typeRelationRequest(ctx *ResolverContext, edge *basetypes.Edge, candidates []*basetypes.Node) callresolution.TypeRelationRequest {
	request := callresolution.TypeRelationRequest{Facts: make([]callresolution.TypeRelationFact, 0, len(candidates))}
	if edge == nil {
		return request
	}
	request.EdgeKind = edge.Kind
	callerFile := canonicalGraphPath(edge.SourceFile)
	if callerFile == "" && ctx != nil {
		callerFile = canonicalGraphPath(callerFilePath(ctx.nodeByID[edge.From], edge))
	}
	var dirs map[string]struct{}
	if ctx != nil {
		dirs = ctx.reachableDirsByFile[callerFile]
	}
	for _, candidate := range candidates {
		reachable := false
		if candidate != nil && candidate.FilePath != "" {
			_, reachable = dirs[path.Dir(canonicalGraphPath(candidate.FilePath))]
		}
		request.Facts = append(request.Facts, callresolution.TypeRelationFact{Node: candidate, Reachable: reachable})
	}
	return request
}

// valueTypeFacts adapts graph scope evidence for value-flow type selection.
func valueTypeFacts(ctx *ResolverContext, edge *basetypes.Edge, candidates []*basetypes.Node) []callresolution.ValueTypeFact {
	facts := make([]callresolution.ValueTypeFact, 0, len(candidates))
	if ctx == nil || edge == nil {
		return facts
	}
	callerFile := canonicalGraphPath(edge.SourceFile)
	dirs := ctx.reachableDirsByFile[callerFile]
	anchorRepo := pkgName(ctx.nodeByID[edge.To])
	for _, candidate := range candidates {
		fact := callresolution.ValueTypeFact{Node: candidate}
		if candidate != nil {
			candidatePath := canonicalGraphPath(candidate.FilePath)
			fact.SameFile = callerFile != "" && candidatePath == callerFile
			_, fact.Reachable = dirs[path.Dir(candidatePath)]
			fact.SameRepository = anchorRepo != "" && pkgName(candidate) == anchorRepo
		}
		facts = append(facts, fact)
	}
	return facts
}

// importedSymbol returns the original symbol and target file corresponding to a file-level import alias.
func (ctx *ResolverContext) importedSymbol(filePath, name string) (importedSymbol, bool) {
	path := canonicalGraphPath(filePath)
	var found importedSymbol
	foundCount := 0
	for key, aliases := range ctx.importAliasesByFile {
		if key.filePath != path {
			continue
		}
		if imported, ok := aliases[name]; ok {
			found = imported
			foundCount++
		}
	}
	return found, foundCount == 1
}
func importedMethodSetTypeNode(ctx *ResolverContext, candidates []*basetypes.Node, imported importedSymbol) *basetypes.Node {
	if imported.targetUnitID != "" {
		if candidate := uniqueTypeCandidate(candidates, func(node *basetypes.Node) bool { return node.UnitID == imported.targetUnitID }); candidate != nil {
			return candidate
		}
	}
	targetFile := ctx.nodeByID[imported.targetFileID]
	if candidate := uniqueTypeCandidateInFile(candidates, targetFile); candidate != nil {
		return candidate
	}
	return nil
}

// receiverLanguage determines the strongest available language evidence.
func receiverLanguage(ctx *ResolverContext, edge *basetypes.Edge, candidate *basetypes.Node) string {
	language := edgeLanguage(edge)
	if language == "" && ctx != nil && edge != nil {
		if caller := ctx.nodeByID[edge.From]; caller != nil {
			language = caller.Language
		}
	}
	if language == "" && candidate != nil {
		language = candidate.Language
	}
	if language == "" && edge != nil {
		language = languageFromFilePath(edge.SourceFile)
	}
	return language
}
func directImportedCandidate(ctx *ResolverContext, edge *basetypes.Edge, targetFile *basetypes.Node, name string) reexportCandidate {
	candidates := ctx.nodesByName[name]
	if isTypeReferenceEdge(edge.Kind) {
		candidates = callresolution.FilterTypeNodes(candidates)
		if candidate := uniqueTypeCandidateInFile(candidates, targetFile); candidate != nil {
			return reexportCandidate{node: candidate}
		}
		return reexportCandidate{}
	}
	candidates = filterCallCandidates(ctx, edge, candidates, languageHint(edge, rCallerNode(ctx, edge)))
	candidates = filterCandidatesByEdgeTargetKind(edge, candidates)
	if candidate := uniqueCandidateInFile(candidates, targetFile); candidate != nil {
		return reexportCandidate{node: candidate}
	}
	return reexportCandidate{}
}
func isResolvedCallEdge(ctx *ResolverContext, edge *basetypes.Edge) bool {
	if edge == nil || edge.Kind != basetypes.EdgeCalls {
		return false
	}
	if ctx == nil || edge.Origin == basetypes.OriginSpeculative {
		return false
	}
	if receiverTargetNeedsResolution(ctx, edge, ctx.nodeByID[edge.To]) {
		return false
	}
	if node := ctx.nodeByID[edge.To]; node != nil {
		return node.ResolutionState != basetypes.ResolutionMissing
	}
	return edge.To != "" && basetypes.IsResolvedEdge(edge)
}
func (r *Resolver) hasResolvedInstantiationTarget(ctx *ResolverContext, edge *basetypes.Edge, targetName string) bool {
	edges, err := graph_store.ReadOutEdgesStrict(ctx.context, r.graph, edge.From)
	if err != nil {
		return false
	}
	for _, other := range edges {
		if other == nil || other.Kind != basetypes.EdgeInstantiates || other.Line != edge.Line || other.SourceCol != edge.SourceCol {
			continue
		}
		if !sameCallArity(other.ArgCount, edge.ArgCount) {
			continue
		}
		if typeNameFromEdgeTarget(ctx, other) == targetName && !repoutils.IsUnresolvedTarget(other.To) {
			return true
		}
	}
	return false
}

func sameCallArity(left, right *basetypes.ArityRange) bool {
	if left == nil || right == nil {
		return left == right
	}
	return left.String() == right.String()
}

func uniqueCandidateIDTypeNode(ctx *ResolverContext, edge *basetypes.Edge, candidates []*basetypes.Node) *basetypes.Node {
	if ctx == nil || edge == nil || edge.Meta == nil {
		return nil
	}
	ids := candidateIDsFromEdge(edge)
	if len(ids) != 1 {
		return nil
	}
	for _, candidate := range candidates {
		if candidate != nil && candidate.ID == ids[0] {
			return candidate
		}
	}
	return nil
}

// filterCandidatesByEdgeTargetKind preserves the parser's callable kind when an import alias precedes target-path resolution.
func filterCandidatesByEdgeTargetKind(edge *basetypes.Edge, candidates []*basetypes.Node) []*basetypes.Node {
	if edge == nil {
		return candidates
	}
	if edge.Kind == basetypes.EdgeTypedAs || edge.Meta != nil && edge.Meta[basetypes.MetaRefContext] == basetypes.RefContextType {
		return callresolution.FilterTypeNodes(candidates)
	}
	if edge.Kind != basetypes.EdgeCalls {
		return candidates
	}
	target := edge.TargetIdentity()
	if target.NodeKind != basetypes.KindFunction && target.NodeKind != basetypes.KindMethod {
		return candidates
	}
	if target.PkgName == "" && !hasExactImportEvidence(edge) {
		return candidates
	}
	return callresolution.FilterTargetKind(candidates, target.NodeKind)
}

// memberOwnerType finds the owning type name of a method via member_of edges.
func (r *Resolver) memberOwnerType(ctx *ResolverContext, methodID string) string {
	if r == nil || r.graph == nil || ctx == nil || methodID == "" {
		return ""
	}
	for _, edge := range ctx.outEdgesByNode[methodID] {
		if edge == nil || edge.Kind != basetypes.EdgeMemberOf {
			continue
		}
		if typeName := typeNameFromNode(ctx.nodeByID[edge.To]); typeName != "" {
			return typeName
		}
	}
	return ""
}

// resolveUnmatchedReceiverCall records receiver evidence without materializing an unconfirmed target.
func (r *Resolver) resolveUnmatchedReceiverCall(ctx *ResolverContext, e *basetypes.Edge, tn basetypes.ToNode, methodName string) (bool, error) {
	receiverType := edgeReceiverType(e)
	if receiverType == "" || methodName == "" || receiverConstraintModeFor(ctx, e) == receiverConstraintInactive {
		return false, nil
	}
	candidates := filterCallCandidates(ctx, e, ctx.nodesByName[methodName], languageHint(e, r.callerNode(ctx, e)))
	candidates = filterImpossibleStaticReceivers(ctx, e, receiverType, candidates)
	annotateCandidateEvidence(ctx, e, candidates, basetypes.CandidateMatchReceiverType,
		basetypes.ResolverReasonCrossFileOrDynamic, tn.PkgName, methodName)
	if e.Meta == nil {
		e.Meta = make(map[string]any)
	}
	e.Meta[basetypes.MetaReceiverType] = receiverType
	return true, nil
}

// filterImpossibleStaticReceivers removes private static receiver conflicts while retaining dynamic candidates.
func filterImpossibleStaticReceivers(ctx *ResolverContext, edge *basetypes.Edge, receiver string, candidates []*basetypes.Node) []*basetypes.Node {
	retained := make([]*basetypes.Node, 0, len(candidates))
	for _, candidate := range candidates {
		if candidate != nil && candidate.Language == basetypes.LanguageJava && candidate.Meta[basetypes.MetaIsStatic] == true && candidate.Meta[basetypes.MetaVisibility] == basetypes.VisibilityPrivate && candidate.TypeName != "" {
			if _, _, compatible := receiverCandidateRank(ctx, candidate, receiver, edge); !compatible {
				continue
			}
		}
		retained = append(retained, candidate)
	}
	return retained
}
func syntheticNodeKind(edgeKind basetypes.EdgeKind, targetKind basetypes.NodeKind) basetypes.NodeKind {
	if targetKind != "" {
		return targetKind
	}
	switch edgeKind {
	case basetypes.EdgeReads:
		return basetypes.KindField
	case basetypes.EdgeAnnotated:
		return basetypes.KindType
	case basetypes.EdgeComposes:
		return basetypes.KindType
	default:
		return basetypes.KindFunction
	}
}
func (r *Resolver) hasResolvedRelationTarget(ctx *ResolverContext, edge *basetypes.Edge, targetName string) bool {
	edges, err := graph_store.ReadOutEdgesStrict(ctx.context, r.graph, edge.From)
	if err != nil {
		return false
	}
	for _, other := range edges {
		if other == nil || other == edge || other.Kind != edge.Kind || repoutils.IsUnresolvedTarget(other.To) {
			continue
		}
		if typeNameFromEdgeTarget(ctx, other) == targetName {
			return true
		}
	}
	return false
}
func candidateIDsFromEdge(edge *basetypes.Edge) []string {
	if edge == nil || edge.Meta == nil {
		return nil
	}
	evidence, err := basetypes.DecodeCandidateEvidence(edge.Meta[basetypes.MetaCandidateEvidence])
	if err != nil {
		return nil
	}
	ids := make([]string, 0, len(evidence))
	for _, candidate := range evidence {
		ids = append(ids, candidate.CandidateID)
	}
	return ids
}
