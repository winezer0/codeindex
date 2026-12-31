// Builtin, imported-call, receiver-rebinding, and pending-dataflow orchestration.
package calltarget

import (
	"context"
	"strings"

	"github.com/winezer0/codeindex/graph/graph_store"

	"github.com/winezer0/codeindex/resolver/callresolution"
	"github.com/winezer0/codeindex/resolver/resolution"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/langmeta/builtin"
	"github.com/winezer0/parser/langmeta/callshape"
	"github.com/winezer0/parser/langmeta/stdlib"
	"github.com/winezer0/parser/langmeta/system"
)

// resolveCatalogPreludeCallable requires complete lexical absence before applying a visible prelude or qualified catalog callable.
func (r *Resolver) resolveCatalogPreludeCallable(ctx *ResolverContext, edge *basetypes.Edge, target basetypes.ToNode) (bool, error) {
	if edge.Kind != basetypes.EdgeCalls || target.NodeKind != basetypes.KindFunction && target.NodeKind != basetypes.KindType || target.PkgName != "" || hasReceiverHint(edge) || edgeReceiverName(edge) != "" {
		return false, nil
	}
	lookup := lexicalLookup(ctx, edge, target.Name)
	if lookup.State != basetypes.LexicalAbsent || lookup.Deferred || lookup.Dynamic {
		return false, nil
	}
	request := system.ResolveRequest{Language: edgeLanguage(edge), Name: target.Name, Kind: target.NodeKind, Environment: basetypes.SystemEnvironmentFromMeta(edge.Meta)}
	if request.Language == basetypes.LanguageCpp {
		path := cppQualifiedCallName(edge, lookup.Binding)
		if split := strings.LastIndex(path, cppCatalogQualifierSeparator); split >= 0 {
			request.Qualifier, request.Name = path[:split], path[split+len(cppCatalogQualifierSeparator):]
		}
	}
	decision := system.Resolve(request)
	if !decision.Resolved() || decision.Result.Layer != basetypes.SystemLayerStdlib || decision.Result.Evidence != system.EvidencePrelude && decision.Result.Evidence != system.EvidenceQualified {
		return false, nil
	}
	if target.NodeKind == basetypes.KindType {
		return r.resolveCatalogConstructorType(ctx, edge, target, decision.Result)
	}
	hadExplicitImport := edge.ResolutionEvidence&basetypes.EvidenceExplicitImport != 0
	resolved, err := r.resolveCatalogImportedCallable(ctx, edge, target, importedSymbol{name: decision.Result.Name, importPath: decision.Result.PackagePath, moduleClass: basetypes.ModuleStandardLibrary})
	if resolved && !hadExplicitImport {
		edge.ResolutionEvidence &^= basetypes.EvidenceExplicitImport
	}
	return resolved, err
}

const cppCatalogQualifierSeparator = "::"

func (r *Resolver) resolveBuiltinSymbol(ctx *ResolverContext, e *basetypes.Edge, tn basetypes.ToNode, targetName string) (bool, error) {
	if !builtinEligibleEdge(e.Kind) || targetName == "" {
		return false, nil
	}
	if e.Kind != basetypes.EdgeCalls && tn.NodeKind == basetypes.KindMethod {
		return false, nil
	}
	language := tn.Language
	if language == "" {
		language = edgeLanguage(e)
	}
	if language == "" {
		var err error
		language, err = resolverCallerLanguage(ctx.context, r.graph, e.From)
		if err != nil {
			return false, err
		}
	}
	builtinKind, found := lookupBuiltinKind(language, targetName, tn.NodeKind)
	if e.Kind == basetypes.EdgeCalls {
		tn.Language = language
		if receiver := lexicalCatalogBuiltinReceiver(ctx, e, tn); receiver != "" {
			tn.TypeName = receiver
		}
		decision := system.ResolveBuiltinCall(tn, e, basetypes.HasCandidateEvidence(e))
		if !decision.Resolved() {
			return false, nil
		}
		if r.resolveVisibleSourceCallable(ctx, e, targetName) {
			return true, nil
		}
		builtinKind, found = decision.Result.Kind, true
		targetName = decision.Result.Name
		tn.NodeKind, tn.TypeName, tn.Method = builtinKind, "", ""
		if builtinKind == basetypes.KindMethod {
			tn.TypeName = decision.Result.ReceiverType
		}
	}
	if !found {
		return false, nil
	}
	if language == "" {
		return false, nil
	}
	toNode := basetypes.ToNode{
		NodeKind:    builtinTargetNodeKind(e.Kind, builtinKind, tn),
		Name:        targetName,
		QualName:    tn.QualName,
		PkgName:     "",
		SystemLayer: basetypes.SystemLayerBuiltin,
		TypeName:    tn.TypeName,
		Method:      tn.Method,
		Language:    language,
		ScopeID:     tn.ScopeID,
		ArgCount:    tn.ArgCount,
		IsResolved:  true,
	}
	if e.Kind == basetypes.EdgeCalls && r.matchBuiltinCall(ctx, e, language, basetypes.SystemLayerBuiltin, "", targetName, tn.TypeName) {
		return true, nil
	}
	fallback := ctx.nodeByID[e.From]
	if fallback == nil {
		var err error
		fallback, err = graph_store.ReadNodeStrict(ctx.context, r.graph, e.From)
		if err != nil {
			return false, err
		}
	}
	if toNode.ScopeID == "" && fallback != nil {
		toNode.ScopeID = fallback.ScopeID
	}
	if toNode.ScopeID == "" && e.Meta != nil {
		if scopeID, ok := e.Meta[basetypes.MetaScopeID].(string); ok {
			toNode.ScopeID = scopeID
		}
	}
	// Method is an edge-target extension. Persisted Nodes use Name as the
	// canonical symbol field and therefore must not encode Method.
	toNode.Method = ""
	node, err := materializeBuiltinSymbolNode(ctx.context, r.graph, toNode, fallback)
	if err != nil {
		return false, err
	}
	if err := ensureResolverNode(ctx, r.graph, node); err != nil {
		return false, err
	}
	changed := applyResolvedDecision(ctx, e, node, basetypes.EvidenceSystemCatalog, basetypes.OriginASTResolved, basetypes.ResolverReasonResolvedTarget)
	if !changed {
		if err := r.graph.PersistEdgeAttributesContext(ctx.context, e); err != nil {
			return false, err
		}
	}
	return true, nil
}

// lexicalCatalogBuiltinReceiver requires exact catalog type identity and complete absence of a source binding.
func lexicalCatalogBuiltinReceiver(ctx *ResolverContext, edge *basetypes.Edge, target basetypes.ToNode) string {
	if edge == nil || target.NodeKind != basetypes.KindMethod || target.TypeName != "" && target.TypeName != "*" {
		return ""
	}
	receiver, _ := edge.Meta[basetypes.MetaReceiver].(string)
	if receiver == "" || strings.ContainsAny(receiver, ".[]() ") || !builtin.LookupKind(target.Language, receiver, basetypes.KindType) {
		return ""
	}
	lookupEdge := graph_store.CloneEdge(edge)
	lookupEdge.Meta[basetypes.MetaLexicalName] = receiver
	delete(lookupEdge.Meta, basetypes.MetaImportLocalName)
	selected := lexicalLookup(ctx, lookupEdge, receiver)
	if selected.State != basetypes.LexicalAbsent || selected.Deferred || selected.Dynamic {
		return ""
	}
	return receiver
}

// inferFactoryReceiverType infers a receiver type from a local bound to a factory result.
func (r *Resolver) inferFactoryReceiverType(ctx *ResolverContext, call *basetypes.Edge, methodName string) string {
	return inferBoundFactoryReceiverType(call, r.factoryReceiverRequest(ctx, call, methodName))
}

// factoryReceiverRequest shares actual receiver bindings with imported extension selection.
func (r *Resolver) factoryReceiverRequest(ctx *ResolverContext, call *basetypes.Edge, methodName string) callresolution.FactoryReceiverRequest {
	if r == nil || ctx == nil || call == nil || methodName == "" {
		return callresolution.FactoryReceiverRequest{}
	}
	caller := ctx.nodeByID[call.From]
	if caller == nil {
		return callresolution.FactoryReceiverRequest{}
	}
	receiver := edgeReceiverName(call)
	bindings := make(map[*basetypes.Edge]struct{})
	receiverValues := basetypes.CallReceiverValues(call.Meta)
	if len(receiverValues) > 1 {
		return callresolution.FactoryReceiverRequest{MethodName: methodName, CallArity: receiverCallArgCount(call), Catalog: factoryCatalogAdapter{}}
	}
	if len(receiverValues) == 1 {
		local := ctx.nodeByID[receiverValues[0]]
		if receiverLocalInCall(local, call) && sameScopeTarget(ctx, local.ID, caller.ID) {
			for _, binding := range ctx.inEdgesByNode[local.ID] {
				if isPriorReturnsTo(binding, call) {
					bindings[binding] = struct{}{}
				}
			}
		}
	} else {
		for _, ownerEdge := range ctx.inEdgesByNode[caller.ID] {
			if ownerEdge == nil || ownerEdge.Kind != basetypes.EdgeMemberOf {
				continue
			}
			local := ctx.nodeByID[ownerEdge.From]
			if !receiverLocalInCall(local, call) || !receiverNameMatches(local, receiver) {
				continue
			}
			for _, binding := range ctx.inEdgesByNode[local.ID] {
				if !isPriorReturnsTo(binding, call) {
					continue
				}
				bindings[binding] = struct{}{}
			}
		}
		if len(bindings) == 0 {
			candidates := ctx.edges
			if ctx.returnsToByFile != nil {
				candidates = ctx.returnsToByFile[call.SourceFile]
			}
			for _, binding := range candidates {
				if !isFactoryBindingForReceiver(ctx, binding, call, receiver) {
					continue
				}
				bindings[binding] = struct{}{}
			}
		}
	}
	field := ""
	if len(bindings) == 0 {
		bindings, field = fieldFactoryBindings(ctx, call)
	}
	return callresolution.FactoryReceiverRequest{
		FieldName: field,
		Bindings:  factoryBindingFacts(r, ctx, bindings), MethodName: methodName,
		CallArity: receiverCallArgCount(call), Catalog: factoryCatalogAdapter{},
	}
}

// factoryBindingFacts adapts graph assignments into stable inference facts.
func factoryBindingFacts(r *Resolver, ctx *ResolverContext, bindings map[*basetypes.Edge]struct{}) []callresolution.FactoryBindingFact {
	result := make([]callresolution.FactoryBindingFact, 0, len(bindings))
	for binding := range bindings {
		identity := binding.To
		if node := ctx.nodeByID[binding.To]; node != nil && node.ID != "" {
			identity = node.ID
		}
		fact := callresolution.FactoryBindingFact{ReturnPosition: edgeReturnPosition(binding), Identity: identity, Line: binding.Line, Awaited: binding.Meta[basetypes.MetaCallResultAwaited] == true, Succeeded: binding.Meta[basetypes.MetaCallResultSucceeded] == true}
		if callee := r.returnsToCallee(ctx, binding); callee != nil {
			shape := bindingCallShape(ctx, binding)
			fact.Callee = callresolution.FactoryCallee{Language: callee.Language, PackagePath: callee.PkgName, Name: callee.Name, ReceiverType: callee.TypeName, ArgCount: shape.Arity, ArgumentTypes: shape.ArgumentTypes, Expanded: shape.Expanded}
		}
		result = append(result, fact)
	}
	return result
}

type factoryCatalogAdapter struct{}

// bindingCallShape shares actual invocation facts across catalog return and factory consumers.
func bindingCallShape(ctx *ResolverContext, binding *basetypes.Edge) callshape.Call {
	if ctx != nil {
		if calls := ctx.callsiteCalls(binding); len(calls) == 1 {
			return callshape.FromEdge(calls[0])
		}
	}
	return callshape.FromEdge(binding)
}

// LookupFactory adapts a factory catalog entry to resolution facts.
func (factoryCatalogAdapter) LookupFactory(language, packagePath, name, receiverType string) (callresolution.FactorySpec, bool) {
	spec, ok := lookupFactoryAPI(language, packagePath, name)
	if receiverType != "" {
		spec, ok = lookupMethodResultAPI(language, packagePath, receiverType, name)
	}
	result := callresolution.FactorySpec{
		Signatures:       spec.signatures,
		ResultProjection: spec.resultProjection,
		Language:         spec.language, PackagePath: spec.packagePath,
		ReturnTypes: spec.returnTypes, AwaitedReturnType: spec.awaitedReturnType, ReturnPackage: spec.returnPackage, ArgCount: spec.argCount,
	}
	return result, ok
}

// LookupMethod adapts a receiver method catalog entry to resolution facts.
func (factoryCatalogAdapter) LookupMethod(language, packagePath, receiverType, methodName string) (callresolution.FactoryMethodSpec, bool) {
	spec, ok := lookupReceiverAPIByPath(language, packagePath, receiverType, methodName)
	return callresolution.FactoryMethodSpec{ArgCount: spec.argCount, Signatures: spec.signatures}, ok
}

func (r *Resolver) resolveBuiltinMethod(ctx *ResolverContext, e *basetypes.Edge, receiverType string, methodName string, spec builtinMethodSpec) (bool, error) {
	if !apiArityCompatible(spec.argCount, receiverCallArgCount(e)) {
		return false, nil
	}
	language := ctx.lexicalLanguage(e)
	if spec.layer == basetypes.SystemLayerStdlib {
		method, ok := stdlib.LookupReceiverMethod(language, spec.packageName(), receiverType, methodName)
		shape := callshape.FromEdge(e)
		shape.Arity = receiverCallArgCount(e)
		if !ok {
			return false, nil
		}
		if _, ok = stdlib.MatchMethod(method, shape); !ok {
			return false, nil
		}
	}
	qualName := receiverType + "." + methodName
	if spec.pkgName != "" {
		qualName = spec.pkgName + "." + qualName
	}
	if strings.HasSuffix(spec.pkgName, "."+receiverType) {
		qualName = spec.pkgName + "." + methodName
	}
	toNode := basetypes.ToNode{
		NodeKind: basetypes.KindMethod, Name: methodName, QualName: qualName,
		PkgName: spec.packageName(), SystemLayer: spec.layer, TypeName: receiverType, Language: language, IsResolved: true,
	}
	fallback := ctx.nodeByID[e.From]
	if fallback == nil {
		var err error
		fallback, err = graph_store.ReadNodeStrict(ctx.context, r.graph, e.From)
		if err != nil {
			return false, err
		}
	}
	// Preserve the standard-library package identity while inheriting only scope.
	if toNode.ScopeID == "" && fallback != nil {
		toNode.ScopeID = fallback.ScopeID
	}
	if toNode.ScopeID == "" && e.Meta != nil {
		if scopeID, ok := e.Meta[basetypes.MetaScopeID].(string); ok {
			toNode.ScopeID = scopeID
		}
	}
	if language == "" && fallback != nil {
		language = fallback.Language
		toNode.Language = language
	}
	basetypes.ClearCandidateEvidence(e)
	if r.matchBuiltinCall(ctx, e, language, spec.layer, spec.packageName(), methodName, receiverType) {
		return true, nil
	}
	e.Origin = basetypes.OriginASTResolved
	node, err := graph_store.MaterializeExternalNode(toNode)
	if err != nil {
		return false, err
	}
	registry, _ := r.graph.(graph_store.ScopeRegistry)
	if err := graph_store.PopulateNodeScopeContext(ctx.context, registry, node, fallback); err != nil {
		return false, err
	}
	node.ModuleClass = basetypes.ModuleStandardLibrary
	node.ResolutionState = basetypes.ResolutionExternal
	node.DeclarationOrigin = basetypes.DeclarationSynthetic
	node.Meta = syntheticNodeMeta(nil)
	node.InitNodeID()
	if err := ensureResolverNode(ctx, r.graph, node); err != nil {
		return false, err
	}
	changed := queueResolverRetarget(ctx, e, node.ID)
	if !changed {
		if err := r.graph.PersistEdgeAttributesContext(ctx.context, e); err != nil {
			return false, err
		}
		return false, nil
	}
	return true, nil
}

// resolveImportedCall resolves calls by structured import, reachable directory, and repository tier.
func (r *Resolver) resolveImportedCall(ctx *ResolverContext, request resolution.Request) (bool, error) {
	edge := request.Edge
	if edge.Meta[basetypes.MetaCallableParameterCandidate] == true {
		return false, nil
	}
	target := request.Target
	if err := r.applyImportBinding(ctx, edge, &target); err != nil {
		return false, err
	}
	applyReceiverImportPath(edge, target.PkgName)
	methodName := target.Method
	if methodName == "" {
		methodName = target.Name
	}
	if methodName == "" {
		return false, nil
	}
	if edge.Kind == basetypes.EdgeCalls && receiverConstraintModeFor(ctx, edge) != receiverConstraintInactive {
		request.Target = target
		resolved, err := r.resolveReceiverCall(ctx, request, methodName)
		if err != nil {
			return false, err
		}
		if resolved {
			return true, nil
		}
		return r.resolveUnmatchedReceiverCall(ctx, edge, target, methodName)
	}
	caller := request.Caller
	candidates := filterCallCandidates(ctx, edge, ctx.nodesByName[methodName], languageHint(edge, caller))
	if target.Language == basetypes.LanguageGo {
		candidates = callresolution.FilterTargetKind(candidates, target.NodeKind)
	}
	if len(candidates) == 0 {
		return r.resolveUnmatchedImportedSymbol(ctx, edge, target, importedSymbol{
			name: methodName, importPath: target.PkgName, moduleClass: edge.TargetModuleClass,
		}), nil
	}
	decision := callresolution.ResolveImportedCandidate(importedCandidateRequest(r, ctx, request, candidates, target.PkgName))
	switch decision.Match {
	case callresolution.ImportedMatchPath:
		return rewriteResolvedTarget(ctx, edge, decision.Candidate), nil
	case callresolution.ImportedMatchReachable:
		return annotateCandidateEvidence(ctx, edge, []*basetypes.Node{decision.Candidate}, basetypes.CandidateMatchReachablePath, basetypes.ResolverReasonImportedCallReachablePath, target.PkgName, methodName), nil
	case callresolution.ImportedMatchRepository:
		return annotateCandidateEvidence(ctx, edge, []*basetypes.Node{decision.Candidate}, basetypes.CandidateMatchRepository, basetypes.ResolverReasonImportedCallRepoFallback, target.PkgName, methodName), nil
	case callresolution.ImportedMatchWorkspace:
		return annotateCandidateEvidence(ctx, edge, []*basetypes.Node{decision.Candidate}, basetypes.CandidateMatchWorkspace, basetypes.ResolverReasonImportedCallWorkspace, target.PkgName, methodName), nil
	case callresolution.ImportedMatchWorkspaceFallback:
		if decision.Candidate == nil {
			return false, nil
		}
		return annotateCandidateEvidence(ctx, edge, []*basetypes.Node{decision.Candidate}, basetypes.CandidateMatchWorkspace, basetypes.ResolverReasonImportedCallWorkspaceFallback, target.PkgName, methodName), nil
	default:
		return annotateCandidateEvidence(ctx, edge, decision.Candidates, basetypes.CandidateMatchNameOrPath, basetypes.ResolverReasonImportedCallFallback, target.PkgName, methodName), nil
	}
}

// RebindReceiverCalls reruns receiver-based call binding after graph enrichment passes complete.
func (r *Resolver) RebindReceiverCalls(runCtx context.Context) (int, error) {
	if r == nil || r.graph == nil {
		return 0, nil
	}
	if runCtx == nil {
		return 0, graph_store.ErrNilContext
	}
	ctx, err := r.buildResolverContextInSession(runCtx)
	if err != nil {
		return 0, err
	}
	count := 0
	var batch []graph_store.EdgeReindex
	edges := ctx.edges
	for _, edge := range edges {
		if err := runCtx.Err(); err != nil {
			return count, err
		}
		if edge.Kind != basetypes.EdgeCalls || !shouldResolveReceiverCall(ctx, edge) {
			continue
		}
		targetName := resolvedEdgeTargetName(ctx, edge)
		if targetName == "" {
			targetName = edge.TargetIdentity().Method
		}
		if targetName == "" {
			continue
		}
		oldKey := basetypes.EdgeKeyOf(edge)
		oldTo := edge.To
		resolved, err := r.resolveReceiverCall(ctx, newResolutionRequest(ctx, edge), targetName)
		if err != nil {
			return count, err
		}
		if !resolved {
			continue
		}
		if edge.To == oldTo {
			if err := r.graph.PersistEdgeAttributesContext(runCtx, edge); err != nil {
				return count, err
			}
			continue
		}
		batch = append(batch, graph_store.NewEdgeReindex(edge, oldKey))
		count++
	}
	if len(batch) > 0 {
		if err := r.graph.ReindexEdgesContext(runCtx, batch); err != nil {
			return count, err
		}
	}
	return count, nil
}

// ResolvePendingDataflowFacts consumes compact parser facts without ever
// inserting an Edge whose source is unresolved.
func (r *Resolver) ResolvePendingDataflowFacts(ctx context.Context, facts []basetypes.DataflowFact) ([]basetypes.DataflowFact, int, error) {
	if r == nil || r.graph == nil || len(facts) == 0 {
		return facts, 0, nil
	}
	if ctx == nil {
		return facts, 0, graph_store.ErrNilContext
	}
	resolverCtx, err := r.buildPendingResolverContext(ctx)
	if err != nil {
		return facts, 0, err
	}
	return r.resolvePendingDataflowFactsInContext(ctx, facts, resolverCtx)
}

func (r *Resolver) resolvePendingDataflowFactsInContext(ctx context.Context, facts []basetypes.DataflowFact, resolverCtx *ResolverContext) ([]basetypes.DataflowFact, int, error) {
	remaining := make([]basetypes.DataflowFact, 0, len(facts))
	resolved := 0
	for _, fact := range facts {
		if err := ctx.Err(); err != nil {
			return append(remaining, fact), resolved, err
		}
		source, unresolved := fact.UnresolvedSourceInfo()
		if !unresolved {
			remaining = append(remaining, fact)
			continue
		}
		name := virtualSourceName(source)
		if name == "" {
			remaining = append(remaining, fact)
			continue
		}
		pending := fact.ToEdge(fact.SourceKey)
		from, err := r.resolveUnresolvedFromCandidate(resolverCtx, pending, name)
		if err != nil {
			return append(remaining, fact), resolved, err
		}
		if from == "" || basetypes.IsCanonicalUnresolvedTarget(from) || resolverCtx.nodeByID[from] == nil {
			remaining = append(remaining, fact)
			continue
		}
		_, nativeTargetErr := basetypes.ParseNativeID(pending.To)
		needsNode := basetypes.IsResolvedTarget(pending.To) || nativeTargetErr == nil && !pending.HasUnresolvedTarget()
		if needsNode && resolverCtx.nodeByID[pending.To] == nil {
			remaining = append(remaining, fact)
			continue
		}
		finalEdge := fact.ToEdge(from)
		if finalEdge.Kind == basetypes.EdgeReturnsTo && finalEdge.Meta[basetypes.MetaReturnsToCall] == true {
			finalEdge.Meta[basetypes.MetaCalleeTarget] = from
		}
		if finalEdge.Origin == "" {
			finalEdge.Origin = basetypes.OriginASTResolved
		}
		if err := r.graph.AddEdgeContext(ctx, finalEdge); err != nil {
			return append(remaining, fact), resolved, err
		}
		resolved++
	}
	return remaining, resolved, nil
}
