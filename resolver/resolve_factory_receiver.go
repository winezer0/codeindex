package resolver

import (
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

type externalMethodSpec struct {
	pkgName      string
	receiverType string
	methodName   string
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
	types := make(map[string]struct{})
	for _, ownerEdge := range ctx.inEdgesByNode[caller.ID] {
		if ownerEdge == nil || ownerEdge.Kind != basetypes.EdgeMemberOf {
			continue
		}
		local := ctx.nodeByID[ownerEdge.From]
		if !receiverLocalInCall(local, call) {
			continue
		}
		for _, binding := range ctx.inEdgesByNode[local.ID] {
			if !isPriorReturnsTo(binding, call) {
				continue
			}
			callee := r.returnsToCallee(ctx, binding)
			receiverType, ok := factoryReturnType(callee, call)
			if !ok {
				continue
			}
			if _, ok := externalMethod(receiverType, methodName, call); ok {
				types[receiverType] = struct{}{}
			}
		}
	}
	if len(types) != 1 {
		return ""
	}
	for receiverType := range types {
		return receiverType
	}
	return ""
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
	}
	return nil
}

// factoryReturnType returns the known receiver type produced by an external factory.
func factoryReturnType(callee *basetypes.Node, call *basetypes.Edge) (string, bool) {
	if callee == nil || call == nil || callee.Language != basetypes.LanguageGo {
		return "", false
	}
	if callee.PkgName == "database/sql" && callee.Name == "Open" {
		return "DB", true
	}
	return "", false
}

// externalMethod identifies external methods whose receiver type is known to the resolver.
func externalMethod(receiverType, methodName string, edge *basetypes.Edge) (externalMethodSpec, bool) {
	if edge == nil || edgeLanguage(edge) != basetypes.LanguageGo {
		return externalMethodSpec{}, false
	}
	if receiverType == "DB" && methodName == "QueryContext" {
		return externalMethodSpec{
			pkgName:      "database/sql",
			receiverType: "DB",
			methodName:   methodName,
		}, true
	}
	return externalMethodSpec{}, false
}

// resolveExternalMethod creates a canonical external method node for a typed receiver.
func (r *Resolver) resolveExternalMethod(ctx *ResolverContext, edge *basetypes.Edge, spec externalMethodSpec) (bool, error) {
	if r == nil || r.graph == nil || edge == nil || spec.pkgName == "" || spec.methodName == "" {
		return false, nil
	}
	qualName := spec.pkgName + "." + spec.receiverType + "." + spec.methodName
	node := &basetypes.Node{
		Kind:     basetypes.KindMethod,
		Name:     spec.methodName,
		QualName: qualName,
		PkgName:  spec.pkgName,
		TypeName: spec.receiverType,
		Language: basetypes.LanguageGo,
		Source:   basetypes.SourceStd,
		Meta:     syntheticNodeMeta(basetypes.SourceStd, map[string]any{"external_call": true}),
	}
	fallback := ctx.nodeByID[edge.From]
	if fallback != nil {
		node.ScopeID = fallback.ScopeID
	}
	registry, _ := r.graph.(graph_store.ScopeRegistry)
	if err := graph_store.PopulateNodeScopeContext(ctx.context, registry, node, fallback); err != nil {
		return false, err
	}
	toNode := basetypes.ToNode{
		NodeKind:   basetypes.KindMethod,
		Name:       spec.methodName,
		QualName:   qualName,
		PkgName:    spec.pkgName,
		TypeName:   spec.receiverType,
		Method:     spec.methodName,
		Language:   basetypes.LanguageGo,
		ScopeID:    node.ScopeID,
		IsResolved: true,
	}
	node.ID = toNode.ToNodeID()
	if ctx.nodeByID[node.ID] == nil {
		if err := r.graph.AddNodeContext(ctx.context, node); err != nil {
			return false, err
		}
		ctx.nodeByID[node.ID] = node
	}
	edge.To = node.ID
	edge.Source = basetypes.SourceStd
	edge.Confidence = ConfidenceReceiverType
	edge.Origin = basetypes.OriginASTResolved
	return true, nil
}
