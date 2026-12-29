// Callable candidate filtering and receiver-type inference.
package calltarget

import (
	"fmt"
	"strings"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/resolver/argumentcompat"
	"github.com/winezer0/codeindex/resolver/callablepolicy"
	"github.com/winezer0/codeindex/resolver/callresolution"
	"github.com/winezer0/codeindex/resolver/candidatepipeline"
	"github.com/winezer0/codeindex/resolver/resolution"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/langmeta/builtin"
	"github.com/winezer0/parser/langmeta/callshape"
	"github.com/winezer0/parser/langmeta/externalapi"
	"github.com/winezer0/parser/langmeta/stdlib"
)

// lookupBuiltinKind preserves the unresolved target's syntax context for multi-kind names.
func lookupBuiltinKind(language, name string, targetKind basetypes.NodeKind) (basetypes.NodeKind, bool) {
	if basetypes.ValidNodeKind(targetKind) {
		return targetKind, builtin.LookupKind(language, name, targetKind)
	}
	return builtin.LookupUnique(language, name)
}

func lookupFactoryAPI(language, packagePath, name string) (resolverFactorySpec, bool) {
	if language == "" || packagePath == "" || name == "" {
		return resolverFactorySpec{}, false
	}
	if factory, ok := stdlib.LookupFactoryReturn(language, packagePath, name); ok {
		return resolverFactorySpec{
			signatures:       factory.Signatures,
			resultProjection: factoryResultProjection(factory.ContentModel),
			language:         factory.Language, packagePath: factory.PackagePath,
			name: factory.Name, returnTypes: append([]string(nil), factory.ReturnTypes...), awaitedReturnType: factory.AwaitedReturnType, returnPackage: factory.ReturnPackage,
			argCount: factory.ArgCount, moduleClass: basetypes.ModuleStandardLibrary,
			origin: basetypes.OriginASTResolved,
		}, true
	}
	if factory, ok := externalapi.LookupFactoryReturn(language, packagePath, name); ok {
		return resolverFactorySpec{
			resultProjection: factoryResultProjection(factory.ContentModel),
			language:         factory.Language, packagePath: factory.PackagePath,
			name: factory.Name, returnTypes: append([]string(nil), factory.ReturnTypes...), awaitedReturnType: factory.AwaitedReturnType, returnPackage: factory.ReturnPackage,
			argCount: factory.ArgCount, moduleClass: basetypes.ModuleDependency,
			origin: basetypes.OriginASTInferred,
		}, true
	}
	return resolverFactorySpec{}, false
}

// filterCallCandidates filters callable candidates by intersecting call and declaration arity ranges.
func filterCallCandidates(ctx *ResolverContext, e *basetypes.Edge, candidates []*basetypes.Node, lang string) []*basetypes.Node {
	callArity, ok := callArity(e)
	if e == nil || e.Kind != basetypes.EdgeCalls || len(candidates) == 0 {
		return candidates
	}
	if lang == basetypes.LanguageCpp {
		candidates = cppCallableCandidates(ctx, e, candidates)
		candidates = cppVisibleCallCandidates(ctx, e, candidates)
		if len(candidates) == 0 {
			return applyCallableCandidateEvaluation(e, candidatepipeline.Evaluation{})
		}
	}
	cacheKey := callCandidateCacheKey(ctx, e, candidates, lang, callArity, ok)
	if ctx != nil && ctx.callCandidateCache != nil {
		if cached, exists := ctx.callCandidateCache[cacheKey]; exists {
			return applyCallableCandidateEvaluation(e, cached.Clone())
		}
	}
	result := candidatepipeline.Filter(candidatepipeline.Input{
		Edge:       e,
		Candidates: candidates, CallArity: callArity, HasCallArity: ok,
		ArgumentTypes: argumentcompat.EdgeTypes(e),
		IsCallable:    func(candidate *basetypes.Node) bool { return isCallableCandidate(candidate) },
		PolicyDecision: func(candidate *basetypes.Node) callablepolicy.Decision {
			// Catalog nodes have no source-container access boundary.
			if isBuiltinNode(candidate) {
				return callablepolicy.Decision{Compatibility: callablepolicy.Compatible}
			}
			if !lexicalCandidateVisible(ctx, e, candidate) {
				return callablepolicy.Decision{Compatibility: callablepolicy.Rejected}
			}
			if !csharpExtensionReceiverCompatible(ctx, e, candidate) {
				return callablepolicy.Decision{Compatibility: callablepolicy.Rejected, Reason: basetypes.CandidateExclusionReceiverTypeConflict}
			}
			return callablePolicyDecision(ctx, e, candidate, lang)
		},
		DeclarationArity: func(candidate *basetypes.Node) (basetypes.ArityRange, bool) {
			if lang == basetypes.LanguageCpp {
				return cppCandidateArity(ctx, e, candidate)
			}
			arity, known := csharpCandidateArity(ctx, e, candidate)
			return receiverInvocationArity(e, candidate, arity), known
		},
		DeclarationTypes: func(candidate *basetypes.Node) []string {
			return csharpCandidateTypes(ctx, e, candidate, argumentcompat.NodeTypes(candidate))
		},
	})
	// Preserve rejected catalog diagnostics without admitting builtins as source candidates.
	source := make([]*basetypes.Node, 0, len(result.Retained))
	for _, candidate := range result.Retained {
		if !isBuiltinNode(candidate) {
			source = append(source, candidate)
		}
	}
	result.Retained = source
	result.Total = len(source)
	if ctx != nil && ctx.callCandidateCache != nil {
		ctx.callCandidateCache[cacheKey] = result.Clone()
	}
	return applyCallableCandidateEvaluation(e, result)
}

func callCandidateCacheKey(ctx *ResolverContext, edge *basetypes.Edge, candidates []*basetypes.Node, language string, arity basetypes.ArityRange, hasArity bool) string {
	target := basetypes.ToNodeFromID(edge.To)
	parts := []string{
		basetypes.UnresolvedSymbolKey(target), edge.From, edge.SourceFile, language, fmt.Sprintf("%d:%d", edge.Line, edge.SourceCol),
		edgeReceiverType(edge), fmt.Sprintf("%t:%d:%d", hasArity, arity.Min, arity.Max),
	}
	mode, _ := edge.Meta[basetypes.MetaCallReceiverMode].(string)
	parts = append(parts, mode)
	parts = append(parts, argumentcompat.EdgeTypes(edge)...)
	for _, candidate := range candidates {
		if candidate != nil {
			parts = append(parts, candidate.ID, callablePolicyCacheKey(ctx, edge, candidate, language))
		}
	}
	return strings.Join(parts, "\x00")
}

// annotateRelationCandidateEvidence preserves non-call candidates after shared endpoint identity checks.
func annotateRelationCandidateEvidence(ctx *ResolverContext, edge *basetypes.Edge, candidates []*basetypes.Node, support basetypes.CandidateSupport) bool {
	inputs := make([]resolution.Candidate, 0, len(candidates))
	evidence := support.ResolutionEvidence
	for _, candidate := range candidates {
		inputs = append(inputs, resolution.Candidate{Node: candidate, Supports: []basetypes.CandidateSupport{support}})
	}
	inputs, exclusions := constrainCallCandidates(ctx, edge, inputs)
	decision := resolution.DiscoveryDecision(inputs, basetypes.DefaultPersistedCandidateLimit, evidence, edge.Origin, basetypes.ResolverReasonAmbiguousFallback)
	decision.Exclusions = exclusions
	decision.Source = support.Reason
	return decision.Apply(edge).Changed
}

// importBindingAliases returns only parser-proven local aliases for a target or qualified receiver.
func importBindingAliases(edge *basetypes.Edge, target *basetypes.ToNode) []string {
	if edge == nil || target == nil {
		return nil
	}
	var aliases []string
	if edge.Meta != nil {
		if value, exists := edge.Meta[basetypes.MetaImportLocalName]; exists {
			localName, _ := value.(string)
			if localName == "" {
				return nil
			}
			return []string{localName}
		}
	}
	add := func(value string) {
		value = strings.TrimSpace(value)
		if value == "" || value == "*" || strings.Contains(value, "/") || containsString(aliases, value) {
			return
		}
		aliases = append(aliases, value)
	}
	add(target.PkgName)
	if edge.Meta != nil {
		if receiverType, ok := edge.Meta[basetypes.MetaReceiverType].(string); ok {
			add(qualifiedReceiverPackage(receiverType))
			add(simpleTypeName(receiverType))
		}
	}
	return aliases
}

// resolveUnmatchedImportedSymbol preserves the authoritative import alias to avoid falling back to a local same-name symbol.
func (r *Resolver) resolveUnmatchedImportedSymbol(ctx *ResolverContext, edge *basetypes.Edge, target basetypes.ToNode, imported importedSymbol) bool {
	if edgeLanguage(edge) == basetypes.LanguageKotlin && target.NodeKind == basetypes.KindMethod && target.Name != "" && target.Name != imported.name {
		if edge.Meta == nil {
			edge.Meta = map[string]any{}
		}
		edge.Meta[basetypes.MetaImportLocalName] = target.Name
	}
	target.Name = imported.name
	if target.Method != "" {
		target.Method = imported.name
	}
	if imported.importPath != "" {
		target.PkgName = imported.importPath
	}
	if handled, resolved := r.resolveImportedUnitCandidate(ctx, edge, imported); handled {
		return resolved
	}
	if basetypes.IsExternalModuleClass(imported.moduleClass) {
		target.IsResolved = false
		target.ID = ""
		queueResolverRetarget(ctx, edge, target.ToNodeID())
		edge.TargetModuleClass = imported.moduleClass
		edge.ResolutionState = basetypes.ResolutionExternal
		edge.Origin = basetypes.OriginASTInferred
		candidates := filterCallCandidates(ctx, edge, ctx.nodesByName[imported.name], languageHint(edge, r.callerNode(ctx, edge)))
		annotateCandidateEvidence(ctx, edge, candidates, basetypes.CandidateMatchImportPath, basetypes.ResolverReasonImportedExternalUnresolved, imported.importPath, imported.name)
		return true
	}
	return r.resolveSyntheticUnresolved(ctx, edge, target, imported.name)
}

// returnsToCallee resolves a return binding source through its same-site call edge when needed.
func (r *Resolver) returnsToCallee(ctx *ResolverContext, binding *basetypes.Edge) *basetypes.Node {
	if binding == nil || ctx == nil {
		return nil
	}
	if node := ctx.nodeByID[binding.From]; node != nil {
		return node
	}
	for _, call := range ctx.callsiteCalls(binding) {
		if node := ctx.nodeByID[call.To]; node != nil {
			return node
		}
		target := basetypes.ToNodeFromID(call.To)
		if target.PkgName != "" && target.Name != "" && target.Language != "" {
			return &basetypes.Node{
				Name: target.Name, PkgName: target.PkgName,
				Language: target.Language, Kind: target.NodeKind, ArgCount: target.ArgCount,
			}
		}
	}
	return nil
}
func (ctx *ResolverContext) buildTypeRelationIndex(g graph_store.ContextSnapshotReader) error {
	edges, err := graph_store.ReadAllEdgesStrict(ctx.context, g)
	if err != nil {
		return err
	}
	for _, edge := range edges {
		if edge == nil || !isTypeRelationEdge(edge.Kind) {
			continue
		}
		childNode := ctx.nodeByID[edge.From]
		child := typeNameFromNode(childNode)
		parent := typeNameFromEdgeTarget(ctx, edge.To)
		if child == "" || parent == "" {
			continue
		}
		ctx.addTypeParent(child, parent)
		if parentNode := relationTargetNode(ctx, edge, parent, childNode); parentNode != nil {
			ctx.addScopedTypeParent(childNode, parentNode)
		}
	}
	return nil
}
func methodSetTypeNode(ctx *ResolverContext, edge *basetypes.Edge, rawName string, namespace *basetypes.Node) *basetypes.Node {
	rawName = strings.TrimLeft(strings.TrimSpace(rawName), "*")
	name := simpleTypeName(rawName)
	if name == "" {
		return nil
	}
	candidates := callresolution.FilterTypeNodes(ctx.nodesByName[name])
	if candidate := uniqueCandidateIDTypeNode(ctx, edge, candidates); candidate != nil {
		return candidate
	}
	if qualifier := qualifiedReceiverPackage(rawName); qualifier != "" {
		if namespace != nil && qualifier == namespace.PkgName {
			return uniqueMethodSetTypeNode(candidates, func(candidate *basetypes.Node) bool {
				return callresolution.SameMethodSetNamespace(namespace, candidate)
			})
		}
		imported, ok := ctx.importedSymbolForEdge(edge, qualifier)
		if !ok {
			return nil
		}
		return importedMethodSetTypeNode(ctx, candidates, imported)
	}
	return uniqueMethodSetTypeNode(candidates, func(candidate *basetypes.Node) bool {
		return callresolution.SameMethodSetNamespace(namespace, candidate)
	})
}

// resolveArgOfByCallsite aligns argument ownership edges to the resolved calls target at the same callsite.
func (r *Resolver) resolveArgOfByCallsite(ctx *ResolverContext, e *basetypes.Edge, targetName string) bool {
	if r == nil || ctx == nil || e == nil || targetName == "" {
		return false
	}
	selected := lexicalProjectionCall(ctx, e)
	if selected != nil && !basetypes.IsResolvedTarget(selected.To) {
		return false
	}
	if selected != nil && basetypes.ToNodeFromID(e.To).NodeKind == basetypes.KindParam {
		for _, ownership := range ctx.outEdgesByNode[e.To] {
			if ownership.Kind == basetypes.EdgeParamOf && ownership.To == selected.To {
				return false
			}
		}
	}
	if selected == nil {
		for _, call := range ctx.callsiteCalls(e) {
			if !resolvedCallTargetMatches(call, targetName) {
				continue
			}
			if selected != nil && selected.To != call.To {
				return false
			}
			selected = call
		}
	}
	if selected == nil {
		return false
	}
	if e.To == selected.To {
		return promoteEdgeResolutionFromCall(e, selected)
	}
	if !queueResolverRetarget(ctx, e, selected.To) {
		return false
	}
	copyEdgeResolution(e, selected)
	e.Origin = selected.Origin
	if !basetypes.HasCandidateEvidence(selected) {
		basetypes.ClearCandidateEvidence(e)
	}
	return true
}

// shouldPreserveResolvedExternalCall checks whether a structured external call should be preserved.
func shouldPreserveResolvedExternalCall(edge *basetypes.Edge, target basetypes.ToNode) bool {
	if edge == nil || edge.Kind != basetypes.EdgeCalls {
		return false
	}
	if !target.IsResolved || target.PkgName == "" {
		return false
	}
	if basetypes.IsExternalEdge(edge) {
		if edge.TargetModuleClass == basetypes.ModuleStandardLibrary && isCallableTarget(target) {
			return knownStdlibTarget(edge, target)
		}
		return true
	}
	if stdlib.IsStdLib(target.Language, target.PkgName) {
		return knownStdlibTarget(edge, target)
	}
	// Some parser-produced import targets omit Language; Go import paths are
	// still unambiguous enough to preserve as structured standard-library calls.
	return target.Language == "" && stdlib.IsStdLib(basetypes.LanguageGo, target.PkgName) && knownStdlibTarget(edge, target)
}
func knownStdlibTarget(edge *basetypes.Edge, target basetypes.ToNode) bool {
	if target.NodeKind != basetypes.KindFunction && target.NodeKind != basetypes.KindMethod {
		return true
	}
	if target.Name == "" && target.Method == "" {
		return false
	}
	language := target.Language
	if language == "" {
		language = basetypes.LanguageGo
	}
	if target.NodeKind == basetypes.KindMethod && target.TypeName == "" {
		return false
	}
	if target.NodeKind == basetypes.KindMethod {
		method, ok := stdlib.LookupReceiverMethod(language, target.PkgName, target.TypeName, externalTargetName(target))
		if !ok {
			return false
		}
		_, ok = stdlib.MatchMethod(method, callshape.FromEdge(edge))
		return ok
	}
	function, ok := stdlib.LookupFunction(language, target.PkgName, externalTargetName(target))
	if !ok {
		return false
	}
	_, ok = stdlib.MatchFunction(function, callshape.FromEdge(edge))
	return ok
}

// valueFlowTypeCandidate returns the unique safe candidate for the dataflow source type.
func valueFlowTypeCandidate(ctx *ResolverContext, e *basetypes.Edge, typeName string) *basetypes.Node {
	return callresolution.ResolveValueType(valueTypeFacts(ctx, e, ctx.nodesByName[typeName]))
}
func receiverEvidenceSource(e *basetypes.Edge) string {
	if e != nil && e.Meta != nil {
		if evidence, ok := e.Meta[basetypes.MetaReceiverEvidence].(string); ok {
			switch strings.TrimSpace(evidence) {
			case basetypes.ReceiverEvidenceExplicit, basetypes.ReceiverEvidenceTyped, basetypes.ReceiverEvidenceNone:
				return strings.TrimSpace(evidence)
			}
		}
	}
	return basetypes.ReceiverEvidenceNone
}

// inferReceiverVariableType infers explicit receiver type through local variable definitions in the same function.
func (r *Resolver) inferReceiverVariableType(ctx *ResolverContext, e *basetypes.Edge, methodName string) string {
	facts := &receiverVariableFacts{resolver: r, ctx: ctx, edge: e, methodName: methodName, receiver: edgeReceiverName(e)}
	result := callresolution.InferReceiverType(facts)
	return result.TypeName
}

// inferConcreteInterfaceReceiverType selects a unique concrete initializer for a local interface receiver.
func inferConcreteInterfaceReceiverType(ctx *ResolverContext, edge *basetypes.Edge) string {
	if ctx == nil || edge == nil || edge.Meta == nil || edge.Meta[basetypes.MetaReceiverMayVary] == true {
		return ""
	}
	values := basetypes.CallReceiverValues(edge.Meta)
	if receiverEvidenceSource(edge) != basetypes.ReceiverEvidenceTyped || len(values) != 1 {
		values = nil
		for _, sibling := range ctx.callsiteCalls(edge) {
			if sibling == nil || sibling.Meta == nil || sibling.Meta[basetypes.MetaReceiverMayVary] == true ||
				receiverEvidenceSource(sibling) != basetypes.ReceiverEvidenceTyped {
				continue
			}
			candidateValues := basetypes.CallReceiverValues(sibling.Meta)
			if len(candidateValues) != 1 {
				continue
			}
			if len(values) > 0 && values[0] != candidateValues[0] {
				return ""
			}
			values = candidateValues
		}
	}
	if len(values) != 1 {
		return ""
	}
	local := ctx.nodeByID[values[0]]
	if !receiverLocalInCall(local, edge) || !sameScopeTarget(ctx, local.ID, edge.From) {
		return ""
	}
	selected := ""
	for _, candidate := range ctx.outEdgesByNode[edge.From] {
		if candidate == nil || candidate.Kind != basetypes.EdgeInstantiates || candidate.Line != local.StartLine {
			continue
		}
		if local.FilePath != "" && candidate.SourceFile != "" && canonicalGraphPath(local.FilePath) != canonicalGraphPath(candidate.SourceFile) {
			continue
		}
		target := ctx.nodeByID[candidate.To]
		if target == nil {
			targetRef := basetypes.ToNodeFromID(candidate.To)
			if targetRef.NodeKind != basetypes.KindType {
				continue
			}
			candidateType := qualifiedReceiverType(targetRef.PkgName, targetRef.TypeName, targetRef.Name)
			if selected != "" && selected != candidateType {
				return ""
			}
			selected = candidateType
			continue
		}
		if target.Kind != basetypes.KindType {
			continue
		}
		candidateType := qualifiedReceiverType(target.PkgName, target.TypeName, target.Name)
		if selected != "" && selected != candidateType {
			return ""
		}
		selected = candidateType
	}
	if selected == "" || simpleTypeName(selected) == simpleTypeName(edgeReceiverType(edge)) {
		return ""
	}
	return selected
}

type receiverVariableFacts struct {
	resolver   *Resolver
	ctx        *ResolverContext
	edge       *basetypes.Edge
	methodName string
	receiver   string
	local      *basetypes.Node
	localRead  bool
}

// Constructor returns constructor assignment evidence for the receiver local.
func (facts *receiverVariableFacts) Constructor() string {
	if local := facts.receiverLocal(); local != nil {
		return facts.resolver.localConstructorType(facts.ctx, facts.edge, local)
	}
	return ""
}

// Factory returns catalog-confirmed factory receiver evidence.
func (facts *receiverVariableFacts) Factory() string {
	return facts.resolver.inferFactoryReceiverType(facts.ctx, facts.edge, facts.methodName)
}

// receiverLocal lazily resolves the explicit receiver variable.
func (facts *receiverVariableFacts) receiverLocal() *basetypes.Node {
	if !facts.localRead {
		facts.localRead = true
		if facts.receiver != "" || len(basetypes.CallReceiverValues(facts.edge.Meta)) > 0 {
			facts.local = facts.resolver.receiverLocalNode(facts.ctx, facts.edge, facts.receiver)
		}
	}
	return facts.local
}

// inferReceiverImportPath requires a unique imported API and preserves visible source types.
func (r *Resolver) inferReceiverImportPath(ctx *ResolverContext, edge *basetypes.Edge, receiverType, methodName string) string {
	if r == nil || ctx == nil || edge == nil || receiverType == "" || methodName == "" || exactImportPath(edge) != "" {
		return ""
	}
	if receiverHasVisibleSourceType(ctx, edge, receiverType) {
		return ""
	}
	key := ctx.importBindingFileKeyForEdge(edge)
	matched := ""
	for _, binding := range ctx.bindingsByFile[key] {
		if _, ok := lookupReceiverAPIByPath(edgeLanguage(edge), binding.ImportPath, receiverType, methodName); ok {
			if matched != "" && matched != binding.ImportPath {
				return ""
			}
			matched = binding.ImportPath
		}
	}
	return matched
}

// localConstructorType infers the type name from the constructor call on the same line as the local variable declaration.
func (r *Resolver) localConstructorType(ctx *ResolverContext, call *basetypes.Edge, local *basetypes.Node) string {
	if local == nil || call == nil {
		return ""
	}
	for _, edge := range ctx.outEdgesByNode[call.From] {
		if edge == nil || edge.Line != local.StartLine || edge.Meta[basetypes.MetaReceiverEvidence] == basetypes.ReceiverEvidenceNone {
			continue
		}
		if edge.Kind == basetypes.EdgeInstantiates {
			return typeNameFromEdgeTarget(ctx, edge.To)
		}
		if edge.Kind != basetypes.EdgeCalls || !edgeHasBoolMeta(edge, basetypes.MetaIsConstructor) {
			continue
		}
		if typeName := resolvedEdgeTargetName(ctx, edge); typeName != "" {
			return typeName
		}
	}
	return ""
}
func lookupReceiverAPI(edge *basetypes.Edge, receiverType, methodName string) (resolverMethodSpec, bool) {
	if edge == nil || receiverType == "" || methodName == "" {
		return resolverMethodSpec{}, false
	}
	return lookupReceiverAPIByPath(edgeLanguage(edge), exactImportPath(edge), receiverType, methodName)
}

// receiverHasVisibleSourceType protects source declarations from unqualified catalog homonyms.
func receiverHasVisibleSourceType(ctx *ResolverContext, edge *basetypes.Edge, receiverType string) bool {
	caller := ctx.nodeByID[edge.From]
	for _, candidate := range callresolution.FilterTypeNodes(ctx.nodesByName[simpleTypeName(receiverType)]) {
		if candidate.FilePath != "" && receiverCallerScopeAllows(caller, candidate) && !receiverTypePackageMismatch(receiverType, candidate) {
			return true
		}
	}
	return false
}

// lookupReceiverAPIInScope applies catalog fallback only when no source type owns the receiver.
func lookupReceiverAPIInScope(ctx *ResolverContext, edge *basetypes.Edge, receiverType, methodName string) (resolverMethodSpec, bool) {
	if exactImportPath(edge) == "" && receiverHasVisibleSourceType(ctx, edge, receiverType) {
		return resolverMethodSpec{}, false
	}
	return lookupReceiverAPI(edge, receiverType, methodName)
}
