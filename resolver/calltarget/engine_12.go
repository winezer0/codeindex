// Migrated declarations: callsite_index.go, import_bindings.go, lookup_indexes.go, method_set.go, receiver_builtin.go, receiver_matching.go, receiver_scope.go, resolve_alias.go, resolve_argof.go, resolve_factory_receiver.go, resolve_from.go, resolve_name.go, resolve_receiver.go, resolver.go, synthetic_unresolved.go, type_relations.go.
package calltarget

import (
	"path"
	"sort"
	"strings"

	"github.com/winezer0/codeindex/graph/repoutils"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/langmeta/builtin"
	"github.com/winezer0/parser/langmeta/stdlib"
)

// buildCallsiteIndex groups call edges by their source location for dataflow resolution.
func buildCallsiteIndex(edges []*basetypes.Edge) map[callsiteKey][]*basetypes.Edge {
	index := make(map[callsiteKey][]*basetypes.Edge)
	for _, edge := range edges {
		if edge == nil || edge.Kind != basetypes.EdgeCalls {
			continue
		}
		key := callsiteKey{file: canonicalGraphPath(edge.SourceFile), line: edge.Line}
		index[key] = append(index[key], edge)
	}
	return index
}

type importedSymbol struct {
	localName           string
	name                string
	importPath          string
	declaredPackageName string
	targetFileID        string
	bindingKind         string
	resolutionSource    string
	origin              string
	moduleClass         basetypes.ModuleClass
	resolutionState     basetypes.ResolutionState
}

func (ctx *ResolverContext) findFilesByLastDirComp(last string) []*basetypes.Node {
	var out []*basetypes.Node
	for dir, nodes := range ctx.dirIndex {
		if lastPathComp(dir) == last {
			out = append(out, nodes...)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		return resolverNodeKey(out[i]) < resolverNodeKey(out[j])
	})
	return out
}
func receiverConstraintModeOf(e *basetypes.Edge) receiverConstraintMode {
	if edgeReceiverType(e) == "" {
		return receiverConstraintInactive
	}
	switch receiverEvidenceSource(e) {
	case basetypes.ReceiverEvidenceExplicit,
		basetypes.ReceiverEvidenceTyped:
		return receiverConstraintHard
	default:
		return receiverConstraintInactive
	}
}

// languageFromFilePath infers a supported language from a source suffix.
func languageFromFilePath(filePath string) string {
	switch strings.ToLower(path.Ext(filePath)) {
	case ".go":
		return basetypes.LanguageGo
	case ".java":
		return basetypes.LanguageJava
	case ".kt", ".kts":
		return basetypes.LanguageKotlin
	}
	return ""
}

// resolveAliasCandidate writes the unique alias candidate into the call edge.
func resolveAliasCandidate(ctx *ResolverContext, edge *basetypes.Edge, candidate *basetypes.Node) bool {
	if ctx == nil || edge == nil || candidate == nil {
		return false
	}
	queueResolverRetarget(ctx, edge, candidate.ID)
	if edge.To != candidate.ID {
		return false
	}
	applyResolvedDecision(edge, candidate, basetypes.EvidenceExplicitImport|basetypes.EvidenceModuleBinding, basetypes.OriginASTResolved, "import_alias")
	return edge.To == candidate.ID && edge.ResolutionState == basetypes.ResolutionResolved
}

// resolvedCallTargetMatches checks whether the call target is resolved and matches the specified symbol name.
func resolvedCallTargetMatches(call *basetypes.Edge, targetName string) bool {
	if call == nil || repoutils.IsUnresolvedTarget(call.To) {
		return false
	}
	tn := basetypes.ParseUnifiedNodeID(call.To)
	method := tn.Method
	if method == "" {
		method = tn.Name
	}
	return method == targetName
}
func sameScopeTarget(ctx *ResolverContext, targetID, callerID string) bool {
	if ctx == nil {
		return false
	}
	target := ctx.nodeByID[targetID]
	caller := ctx.nodeByID[callerID]
	if target != nil && caller != nil && target.ScopeID != "" && caller.ScopeID != "" {
		return target.ScopeID == caller.ScopeID
	}
	parsed := basetypes.ParseUnifiedNodeID(targetID)
	return caller == nil || parsed.ScopeID == "" || caller.ScopeID == "" || parsed.ScopeID == caller.ScopeID
}

// resolveUnresolvedFromEdge selects the From endpoint resolution strategy by edge type.
func (r *Resolver) resolveUnresolvedFromEdge(ctx *ResolverContext, e *basetypes.Edge) (bool, error) {
	name := unresolvedFromName(e.From)
	if name == "" {
		return false, nil
	}
	candidate, err := r.resolveUnresolvedFromCandidate(ctx, e, name)
	if err != nil || candidate == "" {
		return false, err
	}
	return rewriteEdgeFrom(ctx.context, r.graph, e, candidate, basetypes.OriginASTResolved), nil
}

// resolveArgOfFromMemberBase resolves the member call argument source to the base object variable in the same file.
func (r *Resolver) resolveArgOfFromMemberBase(ctx *ResolverContext, e *basetypes.Edge, exprName string) bool {
	baseName := memberExpressionBase(exprName)
	if baseName == "" {
		return false
	}
	candidate := sameFileValueCandidate(ctx, e, baseName)
	if candidate == nil {
		return false
	}
	return rewriteEdgeFrom(ctx.context, r.graph, e, candidate.ID, basetypes.OriginASTResolved)
}
func sameImportScope(caller, candidate *basetypes.Node) bool {
	if caller == nil || candidate == nil {
		return true
	}
	if caller.WorkspaceID != "" && candidate.WorkspaceID != "" && caller.WorkspaceID != candidate.WorkspaceID {
		return false
	}
	if caller.ProjectID != "" && candidate.ProjectID != "" && caller.ProjectID != candidate.ProjectID {
		return false
	}
	return caller.RepoPrefix == "" || candidate.RepoPrefix == "" || caller.RepoPrefix == candidate.RepoPrefix
}

// rewriteResolvedTarget writes the structured resolution result.
func rewriteResolvedTarget(ctx *ResolverContext, edge *basetypes.Edge, candidate *basetypes.Node) bool {
	if ctx == nil || edge == nil || candidate == nil {
		return false
	}
	queueResolverRetarget(ctx, edge, candidate.ID)
	if edge.To != candidate.ID {
		return false
	}
	applyResolvedDecision(edge, candidate, basetypes.EvidenceModuleBinding, basetypes.OriginASTResolved, "resolved_target")
	return edge.To == candidate.ID && edge.ResolutionState == basetypes.ResolutionResolved
}
func inheritSyntheticContext(ctx *ResolverContext, e *basetypes.Edge, tn *basetypes.ToNode, language *string) {
	if ctx == nil || e == nil || tn == nil {
		return
	}
	if caller := ctx.nodeByID[e.From]; caller != nil {
		inheritSyntheticNodeContext(tn, language, caller)
		return
	}
	if file := ctx.fileByPath[filepathKey(e.SourceFile)]; file != nil {
		inheritSyntheticNodeContext(tn, language, file)
	}
}

// addScopedTypeParent records a relation using canonical type node IDs.
func (ctx *ResolverContext) addScopedTypeParent(child, parent *basetypes.Node) {
	if ctx == nil || child == nil || parent == nil || child.ID == "" || parent.ID == "" || child.ID == parent.ID {
		return
	}
	parents := ctx.scopedTypeParents[child.ID]
	if parents == nil {
		parents = make(map[string]struct{})
		ctx.scopedTypeParents[child.ID] = parents
	}
	parents[parent.ID] = struct{}{}
}
func sameTypeRelationScope(child, parent *basetypes.Node) bool {
	if child == nil || parent == nil {
		return false
	}
	if child.ScopeID != "" || parent.ScopeID != "" {
		return child.ScopeID != "" && child.ScopeID == parent.ScopeID
	}
	if child.RepoPrefix != "" || parent.RepoPrefix != "" {
		return child.RepoPrefix != "" && child.RepoPrefix == parent.RepoPrefix
	}
	return true
}
func resolvedCallsiteOf(edge *basetypes.Edge) resolvedCallsiteKey {
	argCount := ""
	if edge != nil && edge.ArgCount != nil {
		argCount = edge.ArgCount.String()
	}
	return resolvedCallsiteKey{
		from: edge.From, to: edge.To, kind: edge.Kind,
		file: canonicalGraphPath(edge.SourceFile), line: edge.Line,
		argCount: argCount,
	}
}
func applyReceiverImportPath(edge *basetypes.Edge, importPath string) {
	path := strings.TrimSuffix(strings.TrimSpace(importPath), "/")
	if path == "" {
		return
	}
	localName := path
	if index := strings.LastIndexAny(localName, "/."); index >= 0 && index+1 < len(localName) {
		localName = localName[index+1:]
	}
	applyReceiverImportBinding(edge, localName, path)
}
func (ctx *ResolverContext) addReachableImportDir(sourceFile, importPath string, add func(string, string)) {
	if files := ctx.dirIndex[canonicalGraphPath(importPath)]; len(files) > 0 {
		add(sourceFile, canonicalGraphDir(files[0].FilePath))
		return
	}
	if last := lastPathComp(canonicalGraphPath(importPath)); last != "" {
		if files := ctx.findFilesByLastDirComp(last); len(files) > 0 {
			add(sourceFile, canonicalGraphDir(files[0].FilePath))
		}
	}
}
func compositionTargetCandidates(ctx *ResolverContext, edge *basetypes.Edge) []*basetypes.Node {
	if ctx == nil || edge == nil {
		return nil
	}
	target := basetypes.ParseUnifiedNodeID(edge.To)
	name := target.TypeName
	if name == "" {
		name = target.Name
	}
	return typeCandidates(ctx.nodesByName[simpleTypeName(strings.TrimLeft(strings.TrimSpace(name), "*"))])
}
func builtinMethod(receiverType string, methodName string, e *basetypes.Edge) (builtinMethodSpec, bool) {
	language := edgeLanguage(e)
	symbol := receiverType + "." + methodName
	if !builtin.IsBuiltin(language, symbol) {
		if pkgName := builtinReceiverPkgName(receiverType, language); pkgName != "" {
			if _, ok := stdlib.LookupReceiverMethod(language, pkgName, receiverType, methodName); ok {
				return builtinMethodSpec{pkgName: pkgName, name: symbol, layer: basetypes.SystemLayerStdlib}, true
			}
		}
		if method, ok := stdlib.LookupReceiverMethodByReceiver(language, receiverType, methodName); ok {
			return builtinMethodSpec{pkgName: method.PackagePath, name: symbol, layer: basetypes.SystemLayerStdlib}, true
		}
		return builtinMethodSpec{}, false
	}
	return builtinMethodSpec{name: symbol, layer: basetypes.SystemLayerBuiltin}, true
}

// receiverTargetNeedsResolution excludes valid inherited or promoted method targets from conflict repair.
func receiverTargetNeedsResolution(ctx *ResolverContext, edge *basetypes.Edge, targetNode *basetypes.Node) bool {
	if !receiverTargetConflicts(edge, targetNode) {
		return false
	}
	if ctx == nil || targetNode == nil {
		return true
	}
	_, _, compatible := receiverCandidateRank(ctx, targetNode, edgeReceiverType(edge), edge)
	return !compatible
}
func hasExactImportEvidence(edge *basetypes.Edge) bool {
	if edge == nil || edge.Meta == nil {
		return false
	}
	origin, _ := edge.Meta[basetypes.MetaBindingOrigin].(string)
	if origin == basetypes.OriginASTResolved {
		return true
	}
	path, _ := edge.Meta[basetypes.MetaImportPath].(string)
	return strings.TrimSpace(path) != ""
}

// isTypeReferenceEdge identifies edges whose imported target must be a type,
// rather than a callable symbol. Dynamic-language constructors commonly arrive
// through require/import aliases and need the same exact-file binding rules.
func isTypeReferenceEdge(kind basetypes.EdgeKind) bool {
	switch kind {
	case basetypes.EdgeInstantiates, basetypes.EdgeTypedAs, basetypes.EdgeExtends, basetypes.EdgeImplements:
		return true
	default:
		return false
	}
}

// uniqueCandidateInDirectory resolves package-qualified symbols when the
// import edge points to one representative file in a multi-file package.
func uniqueCandidateInDirectory(candidates []*basetypes.Node, targetFile *basetypes.Node) *basetypes.Node {
	if targetFile == nil || targetFile.FilePath == "" {
		return nil
	}
	targetDir := path.Dir(canonicalGraphPath(targetFile.FilePath))
	return uniqueCallableCandidate(candidates, func(candidate *basetypes.Node) bool {
		return path.Dir(canonicalGraphPath(candidate.FilePath)) == targetDir
	})
}

// callableCandidates returns callable candidates satisfying the constraint.
func callableCandidates(candidates []*basetypes.Node, matches func(*basetypes.Node) bool) []*basetypes.Node {
	matched := make([]*basetypes.Node, 0, len(candidates))
	for _, candidate := range candidates {
		if candidate == nil || !isCallableNode(candidate) || !matches(candidate) {
			continue
		}
		matched = append(matched, candidate)
	}
	return matched
}

// receiverCallArgCount preserves the parser's arity whether it is stored on the edge or target ID.
func receiverCallArgCount(edge *basetypes.Edge) *basetypes.ArityRange {
	if edge == nil {
		return nil
	}
	if edge.ArgCount != nil {
		return edge.ArgCount
	}
	target := basetypes.ParseUnifiedNodeID(edge.To)
	return target.ArgCount
}
func candidateMatchesImportPath(candidatePath, repoPrefix, importPath string) bool {
	if dirMatchesImport(path.Dir(candidatePath), importPath) || moduleFileMatchesImport(candidatePath, importPath) {
		return true
	}
	modulePath := repoModulePath(repoPrefix)
	if modulePath == "" || !strings.HasPrefix(importPath, modulePath+"/") {
		return false
	}
	relative := strings.TrimPrefix(importPath, modulePath+"/")
	return dirMatchesImport(path.Dir(candidatePath), relative) || moduleFileMatchesImport(candidatePath, relative)
}

// hasReceiverHint checks whether the call edge carries explicit receiver information.
func hasReceiverHint(e *basetypes.Edge) bool {
	if edgeReceiverType(e) != "" {
		return true
	}
	if e == nil || e.Meta == nil {
		return false
	}
	receiver, _ := e.Meta[basetypes.MetaReceiver].(string)
	return strings.TrimSpace(receiver) != ""
}

// resolvedEdgeTargetName extracts the method or function name from the resolved edge target.
func resolvedEdgeTargetName(ctx *ResolverContext, e *basetypes.Edge) string {
	if ctx == nil || e == nil {
		return ""
	}
	if node := ctx.nodeByID[e.To]; node != nil && node.Name != "" {
		return node.Name
	}
	tn := basetypes.ParseUnifiedNodeID(e.To)
	return toNodeSymbolName(tn)
}

// SetLSPHelper injects compiler-grade symbol resolution (noop in resolver).
func (r *Resolver) SetLSPHelper(h interface{}) { /* noop */ }
