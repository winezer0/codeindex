// Callable candidate filtering and receiver-type inference.
package calltarget

import (
	"fmt"
	"reflect"
	"strings"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/resolver/callablepolicy"
	"github.com/winezer0/codeindex/resolver/callresolution"
	"github.com/winezer0/codeindex/resolver/candidatepipeline"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/langmeta/externalapi"
	"github.com/winezer0/parser/langmeta/stdlib"
)

func lookupFactoryAPI(language, packagePath, name string) (resolverFactorySpec, bool) {
	if language == "" || packagePath == "" || name == "" {
		return resolverFactorySpec{}, false
	}
	if factory, ok := stdlib.LookupFactoryReturn(language, packagePath, name); ok {
		return resolverFactorySpec{
			language: factory.Language, packagePath: factory.PackagePath,
			name: factory.Name, returnType: factory.ReturnType,
			argCount: factory.ArgCount, moduleClass: basetypes.ModuleStandardLibrary,
			origin: basetypes.OriginASTResolved,
		}, true
	}
	if factory, ok := externalapi.LookupFactoryReturn(language, packagePath, name); ok {
		return resolverFactorySpec{
			language: factory.Language, packagePath: factory.PackagePath,
			name: factory.Name, returnType: factory.ReturnType,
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
	cacheKey := callCandidateCacheKey(ctx, e, candidates, lang, callArity, ok)
	if ctx != nil && ctx.callCandidateCache != nil {
		if cached, exists := ctx.callCandidateCache[cacheKey]; exists {
			return applyCallableCandidateEvaluation(e, cached.Clone())
		}
	}
	result := candidatepipeline.Filter(candidatepipeline.Input{
		Candidates: candidates, CallArity: callArity, HasCallArity: ok,
		IsCallable: func(candidate *basetypes.Node) bool { return isCallableCandidate(candidate) },
		PolicyDecision: func(candidate *basetypes.Node) callablepolicy.Decision {
			return callablePolicyDecision(ctx, e, candidate, lang)
		},
		DeclarationArity: func(candidate *basetypes.Node) (basetypes.ArityRange, bool) {
			return declarationArity(ctx, candidate)
		},
	})
	if ctx != nil && ctx.callCandidateCache != nil {
		ctx.callCandidateCache[cacheKey] = result.Clone()
	}
	return applyCallableCandidateEvaluation(e, result)
}

func callCandidateCacheKey(ctx *ResolverContext, edge *basetypes.Edge, candidates []*basetypes.Node, language string, arity basetypes.ArityRange, hasArity bool) string {
	target := basetypes.ToNodeFromID(edge.To)
	parts := []string{
		basetypes.UnresolvedSymbolKey(target), edge.From, edge.SourceFile, language,
		edgeReceiverType(edge), fmt.Sprintf("%t:%d:%d", hasArity, arity.Min, arity.Max),
	}
	for _, candidate := range candidates {
		if candidate != nil {
			parts = append(parts, candidate.ID, callablePolicyCacheKey(ctx, edge, candidate, language))
		}
	}
	return strings.Join(parts, "\x00")
}

// annotateRelationCandidateEvidence preserves non-call relation candidates outside call-target adjudication.
func annotateRelationCandidateEvidence(edge *basetypes.Edge, candidates []*basetypes.Node, matchType, reason, importPath, importedName string) bool {
	before := cloneCandidateMetadata(edge)
	if edge.Meta == nil {
		edge.Meta = make(map[string]any)
	}
	ids := candidateIDs(candidates)
	evidence := make([]basetypes.CandidateEvidence, 0, len(ids))
	for _, id := range ids {
		evidence = append(evidence, basetypes.CandidateEvidence{
			CandidateID: id, MatchType: matchType, Reason: reason,
			ImportPath: importPath, ImportedName: importedName,
		})
	}
	edge.Meta[basetypes.MetaCandidateCount] = len(ids)
	edge.Meta[basetypes.MetaCandidateIDs] = ids
	edge.Meta[basetypes.MetaCandidateSource] = reason
	edge.Meta[basetypes.MetaCandidateEvidence] = evidence
	edge.Meta[basetypes.MetaCandidateStatus] = basetypes.CandidateStatusActive
	edge.Meta[basetypes.MetaResolverReason] = basetypes.ResolverReasonAmbiguousFallback
	return !reflect.DeepEqual(before, cloneCandidateMetadata(edge))
}

// importBindingAliases returns only parser-proven local aliases for a target or qualified receiver.
func importBindingAliases(edge *basetypes.Edge, target *basetypes.ToNode) []string {
	if edge == nil || target == nil {
		return nil
	}
	var aliases []string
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
	target.Name = imported.name
	if target.Method != "" {
		target.Method = imported.name
	}
	if imported.importPath != "" {
		target.PkgName = imported.importPath
	}
	if basetypes.IsExternalModuleClass(imported.moduleClass) {
		target.IsResolved = false
		target.ID = ""
		queueResolverRetarget(ctx, edge, target.ToNodeID())
		edge.TargetModuleClass = imported.moduleClass
		edge.ResolutionState = basetypes.ResolutionExternal
		edge.Origin = basetypes.OriginASTInferred
		candidates := filterCallCandidates(ctx, edge, ctx.nodesByName[imported.name], languageHint(edge, r.callerNode(ctx, edge)))
		annotateCandidateEvidence(edge, candidates, basetypes.CandidateMatchImportPath, basetypes.ResolverReasonImportedExternalUnresolved, imported.importPath, imported.name)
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
func (ctx *ResolverContext) buildTypeRelationIndex(g graph_store.ContextReader) error {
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
	for _, call := range ctx.callsiteCalls(e) {
		if !resolvedCallTargetMatches(call, targetName) {
			continue
		}
		if e.To == call.To {
			return promoteEdgeResolutionFromCall(e, call)
		}
		if !queueResolverRetarget(ctx, e, call.To) {
			return false
		}
		copyEdgeResolution(e, call)
		e.Origin = call.Origin
		return true
	}
	return false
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
		return ok && stdlib.ArityCompatible(method.ArgCount, edgeCallArgCount(edge, target))
	}
	function, ok := stdlib.LookupFunction(language, target.PkgName, externalTargetName(target))
	return ok && stdlib.ArityCompatible(function.ArgCount, edgeCallArgCount(edge, target))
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
	return callresolution.InferReceiverType(facts).TypeName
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

// TypedAs returns explicit receiver type evidence and applies its import path.
func (facts *receiverVariableFacts) TypedAs() string {
	local := facts.receiverLocal()
	if local == nil {
		return ""
	}
	typeName := facts.resolver.localTypedAsType(facts.ctx, local.ID)
	if importPath := facts.resolver.inferReceiverImportPath(facts.ctx, facts.edge, typeName, facts.methodName); importPath != "" {
		markResolvedImportPath(facts.edge, importPath)
	}
	return typeName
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
		if facts.receiver != "" {
			facts.local = facts.resolver.receiverLocalNode(facts.ctx, facts.edge, facts.receiver)
		}
	}
	return facts.local
}
func (r *Resolver) inferReceiverImportPath(ctx *ResolverContext, edge *basetypes.Edge, receiverType, methodName string) string {
	if r == nil || ctx == nil || edge == nil || receiverType == "" || methodName == "" || exactImportPath(edge) != "" {
		return ""
	}
	for _, candidate := range ctx.edges {
		if candidate == nil || candidate.Kind != basetypes.EdgeImports || candidate.SourceFile != edge.SourceFile {
			continue
		}
		importPath := ""
		if candidate.Meta != nil {
			importPath, _ = candidate.Meta[basetypes.MetaImportPath].(string)
		}
		if importPath == "" {
			importPath = basetypes.ToNodeFromID(candidate.To).PkgName
		}
		if _, ok := lookupReceiverAPIByPath(edgeLanguage(edge), importPath, receiverType, methodName); ok {
			return importPath
		}
	}
	return ""
}

// localConstructorType infers the type name from the constructor call on the same line as the local variable declaration.
func (r *Resolver) localConstructorType(ctx *ResolverContext, call *basetypes.Edge, local *basetypes.Node) string {
	if local == nil || call == nil {
		return ""
	}
	for _, edge := range ctx.outEdgesByNode[call.From] {
		if edge == nil || edge.Line != local.StartLine {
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
