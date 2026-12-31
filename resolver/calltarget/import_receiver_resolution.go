// Import binding, re-export, and receiver-call resolution adapters.
package calltarget

import (
	"fmt"
	"path"
	"strings"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/resolver/callresolution"
	"github.com/winezer0/codeindex/resolver/importresolve"
	"github.com/winezer0/codeindex/resolver/resolution"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/langmeta/builtin"
	"github.com/winezer0/parser/langmeta/externalapi"
	"github.com/winezer0/parser/langmeta/stdlib"
	"github.com/winezer0/parser/modelutils/dynamicdispatch"
)

// resolveImportedTypeReference applies imports before selecting an exact type target.
func (r *Resolver) resolveImportedTypeReference(ctx *ResolverContext, edge *basetypes.Edge, target *basetypes.ToNode, name string) (bool, error) {
	if !isTypeReferenceEdge(edge.Kind) {
		return false, nil
	}
	if err := r.applyImportBinding(ctx, edge, target); err != nil {
		return false, fmt.Errorf("apply type import binding: %w", err)
	}
	if resolveExactImportedTypeReference(ctx, edge, *target, name) {
		return true, nil
	}
	return r.resolveCatalogImportedTypeReference(ctx, edge, *target, name)
}

// resolveCatalogImportedTypeReference materializes an exact external type without loading package bodies.
func (r *Resolver) resolveCatalogImportedTypeReference(ctx *ResolverContext, edge *basetypes.Edge, target basetypes.ToNode, name string) (bool, error) {
	if r == nil || r.graph == nil || ctx == nil || edge == nil || target.PkgName == "" || name == "" {
		return false, nil
	}
	language := target.Language
	if language == "" {
		language = languageHint(edge, r.callerNode(ctx, edge))
	}
	moduleClass := basetypes.ModuleUnknown
	if _, ok := stdlib.LookupType(language, target.PkgName, name); ok {
		moduleClass = basetypes.ModuleStandardLibrary
	} else if _, ok := externalapi.LookupType(language, target.PkgName, name); ok {
		moduleClass = basetypes.ModuleDependency
	}
	if moduleClass == basetypes.ModuleUnknown || edge.ResolutionEvidence&basetypes.EvidenceExplicitImport == 0 {
		return false, nil
	}
	toNode := basetypes.ToNode{
		NodeKind: basetypes.KindType, Name: name, PkgName: target.PkgName,
		Language: language, ScopeID: target.ScopeID, IsResolved: true,
	}
	persisted, err := graph_store.MaterializeExternalNode(toNode)
	if err != nil {
		return false, err
	}
	fallback := r.callerNode(ctx, edge)
	registry, _ := r.graph.(graph_store.ScopeRegistry)
	if err := graph_store.PopulateNodeScopeContext(ctx.context, registry, persisted, fallback); err != nil {
		return false, err
	}
	persisted.ModuleClass = moduleClass
	if moduleClass == basetypes.ModuleStandardLibrary {
		persisted.SystemLayer = basetypes.SystemLayerStdlib
	}
	persisted.ResolutionState = basetypes.ResolutionExternal
	persisted.DeclarationOrigin = basetypes.DeclarationSynthetic
	persisted.InitNodeID()
	if err := ensureResolverNode(ctx, r.graph, persisted); err != nil {
		return false, err
	}
	return applyResolvedDecision(ctx, edge, persisted,
		basetypes.EvidenceExplicitImport|basetypes.EvidenceSystemCatalog,
		basetypes.OriginASTResolved, basetypes.ResolverReasonImportAlias), nil
}

// resolveExactImportedTypeReference reuses a unique type from an authoritative file import.
func resolveExactImportedTypeReference(ctx *ResolverContext, edge *basetypes.Edge, target basetypes.ToNode, name string) bool {
	if ctx == nil || edge == nil || target.PkgName == "" || name == "" || (!hasExactImportEvidence(edge) && !strings.Contains(target.PkgName, "/")) {
		return false
	}
	candidate := uniqueTypeCandidate(callresolution.FilterTypeNodes(ctx.nodesByName[name]), func(node *basetypes.Node) bool {
		return node != nil && node.PkgName == target.PkgName && (target.Language == "" || node.Language == "" || node.Language == target.Language)
	})
	if candidate == nil {
		return false
	}
	changed := applyResolvedDecision(ctx, edge, candidate, basetypes.EvidenceExplicitImport|basetypes.EvidenceModuleBinding, basetypes.OriginASTResolved, basetypes.ResolverReasonImportAlias)
	if changed && candidate.ResolutionState == basetypes.ResolutionExternal {
		edge.ResolutionState = basetypes.ResolutionExternal
		edge.TargetModuleClass = candidate.ModuleClass
	}
	return changed
}

// TypedAs returns bounded receiver type evidence and applies its import path.
func (facts *receiverVariableFacts) TypedAs() string {
	local := facts.receiverLocal()
	if local == nil {
		return ""
	}
	typeName := facts.resolver.receiverDeclaredNodeType(facts.ctx, local)
	if typeName == "" {
		return ""
	}
	if facts.edge.Meta == nil {
		facts.edge.Meta = make(map[string]any)
	}
	facts.edge.Meta[basetypes.MetaReceiverType] = typeName
	facts.edge.Meta[basetypes.MetaReceiverEvidence] = basetypes.ReceiverEvidenceTyped
	if importPath := facts.resolver.inferReceiverImportPath(facts.ctx, facts.edge, typeName, facts.methodName); importPath != "" {
		markResolvedImportPath(facts.edge, importPath)
	}
	return typeName
}

// ValueFlow supplies propagated type evidence after direct types and constructors.
func (facts *receiverVariableFacts) ValueFlow() string {
	local := facts.receiverLocal()
	if local == nil {
		return ""
	}
	// Exact receiver facts, including a call's catalog return type, must be
	// checked before broad value-flow candidates can contribute a type.
	typeName := facts.resolver.receiverNodeType(facts.ctx, local, map[string]bool{})
	truncated := false
	if typeName == "" {
		typeName, truncated = facts.resolver.localReceiverFlowType(facts.ctx, local.ID)
	}
	if truncated {
		if facts.edge.Meta == nil {
			facts.edge.Meta = make(map[string]any)
		}
		facts.edge.Meta[basetypes.MetaTypeDecisionReason] = string(basetypes.TypeDecisionValueFlowLimit)
		return ""
	}
	if typeName != "" {
		if facts.edge.Meta == nil {
			facts.edge.Meta = make(map[string]any)
		}
		facts.edge.Meta[basetypes.MetaReceiverType] = typeName
		facts.edge.Meta[basetypes.MetaReceiverEvidence] = basetypes.ReceiverEvidenceTyped
	}
	if importPath := facts.resolver.inferReceiverImportPath(facts.ctx, facts.edge, typeName, facts.methodName); importPath != "" {
		markResolvedImportPath(facts.edge, importPath)
	}
	return typeName
}

func importBindingRequiresExplicitName(binding graph_store.ImportBinding) bool {
	return importresolve.RequiresExplicitName(binding)
}

// addImportAlias records the mapping from file-level import aliases to original symbol names.
func (ctx *ResolverContext) addImportAlias(edge *basetypes.Edge) {
	if edge == nil || edge.SourceFile == "" {
		return
	}
	key := ctx.importBindingFileKeyForEdge(edge)
	if _, persisted := ctx.persistedImportFiles[key]; !persisted {
		return
	}
	ctx.attachPersistedImportTarget(edge)
}
func exactReExportBindingTargetFile(ctx *ResolverContext, binding graph_store.ImportBinding) *basetypes.Node {
	if ctx == nil {
		return nil
	}
	if owner := ctx.fileOwnerForUnit(binding.TargetUnitID); owner != nil {
		return owner
	}
	importPath := strings.TrimSpace(binding.ImportPath)
	if importPath == "" || !strings.HasPrefix(importPath, ".") {
		return nil
	}
	base := canonicalGraphPath(path.Join(path.Dir(canonicalGraphPath(binding.FilePath)), importPath))
	paths := []string{base}
	for _, extension := range []string{".ts", ".tsx", ".js", ".jsx", ".mjs", ".cjs"} {
		paths = append(paths, base+extension, path.Join(base, "index"+extension))
	}
	var matched *basetypes.Node
	for _, candidatePath := range paths {
		candidate := ctx.fileByPath[canonicalGraphPath(candidatePath)]
		if candidate == nil {
			continue
		}
		if matched != nil && matched.ID != candidate.ID {
			return nil
		}
		matched = candidate
	}
	return matched
}

// applyImportBinding replaces a local import identifier with its persisted module path.
func (r *Resolver) applyImportBinding(ctx *ResolverContext, edge *basetypes.Edge, target *basetypes.ToNode) error {
	if r == nil || edge == nil || target == nil {
		return nil
	}
	aliases := importBindingAliases(edge, target)
	if len(aliases) == 0 {
		return nil
	}
	for _, alias := range aliases {
		if imported, ok := ctx.importedSymbolForEdge(edge, alias); ok && imported.importPath != "" {
			applyBoundReceiverImport(edge, target, alias, imported)
			return nil
		}
	}
	caller := r.callerNode(ctx, edge)
	if caller == nil || caller.FilePath == "" {
		return nil
	}
	if caller.ScopeID == "" {
		return nil
	}
	bindings := ctx.bindingsByFile[importBindingFileKey{scopeID: caller.ScopeID, filePath: canonicalGraphPath(caller.FilePath)}]
	for _, binding := range bindings {
		if containsString(aliases, binding.LocalName) && binding.ImportPath != "" {
			applyBoundReceiverImport(edge, target, binding.LocalName, importedSymbolFromBinding(binding))
			return nil
		}
	}
	return nil
}

func applyBoundReceiverImport(edge *basetypes.Edge, target *basetypes.ToNode, alias string, imported importedSymbol) {
	target.PkgName = imported.importPath
	markResolvedImportPath(edge, imported.importPath)
	// A named import can point to either a module or a qualified declaration.
	// Only the latter can replace the receiver type with the import path.
	if imported.bindingKind == basetypes.ImportBindingKindNamed && imported.name != "" &&
		simpleTypeName(lastPathComp(imported.importPath)) != imported.name {
		return
	}
	applyReceiverImportBinding(edge, alias, imported.importPath)
}

func (r *Resolver) resolveReceiverCall(ctx *ResolverContext, request resolution.Request, methodName string) (bool, error) {
	e := request.Edge
	if imported, ok := rustImportedNamespace(ctx, e, request.Target); ok {
		target := request.Target
		target.TypeName, target.Method, target.PkgName = "", "", imported.importPath
		e.ResolutionEvidence |= basetypes.EvidenceExplicitImport
		if resolved, err := r.resolveCatalogImportedCallable(ctx, e, target, imported); resolved || err != nil {
			return resolved, err
		}
	}
	if candidate := rustModuleFunction(ctx, e, methodName); candidate != nil {
		return applyResolvedDecision(ctx, e, candidate, basetypes.EvidenceLexicalScope|basetypes.EvidenceModuleBinding, basetypes.OriginASTResolved, basetypes.ResolverReasonResolvedTarget), nil
	}
	if e != nil && e.Meta != nil && e.Meta[basetypes.MetaReceiverMayVary] == true {
		return false, nil
	}
	if dynamicdispatch.IsEdge(e) {
		return false, nil
	}
	if exactImportPath(e) == "" {
		defer r.retainDeclaredReceiverImport(ctx, e)
	}
	receiverType := request.Receiver.TypeName
	exactReceiverType := false
	if receiverTypeIsInterface(ctx, e) {
		interfaceMethod := interfaceReceiverCandidate(ctx, e, methodName)
		if inferred := inferConcreteInterfaceReceiverType(ctx, e); inferred != "" {
			ctx.supersedeInterfaceCallAtSite(interfaceMethod, e)
			receiverType = inferred
			exactReceiverType = true
			if e.Meta == nil {
				e.Meta = make(map[string]any)
			}
			e.Meta[basetypes.MetaReceiverType] = inferred
			e.Meta[basetypes.MetaReceiverEvidence] = basetypes.ReceiverEvidenceTyped
		}
	}
	if !exactReceiverType {
		if inferred := r.inferReceiverPathType(ctx, e); inferred != "" {
			// Return and field facts retain package identity when the parser's receiver type is only a short name.
			receiverType = inferred
			exactReceiverType = true
		} else if receiverEvidenceSource(e) != basetypes.ReceiverEvidenceExplicit {
			if inferred := r.receiverCallValueType(ctx, e); inferred != "" {
				receiverType = inferred
				exactReceiverType = true
				if e.Meta == nil {
					e.Meta = make(map[string]any)
				}
				// Keep later candidate checks bound to the same exact receiver value.
				e.Meta[basetypes.MetaReceiverType] = inferred
				e.Meta[basetypes.MetaReceiverEvidence] = basetypes.ReceiverEvidenceTyped
			} else if receiverEvidenceSource(e) == basetypes.ReceiverEvidenceNone && len(splitReceiverPath(e.Meta[basetypes.MetaReceiverPath])) == 1 {
				if inferred := r.inferReceiverVariableType(ctx, e, methodName); inferred != "" {
					receiverType = inferred
				}
			}
		}
	}
	if !exactReceiverType && receiverEvidenceSource(e) != basetypes.ReceiverEvidenceExplicit {
		// A proved field-factory binding is stronger than a parser's guessed
		// carrier type (for example Task instead of an awaited HttpContent field).
		if inferred := r.inferFieldFactoryReceiverType(ctx, e, methodName); inferred != "" {
			receiverType = inferred
			if e.Meta == nil {
				e.Meta = make(map[string]any)
			}
			e.Meta[basetypes.MetaReceiverType] = inferred
			e.Meta[basetypes.MetaReceiverEvidence] = basetypes.ReceiverEvidenceTyped
		}
	}
	if packagePath, qualifiedType := splitReceiverType(strings.TrimLeft(strings.TrimSpace(receiverType), "*")); packagePath != "" {
		if _, ok := lookupReceiverAPIByPath(edgeLanguage(e), packagePath, qualifiedType, methodName); ok {
			// A declared field type carries its canonical package even when the caller imports only the owning package.
			markResolvedImportPath(e, packagePath)
			receiverType = qualifiedType
		}
	}
	if receiverType != "" && receiverTypeIsInterface(ctx, e) {
		interfaceMethod := interfaceReceiverCandidate(ctx, e, methodName)
		if inferred := inferConcreteInterfaceReceiverType(ctx, e); inferred != "" {
			ctx.supersedeInterfaceCallAtSite(interfaceMethod, e)
			receiverType = inferred
			if e.Meta == nil {
				e.Meta = make(map[string]any)
			}
			e.Meta[basetypes.MetaReceiverType] = inferred
			e.Meta[basetypes.MetaReceiverEvidence] = basetypes.ReceiverEvidenceTyped
		} else if candidate := interfaceReceiverCandidate(ctx, e, methodName); candidate != nil {
			applyResolvedDecision(ctx, e, candidate, basetypes.EvidenceReceiverType|basetypes.EvidenceTypeInference, basetypes.OriginASTResolved, basetypes.ResolverReasonInterfaceReceiver)
			return e.To == candidate.ID && e.ResolutionState == basetypes.ResolutionResolved, nil
		}
	}
	mode := receiverConstraintModeFor(ctx, e)
	if receiverType != "" && mode != receiverConstraintHard {
		if spec, ok := lookupReceiverAPIInScope(ctx, e, receiverType, methodName); ok && spec.moduleClass == basetypes.ModuleStandardLibrary {
			return r.resolveExternalMethod(ctx, e, spec)
		}
	}
	if receiverType != "" && mode != receiverConstraintHard {
		return false, nil
	}
	if receiverType == "" {
		receiverType = r.inferReceiverPathType(ctx, e)
	}
	if receiverType == "" {
		receiverType = r.inferReceiverVariableType(ctx, e, methodName)
	}
	if receiverType == "" || methodName == "" {
		return false, nil
	}
	if importPath := r.inferReceiverImportPath(ctx, e, receiverType, methodName); importPath != "" {
		markResolvedImportPath(e, importPath)
	}
	// An import-qualified concrete receiver cannot bind a source homonym or a different catalog package.
	if spec, ok := lookupReceiverAPIInScope(ctx, e, receiverType, methodName); ok && spec.moduleClass == basetypes.ModuleDependency {
		return r.resolveExternalMethod(ctx, e, spec)
	}
	// Concrete catalog receivers keep their authoritative precedence; wildcard
	// extensions are considered only after actual receiver members.
	if !receiverHasVisibleSourceType(ctx, e, receiverType) && !builtin.LookupKind(edgeLanguage(e), "*."+methodName, basetypes.KindMethod) {
		if spec, ok := builtinMethod(receiverType, methodName, e); ok {
			return r.resolveBuiltinMethod(ctx, e, receiverType, methodName, spec)
		}
	}
	if spec, ok := lookupReceiverAPIInScope(ctx, e, receiverType, methodName); ok && spec.moduleClass == basetypes.ModuleStandardLibrary {
		return r.resolveExternalMethod(ctx, e, spec)
	}
	candidates := filterCallCandidates(ctx, e, ctx.nodesByName[methodName], languageHint(e, r.callerNode(ctx, e)))
	if candidate, origin := receiverCandidateDecision(ctx, candidates, receiverType, e); candidate != nil {
		applyResolvedDecision(ctx, e, candidate, basetypes.EvidenceReceiverType, origin, basetypes.ResolverReasonTypedReceiver)
		return e.To == candidate.ID && e.ResolutionState == basetypes.ResolutionResolved, nil
	}
	// Real members take precedence over catalog wildcard extension methods.
	if spec, ok := builtinMethod(receiverType, methodName, e); ok && !receiverHasVisibleSourceType(ctx, e, receiverType) {
		return r.resolveBuiltinMethod(ctx, e, receiverType, methodName, spec)
	}
	if spec, ok := lookupReceiverAPIInScope(ctx, e, receiverType, methodName); ok {
		return r.resolveExternalMethod(ctx, e, spec)
	}
	return false, nil
}

// receiverCallValueType reads only the single parser-bound receiver value's
// exact declared or catalog return type. Candidate content flow is considered later.
func (r *Resolver) receiverCallValueType(ctx *ResolverContext, edge *basetypes.Edge) string {
	if r == nil || ctx == nil || edge == nil || len(basetypes.CallReceiverValues(edge.Meta)) != 1 {
		return ""
	}
	if edgeLanguage(edge) == basetypes.LanguageRust {
		return r.rustCatalogReceiverValueType(ctx, edge)
	}
	local := r.receiverLocalNode(ctx, edge, edgeReceiverName(edge))
	if local == nil {
		return ""
	}
	return r.receiverNodeType(ctx, local, map[string]bool{})
}

// rustCatalogReceiverValueType projects an exact catalog call result bound to a lexical receiver.
func (r *Resolver) rustCatalogReceiverValueType(ctx *ResolverContext, edge *basetypes.Edge) string {
	receiver := edgeReceiverName(edge)
	if receiver == "" || edge.Meta[basetypes.MetaLexicalState] != basetypes.LexicalBound {
		return ""
	}
	local := r.receiverLocalNode(ctx, edge, receiver)
	if local == nil || basetypes.CallReceiverValues(edge.Meta)[0] != local.ID {
		return ""
	}
	current, _ := edge.Meta[basetypes.MetaReceiverType].(string)
	if pkg, _ := splitReceiverType(current); pkg != "" {
		return ""
	}
	selected := ""
	for _, incoming := range ctx.inEdgesByNode[local.ID] {
		if incoming == nil || !priorOwnedCallResult(incoming, edge) {
			continue
		}
		source := receiverCurrentReturnSource(ctx, incoming)
		typeName, exact := receiverCatalogReturnType(ctx, source, incoming)
		if !exact || typeName == "" || current != "" && simpleTypeName(current) != simpleTypeName(typeName) {
			continue
		}
		if selected != "" && selected != typeName {
			return ""
		}
		selected = typeName
	}
	return selected
}

// retainDeclaredReceiverImport keeps an imported annotation visible on an unresolved call.
func (r *Resolver) retainDeclaredReceiverImport(ctx *ResolverContext, edge *basetypes.Edge) {
	if !edge.HasUnresolvedTarget() || exactImportPath(edge) != "" {
		return
	}
	receiver := edgeReceiverName(edge)
	local := r.receiverLocalNode(ctx, edge, receiver)
	if local == nil && len(basetypes.CallReceiverValues(edge.Meta)) == 0 {
		local = callableParameterNode(ctx, edge, receiver)
	}
	key := ctx.importBindingFileKeyForEdge(edge)
	if local == nil || local.ScopeID != key.scopeID || canonicalGraphPath(local.FilePath) != key.filePath ||
		local.Meta[basetypes.MetaTypeAnnotationState] != string(basetypes.TypeAnnotationExplicit) {
		return
	}
	lookup := *edge
	lookup.Meta = nil
	selected := lexicalLookup(ctx, &lookup, receiver)
	if selected.State != basetypes.LexicalBound || selected.Dynamic || selected.Deferred ||
		!containsDeclaration(local, []basetypes.LexicalPosition{selected.Binding.Declaration}) {
		return
	}
	importPath, typeName := splitReceiverType(r.receiverDeclaredNodeType(ctx, local))
	if importPath == "" || typeName == "" {
		return
	}
	for _, binding := range ctx.bindingsByFile[key] {
		if binding.ImportPath == importPath {
			markResolvedImportPath(edge, importPath)
			edge.Meta[basetypes.MetaReceiverType] = typeName
			return
		}
	}
}

// promotedMethodDepth returns the shortest valid Go embedding path.
func (ctx *ResolverContext) promotedMethodDepth(edge *basetypes.Edge, receiverType string, candidate *basetypes.Node) (int, bool) {
	owner := methodOwnerTypeNode(ctx, candidate)
	if owner == nil {
		return 0, false
	}
	rawReceiver := receiverType
	if edge != nil && edge.Meta != nil {
		if value, ok := edge.Meta[basetypes.MetaReceiverType].(string); ok && value != "" {
			rawReceiver = value
		}
	}
	root := methodSetTypeNode(ctx, edge, rawReceiver, ctx.nodeByID[edge.From])
	if root == nil {
		return 0, false
	}
	rootPointer := typeRefIsPointer(rawReceiver)
	type queueItem struct {
		typeID  string
		pointer bool
		depth   int
	}
	queue := []queueItem{{typeID: root.ID, pointer: rootPointer}}
	seen := map[string]bool{methodSetVisitKey(root.ID, rootPointer): true}
	for len(queue) > 0 {
		current := queue[0]
		queue = queue[1:]
		for _, relation := range ctx.methodSetParents[current.typeID] {
			pointer := current.pointer || relation.pointer
			depth := current.depth + 1
			if relation.targetID == owner.ID && methodReceiverAllowed(candidate, pointer) {
				return depth, true
			}
			key := methodSetVisitKey(relation.targetID, pointer)
			if seen[key] {
				continue
			}
			seen[key] = true
			queue = append(queue, queueItem{typeID: relation.targetID, pointer: pointer, depth: depth})
		}
	}
	return 0, false
}

// resolveImportedSymbol resolves an alias symbol by the import edge's exact target file or structured import path.
func (r *Resolver) resolveImportedSymbol(ctx *ResolverContext, edge *basetypes.Edge, imported importedSymbol) bool {
	targetFile := ctx.nodeByID[imported.targetFileID]
	unitCandidates := ctx.nodesByUnitAndName[imported.targetUnitID+"\x00"+imported.name]
	candidates := ctx.nodesByName[imported.name]
	typeReference := isTypeReferenceEdge(edge.Kind)
	if typeReference {
		unitCandidates = callresolution.FilterTypeNodes(unitCandidates)
		candidates = callresolution.FilterTypeNodes(candidates)
	} else {
		language := languageHint(edge, r.callerNode(ctx, edge))
		unitCandidates = filterCandidatesByEdgeTargetKind(edge, filterCallCandidates(ctx, edge, unitCandidates, language))
		candidates = filterCandidatesByEdgeTargetKind(edge, filterCallCandidates(ctx, edge, candidates, language))
	}
	if candidate := uniqueImportedValueDeclaration(edge, imported, unitCandidates); candidate != nil {
		return resolveAliasCandidate(ctx, edge, candidate)
	}
	candidate := callresolution.ResolveScopedImport(callresolution.ScopedImportRequest{
		UnitCandidates: unitCandidates, FileCandidates: candidatesInFile(candidates, targetFile),
	})
	if candidate != nil {
		return resolveAliasCandidate(ctx, edge, candidate)
	}
	if basetypes.IsExternalModuleClass(imported.moduleClass) || imported.importPath == "" {
		return false
	}
	if r.resolveReExportedSymbol(ctx, newResolutionRequest(ctx, edge), imported) {
		return true
	}
	if !typeReference {
		annotateCandidateEvidence(ctx, edge, candidates, basetypes.CandidateMatchImportPathOrBasename, basetypes.ResolverReasonImportAliasWeakPath, imported.importPath, imported.name)
	}
	return false
}

// candidatesInFile returns candidates whose canonical file matches the import target.
func candidatesInFile(candidates []*basetypes.Node, targetFile *basetypes.Node) []*basetypes.Node {
	if targetFile == nil || targetFile.FilePath == "" {
		return nil
	}
	result := make([]*basetypes.Node, 0, len(candidates))
	for _, candidate := range candidates {
		if candidate != nil && canonicalGraphPath(candidate.FilePath) == canonicalGraphPath(targetFile.FilePath) {
			result = append(result, candidate)
		}
	}
	return result
}

func (r *Resolver) resolveSyntheticUnresolved(ctx *ResolverContext, e *basetypes.Edge, tn basetypes.ToNode, targetName string) bool {
	if !syntheticEligibleEdge(e.Kind) || targetName == "" {
		return false
	}
	if ctx == nil {
		return false
	}
	language := tn.Language
	if language == "" {
		if caller := ctx.nodeByID[e.From]; caller != nil {
			language = caller.Language
		}
	}
	inheritSyntheticContext(ctx, e, &tn, &language)
	nodeKind := syntheticNodeKind(e.Kind, tn.NodeKind)
	toNode := basetypes.ToNode{
		NodeKind:   nodeKind,
		Name:       targetName,
		TypeName:   tn.TypeName,
		Method:     tn.Method,
		PkgName:    tn.PkgName,
		ScopeID:    tn.ScopeID,
		Language:   language,
		ArgCount:   tn.ArgCount,
		IsResolved: false,
	}
	newTo := toNode.ToNodeID()
	queueResolverUnresolvedTarget(ctx, e, toNode)
	if e.To != newTo {
		return false
	}
	e.ResolutionState = basetypes.ResolutionUnresolved
	e.Origin = syntheticOrigin(e.Kind)
	markSyntheticEdge(e, syntheticResolverReason(e.Kind))
	annotateSyntheticCandidates(ctx, e, targetName, nodeKind)
	return true
}

type resolvedCallsiteKey struct {
	from       string
	to         string
	kind       basetypes.EdgeKind
	file       string
	line       int
	col        int
	occurrence string
	argCount   string
}
