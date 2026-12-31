// Scope, binding, alias, and receiver target validation.
package calltarget

import (
	"path"
	"strings"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/resolver/callresolution"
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
	targetUnitID        string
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
	sortResolverNodes(out)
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
	if edgeLanguage(edge) == basetypes.LanguageKotlin {
		selected := lexicalLookup(ctx, edge, edge.TargetIdentity().Name)
		if imported, ok := kotlinLexicalImport(ctx, edge, selected); ok {
			if edge.Meta == nil {
				edge.Meta = make(map[string]any)
			}
			edge.Meta[basetypes.MetaImportLocalName] = imported.localName
		}
	}
	return applyResolvedDecision(ctx, edge, candidate, basetypes.EvidenceExplicitImport|basetypes.EvidenceModuleBinding, basetypes.OriginASTResolved, basetypes.ResolverReasonImportAlias)
}

// resolvedCallTargetMatches checks whether the call target is resolved and matches the specified symbol name.
func resolvedCallTargetMatches(ctx *ResolverContext, call *basetypes.Edge, targetName string) bool {
	if call == nil || call.HasUnresolvedTarget() {
		return false
	}
	tn := ctx.targetIdentity(call)
	if !tn.IsResolved {
		return false
	}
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
	parsed := basetypes.ToNodeFromID(targetID)
	return caller == nil || parsed.ScopeID == "" || caller.ScopeID == "" || parsed.ScopeID == caller.ScopeID
}

// resolveUnresolvedFromEdge selects the From endpoint resolution strategy by edge type.
func (r *Resolver) resolveUnresolvedFromEdge(ctx *ResolverContext, e *basetypes.Edge) (bool, error) {
	var name string
	if e.UnresolvedSource == nil {
		name = unresolvedFromName(e.From)
	} else if source, ok := e.UnresolvedSourceInfo(); ok {
		name = virtualSourceName(source)
	}
	if name == "" {
		return false, nil
	}
	candidate, err := r.resolveUnresolvedFromCandidate(ctx, e, name)
	if err != nil || candidate == "" {
		return false, err
	}
	if e.From == candidate {
		return false, nil
	}
	oldKey := basetypes.EdgeKeyOf(e)
	e.SetSourceID(candidate)
	e.Origin = basetypes.OriginASTResolved
	// Commit both endpoints together; an immediate source rewrite would leave a queued target's old edge behind.
	ctx.pendingReindexes = append(ctx.pendingReindexes, graph_store.NewEdgeReindex(e, oldKey))
	if ctx.retargetedEdges == nil {
		ctx.retargetedEdges = make(map[*basetypes.Edge]struct{})
	}
	ctx.retargetedEdges[e] = struct{}{}
	return true, nil
}

// resolveArgOfSourceCandidate keeps structured Java field evidence ahead of name fallback.
func (r *Resolver) resolveArgOfSourceCandidate(ctx *ResolverContext, edge *basetypes.Edge, name string) (string, error) {
	if javaReturnChainMarked(edge) {
		if candidate := javaReturnChainField(ctx, edge, name); candidate != nil {
			return candidate.ID, nil
		}
		return "", nil
	}
	if candidate, marked := javaInheritedFieldSourceCandidate(ctx, edge); marked {
		if candidate != nil {
			return candidate.ID, nil
		}
		return "", nil
	}
	baseName := memberExpressionBase(name)
	if baseName != "" {
		if candidate := sameFileValueCandidate(ctx, edge, baseName); candidate != nil {
			return candidate.ID, nil
		}
	} else if candidate := sameFileValueCandidate(ctx, edge, name); candidate != nil {
		return candidate.ID, nil
	}
	if candidate := valueFlowTypeCandidate(ctx, edge, name); candidate != nil {
		return candidate.ID, nil
	}
	return r.resolveFromByCallsiteCandidate(ctx, edge, name)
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
	return applyResolvedDecision(ctx, edge, candidate, basetypes.EvidenceModuleBinding, basetypes.OriginASTResolved, basetypes.ResolverReasonResolvedTarget)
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
	col := 0
	occurrence := ""
	if edge != nil && edge.ArgCount != nil {
		argCount = edge.ArgCount.String()
	}
	if edge != nil {
		col = edge.SourceCol
		occurrence, _ = edge.Meta[basetypes.MetaOccurrenceID].(string)
	}
	return resolvedCallsiteKey{
		from: edge.From, to: edge.To, kind: edge.Kind,
		file: canonicalGraphPath(edge.SourceFile), line: edge.Line,
		col: col, occurrence: occurrence, argCount: argCount,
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
	target := edge.TargetIdentity()
	name := target.TypeName
	if name == "" {
		name = target.Name
	}
	return callresolution.FilterTypeNodes(ctx.nodesByName[simpleTypeName(strings.TrimLeft(strings.TrimSpace(name), "*"))])
}
func builtinMethod(receiverType string, methodName string, e *basetypes.Edge) (builtinMethodSpec, bool) {
	language := edgeLanguage(e)
	symbol := receiverType + "." + methodName
	if builtin.LookupKind(language, symbol, basetypes.KindMethod) && exactImportPath(e) != "" {
		return builtinMethodSpec{}, false
	}
	if !builtin.LookupKind(language, symbol, basetypes.KindMethod) {
		if packagePath := exactImportPath(e); packagePath != "" && packagePath != "*" {
			packagePath = catalogReceiverPackage(language, packagePath, receiverType)
			if method, ok := stdlib.LookupReceiverMethod(language, packagePath, receiverType, methodName); ok {
				return builtinMethodSpec{pkgName: method.PackagePath, name: symbol, layer: basetypes.SystemLayerStdlib, argCount: method.ArgCount}, true
			}
			return builtinMethodSpec{}, false
		}
		if pkgName := builtinReceiverPkgName(receiverType, language); pkgName != "" {
			if method, ok := stdlib.LookupReceiverMethod(language, pkgName, receiverType, methodName); ok {
				return builtinMethodSpec{pkgName: pkgName, name: symbol, layer: basetypes.SystemLayerStdlib, argCount: method.ArgCount}, true
			}
		}
		if method, ok := stdlib.LookupReceiverMethodByReceiver(language, receiverType, methodName); ok {
			return builtinMethodSpec{pkgName: method.PackagePath, name: symbol, layer: basetypes.SystemLayerStdlib, argCount: method.ArgCount}, true
		}
		return builtinMethodSpec{}, false
	}
	arity, _ := builtin.LookupArity(language, symbol, basetypes.KindMethod)
	return builtinMethodSpec{name: symbol, layer: basetypes.SystemLayerBuiltin, argCount: arity}, true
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
	case basetypes.EdgeInstantiates, basetypes.EdgeTypedAs, basetypes.EdgeTypeCandidate, basetypes.EdgeExtends, basetypes.EdgeImplements:
		return true
	default:
		return false
	}
}

// receiverCallArgCount preserves the parser's arity whether it is stored on the edge or target ID.
func receiverCallArgCount(edge *basetypes.Edge) *basetypes.ArityRange {
	if edge == nil {
		return nil
	}
	if edge.ArgCount != nil {
		return edge.ArgCount
	}
	target := edge.TargetIdentity()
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
	// A parser-bound receiver value establishes selector syntax even when its
	// descriptor convention or static type is still unknown.
	if len(basetypes.CallReceiverValues(e.Meta)) > 0 {
		return true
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
	tn := e.TargetIdentity()
	return toNodeSymbolName(tn)
}

// SetLSPHelper injects compiler-grade symbol resolution (noop in resolver).
func (r *Resolver) SetLSPHelper(h interface{}) { /* noop */ }
