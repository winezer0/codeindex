package resolver

import (
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/parser/basetypes"
)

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
		target := basetypes.ParseUnifiedNodeID(edge.To)
		return target.NodeKind == basetypes.KindMethod && target.Method != ""
	}
	if node.Kind != basetypes.KindMethod || node.Meta == nil {
		return false
	}
	synthetic, _ := node.Meta[basetypes.MetaSynthetic].(bool)
	speculative, _ := node.Meta[basetypes.MetaSpeculative].(bool)
	return synthetic || speculative
}

// inferFactoryReceiverType infers a receiver type from a local bound to a factory result.
func (r *Resolver) inferFactoryReceiverType(ctx *ResolverContext, call *basetypes.Edge, methodName string) string {
	if r == nil || r.graph == nil || ctx == nil || call == nil || methodName == "" {

		return ""
	}
	caller := ctx.nodeByID[call.From]
	if caller == nil {
		return ""
	}
	candidates := make(map[string]factoryReceiverCandidate)
	bindings := make(map[*basetypes.Edge]struct{})
	for _, ownerEdge := range ctx.inEdgesByNode[caller.ID] {
		if ownerEdge == nil || ownerEdge.Kind != basetypes.EdgeMemberOf {
			continue
		}
		local := ctx.nodeByID[ownerEdge.From]
		if !receiverLocalInCall(local, call) || !receiverNameMatches(local, edgeReceiverName(call)) {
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
		for _, binding := range ctx.edges {
			if !isFactoryBindingForReceiver(ctx, binding, call, edgeReceiverName(call)) {
				continue
			}
			bindings[binding] = struct{}{}
		}
	}
	bindings = uniqueFactoryBindings(ctx, call, bindings)
	if len(bindings) != 1 {
		return ""
	}
	for binding := range bindings {
		callee := r.returnsToCallee(ctx, binding)
		if callee == nil || callee.Language == "" || callee.PkgName == "" || callee.Name == "" {
			continue
		}
		factory, ok := lookupFactoryAPI(callee.Language, callee.PkgName, callee.Name)
		if !ok || !apiArityCompatible(factory.argCount, callee.ArgCount) {
			continue
		}
		method, ok := lookupReceiverAPIByPath(factory.language, factory.packagePath, factory.returnType, methodName)
		if !ok || !apiArityCompatible(method.argCount, receiverCallArgCount(call)) {
			continue
		}
		key := factory.packagePath + "\x00" + factory.returnType + "\x00" + method.name
		candidates[key] = factoryReceiverCandidate{factory: factory, method: method}
	}
	if len(candidates) != 1 {
		return ""
	}
	for _, candidate := range candidates {
		markResolvedImportPath(call, candidate.factory.packagePath)
		return candidate.factory.returnType
	}
	return ""
}

// uniqueFactoryBindings keeps only the latest unambiguous binding for one receiver.
func uniqueFactoryBindings(ctx *ResolverContext, call *basetypes.Edge, bindings map[*basetypes.Edge]struct{}) map[*basetypes.Edge]struct{} {
	if ctx == nil || call == nil || len(bindings) == 0 {
		return nil
	}
	groups := make(map[string][]*basetypes.Edge)
	for binding := range bindings {
		key := binding.To
		if node := ctx.nodeByID[binding.To]; node != nil && node.ID != "" {
			key = node.ID
		}
		groups[key] = append(groups[key], binding)
	}
	if len(groups) != 1 {
		return nil
	}
	var group []*basetypes.Edge
	for _, entries := range groups {
		group = entries
	}
	latestLine := -1
	var latest []*basetypes.Edge
	for _, binding := range group {
		if binding.Line > latestLine {
			latestLine = binding.Line
			latest = []*basetypes.Edge{binding}
		} else if binding.Line == latestLine {
			latest = append(latest, binding)
		}
	}
	if len(latest) != 1 {
		return nil
	}
	return map[*basetypes.Edge]struct{}{latest[0]: {}}
}

type factoryReceiverCandidate struct {
	factory resolverFactorySpec
	method  resolverMethodSpec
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
	target := basetypes.ParseUnifiedNodeID(binding.To)
	if receiver != "" && target.Name != receiver {
		return false
	}
	if receiver == "" && target.NodeKind != basetypes.KindLocal && target.NodeKind != basetypes.KindVariable {
		return false
	}
	return sameScopeTarget(ctx, binding.To, call.From)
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

func edgeNodeName(node *basetypes.Node) string {
	if node == nil {
		return ""
	}
	return node.Name
}

func receiverNameMatches(local *basetypes.Node, receiver string) bool {
	return local != nil && (receiver == "" || edgeNodeName(local) == receiver)
}

// receiverLocalInCall limits factory inference to locals owned by the call's function and scope.
func receiverLocalInCall(local *basetypes.Node, call *basetypes.Edge) bool {
	if local == nil || call == nil {
		return false
	}
	if local.Kind != basetypes.KindLocal && local.Kind != basetypes.KindVariable {
		return false
	}
	if local.FilePath != "" && call.SourceFile != "" && local.FilePath != call.SourceFile {
		return false
	}
	return local.StartLine <= call.Line || call.Line <= 0
}

// isPriorReturnsTo identifies a return binding that predates the method call.
func isPriorReturnsTo(edge *basetypes.Edge, call *basetypes.Edge) bool {
	if edge == nil || call == nil || edge.Kind != basetypes.EdgeReturnsTo {
		return false
	}
	return edge.Line <= call.Line || call.Line <= 0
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
		target := basetypes.ParseUnifiedNodeID(call.To)
		if target.PkgName != "" && target.Name != "" && target.Language != "" {
			return &basetypes.Node{
				Name: target.Name, PkgName: target.PkgName,
				Language: target.Language, Kind: target.NodeKind, ArgCount: target.ArgCount,
			}
		}
	}
	return nil
}

// resolveExternalMethod creates a canonical external method node for a typed receiver.
func (r *Resolver) resolveExternalMethod(ctx *ResolverContext, edge *basetypes.Edge, spec resolverMethodSpec) (bool, error) {
	if r == nil || r.graph == nil || edge == nil || spec.packagePath == "" || spec.name == "" {
		return false, nil
	}
	if !apiArityCompatible(spec.argCount, receiverCallArgCount(edge)) {
		return false, nil
	}
	qualName := spec.packagePath + "." + spec.receiverType + "." + spec.name
	node := &basetypes.Node{
		Kind:              basetypes.KindMethod,
		Name:              spec.name,
		QualName:          qualName,
		PkgName:           spec.packagePath,
		TypeName:          spec.receiverType,
		Language:          spec.language,
		ModuleClass:       spec.moduleClass,
		ResolutionState:   basetypes.ResolutionExternal,
		DeclarationOrigin: basetypes.DeclarationSynthetic,
		Meta:              syntheticNodeMeta(map[string]any{"external_call": true}),
	}
	fallback := ctx.nodeByID[edge.From]
	if fallback == nil {
		var err error
		fallback, err = graph_store.ReadNodeStrict(ctx.context, r.graph, edge.From)
		if err != nil {
			return false, err
		}
	}
	if fallback != nil {
		node.ScopeID = fallback.ScopeID
	}
	registry, _ := r.graph.(graph_store.ScopeRegistry)
	if node.ScopeID == "" && registry != nil {
		scopes, err := registry.ListScopesContext(ctx.context, scope.ScopeFilter{})
		if err != nil {
			return false, err
		}
		if len(scopes) > 0 {
			// A scoped graph cannot publish an external node without caller scope.
			// Keep the unresolved edge and its candidate evidence instead.
			return false, nil
		}
	}
	if err := graph_store.PopulateNodeScopeContext(ctx.context, registry, node, fallback); err != nil {
		return false, err
	}
	toNode := basetypes.ToNode{
		NodeKind:   basetypes.KindMethod,
		Name:       spec.name,
		QualName:   qualName,
		PkgName:    spec.packagePath,
		TypeName:   spec.receiverType,
		Language:   spec.language,
		ScopeID:    node.ScopeID,
		ArgCount:   spec.argCount,
		IsResolved: true,
	}
	persisted, err := graph_store.MaterializeResolvedNode(toNode)
	if err != nil {
		return false, err
	}
	if err := graph_store.PopulateNodeScopeContext(ctx.context, registry, persisted, fallback); err != nil {
		return false, err
	}
	persisted.ModuleClass = node.ModuleClass
	persisted.ResolutionState = node.ResolutionState
	persisted.DeclarationOrigin = node.DeclarationOrigin
	persisted.Meta = node.Meta
	persisted.InitID()
	edge.TargetModuleClass = spec.moduleClass
	edge.ResolutionState = basetypes.ResolutionExternal
	edge.Origin = spec.origin
	if err := ensureResolverNode(ctx, r.graph, persisted); err != nil {
		return false, err
	}
	changed := queueResolverRetarget(ctx, edge, persisted.ID)
	if !changed {
		if err := r.graph.PersistEdgeAttributesContext(ctx.context, edge); err != nil {
			return false, err
		}
		return false, nil
	}
	return true, nil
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
