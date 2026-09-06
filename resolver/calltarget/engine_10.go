package calltarget

import (
	"context"
	"encoding/json"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/graph/repoutils"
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
	if binding, ok := selectImportBindingAt(bindings, edge.Line); ok {
		imported := importedSymbolFromBinding(binding)
		if edgeImport, exists := ctx.importAliasesByFile[key][name]; exists && edgeImport.importPath == imported.importPath && edgeImport.name == imported.name {
			imported.targetFileID = edgeImport.targetFileID
		}
		return imported, true
	}
	imported, ok := ctx.importAliasesByFile[key][name]
	return imported, ok && len(bindings) == 0
}

func selectImportBindingAt(bindings []graph_store.ImportBinding, line int) (graph_store.ImportBinding, bool) {
	bestLine := -1
	var best graph_store.ImportBinding
	found := false
	for _, binding := range bindings {
		if binding.StartLine > line && line > 0 {
			continue
		}
		priorityLine := binding.StartLine
		if binding.ResolutionSource == basetypes.ImportBindingSourceUserConfig {
			priorityLine = int(^uint(0) >> 1)
		}
		if priorityLine < bestLine {
			continue
		}
		if found && priorityLine == bestLine && (best.ImportPath != binding.ImportPath || best.ImportedName != binding.ImportedName || best.TargetUnitID != binding.TargetUnitID) {
			return graph_store.ImportBinding{}, false
		}
		best, bestLine, found = binding, priorityLine, true
	}
	return best, found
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

// sameFileCandidate returns the unique candidate in the same source file.
func sameFileCandidate(sourceFile string, candidates []*basetypes.Node) *basetypes.Node {
	if sourceFile == "" {
		return nil
	}
	var found *basetypes.Node
	for _, candidate := range candidates {
		if candidate == nil || filepath.ToSlash(candidate.FilePath) != filepath.ToSlash(sourceFile) {
			continue
		}
		if found != nil {
			return nil
		}
		found = candidate
	}
	return found
}

// unresolvedFromName extracts the symbol name from the From endpoint placeholder.
func unresolvedFromName(from string) string {
	tn, ok := repoutils.ParseUnresolvedTarget(from)
	if !ok {
		return ""
	}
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
	oldFrom := e.From
	clone := *e
	clone.From = newFrom
	if origin != "" {
		clone.Origin = origin
	}
	removed, err := g.RemoveEdgeContext(ctx, oldFrom, e.To, e.Kind)
	if err != nil || !removed {
		return false
	}
	return g.AddEdgeContext(ctx, &clone) == nil
}

// importedPathCandidate returns the unique candidate whose physical module path matches the import path.
func importedPathCandidate(candidates []*basetypes.Node, caller *basetypes.Node, importPath string) *basetypes.Node {
	matched := make([]*basetypes.Node, 0, len(candidates))
	for _, node := range candidates {
		if node == nil || node.FilePath == "" || !sameImportScope(caller, node) {
			continue
		}
		candidatePath := canonicalGraphPath(node.FilePath)
		if candidateMatchesImportPath(candidatePath, node.RepoPrefix, importPath) {
			matched = append(matched, node)
		}
	}
	if len(matched) == 1 {
		return matched[0]
	}
	return nil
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
func candidateMetadataSize(edge *basetypes.Edge) int {
	if edge == nil || edge.Meta == nil {
		return 0
	}
	value := map[string]any{
		basetypes.MetaCandidateCount:    edge.Meta[basetypes.MetaCandidateCount],
		basetypes.MetaCandidateIDs:      edge.Meta[basetypes.MetaCandidateIDs],
		basetypes.MetaCandidateSource:   edge.Meta[basetypes.MetaCandidateSource],
		basetypes.MetaCandidateEvidence: edge.Meta[basetypes.MetaCandidateEvidence],
		basetypes.MetaCandidateStatus:   edge.Meta[basetypes.MetaCandidateStatus],
	}
	encoded, err := json.Marshal(value)
	if err != nil {
		return 0
	}
	return len(encoded)
}
func relationCandidateInReachableDir(ctx *ResolverContext, e *basetypes.Edge, candidates []*basetypes.Node) *basetypes.Node {
	callerFile := canonicalGraphPath(e.SourceFile)
	if callerFile == "" {
		callerFile = canonicalGraphPath(callerFilePath(ctx.nodeByID[e.From], e))
	}
	dirs := ctx.reachableDirsByFile[callerFile]
	for _, candidate := range candidates {
		if candidate == nil || candidate.FilePath == "" {
			continue
		}
		dir := path.Dir(canonicalGraphPath(candidate.FilePath))
		if _, ok := dirs[dir]; ok {
			return candidate
		}
	}
	return nil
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
		candidates = typeCandidates(candidates)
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
	return basetypes.IsResolvedTarget(edge.To)
}
func (r *Resolver) hasResolvedInstantiationTarget(ctx *ResolverContext, edge *basetypes.Edge, targetName string) bool {
	edges, err := graph_store.ReadOutEdgesStrict(ctx.context, r.graph, edge.From)
	if err != nil {
		return false
	}
	for _, other := range edges {
		if other == nil || other.Kind != basetypes.EdgeInstantiates || other.Line != edge.Line {
			continue
		}
		if typeNameFromEdgeTarget(ctx, other.To) == targetName && !repoutils.IsUnresolvedTarget(other.To) {
			return true
		}
	}
	return false
}
func uniqueCandidateIDTypeNode(ctx *ResolverContext, edge *basetypes.Edge, candidates []*basetypes.Node) *basetypes.Node {
	if ctx == nil || edge == nil || edge.Meta == nil {
		return nil
	}
	ids, ok := edge.Meta[basetypes.MetaCandidateIDs].([]string)
	if !ok || len(ids) != 1 {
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
	if edge == nil || edge.Kind != basetypes.EdgeCalls {
		return candidates
	}
	target := basetypes.ToNodeFromID(edge.To)
	if target.NodeKind != basetypes.KindFunction && target.NodeKind != basetypes.KindMethod {
		return candidates
	}
	if target.PkgName == "" && !hasExactImportEvidence(edge) {
		return candidates
	}
	return filterCandidatesByTargetKind(candidates, target.NodeKind)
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
	annotateCandidateEvidence(e, candidates, "receiver_type",
		basetypes.ResolverReasonCrossFileOrDynamic, tn.PkgName, methodName)
	if e.Meta == nil {
		e.Meta = make(map[string]any)
	}
	e.Meta[basetypes.MetaReceiverType] = receiverType
	return true, nil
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
		if typeNameFromEdgeTarget(ctx, other.To) == targetName {
			return true
		}
	}
	return false
}
func candidateIDsFromEdge(edge *basetypes.Edge) []string {
	if edge == nil || edge.Meta == nil {
		return nil
	}
	ids, _ := edge.Meta[basetypes.MetaCandidateIDs].([]string)
	return ids
}
