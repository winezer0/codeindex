package resolver

import (
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/langmeta/builtin"
	"strings"
)

type builtinMethodSpec struct {
	pkgName string
	name    string
}

func (r *Resolver) resolveReceiverCall(ctx *ResolverContext, e *basetypes.Edge, methodName string) (bool, error) {
	receiverType := edgeReceiverType(e)
	if receiverType == "" {
		receiverType = r.inferReceiverVariableType(ctx, e, methodName)
	}
	if receiverType == "" || methodName == "" {
		return false, nil
	}
	candidates := filterCallCandidates(ctx, e, ctx.nodesByName[methodName], languageHint(e, r.callerNode(ctx, e)))
	if candidate := receiverMatchedCandidate(ctx, candidates, receiverType); candidate != nil {
		e.To = candidate.ID
		e.Confidence = ConfidenceImportPath
		e.Origin = basetypes.OriginASTResolved
		return true, nil
	}
	if spec, ok := builtinMethod(receiverType, methodName, e); ok {
		return r.resolveBuiltinMethod(ctx, e, receiverType, methodName, spec)
	}
	if spec, ok := externalMethod(receiverType, methodName, e); ok {
		return r.resolveExternalMethod(ctx, e, spec)
	}
	return false, nil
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

// inferReceiverVariableType infers explicit receiver type through local variable definitions in the same function.
func (r *Resolver) inferReceiverVariableType(ctx *ResolverContext, e *basetypes.Edge, methodName string) string {
	receiver := edgeReceiverName(e)
	if receiver == "" {
		return r.inferFactoryReceiverType(ctx, e, methodName)
	}
	local := r.receiverLocalNode(ctx, e, receiver)
	if local == nil {
		return ""
	}
	if typeName := r.localTypedAsType(ctx, local.ID); typeName != "" {
		return typeName
	}
	return r.localConstructorType(ctx, e, local)
}

// edgeReceiverName reads the receiver variable name from a member call.
func edgeReceiverName(e *basetypes.Edge) string {
	if e == nil || e.Meta == nil {
		return ""
	}
	receiver, _ := e.Meta[basetypes.MetaReceiver].(string)
	return strings.TrimSpace(receiver)
}

// receiverLocalNode finds the local variable with the same name as the receiver within the call source function.
func (r *Resolver) receiverLocalNode(ctx *ResolverContext, e *basetypes.Edge, receiver string) *basetypes.Node {
	if r == nil || r.graph == nil || ctx == nil || e == nil || receiver == "" {
		return nil
	}
	var best *basetypes.Node
	bestLine := -1
	for _, edge := range ctx.inEdgesByNode[e.From] {
		node := receiverMemberLocal(ctx, edge, receiver, e)
		if node == nil {
			continue
		}
		line := node.StartLine
		if line <= 0 {
			line = edge.Line
		}
		if best == nil || (line <= e.Line && line > bestLine) {
			best = node
			bestLine = line
		}
	}
	return best
}

// receiverMemberLocal checks whether the member_of inbound edge points to the specified receiver local variable.
func receiverMemberLocal(ctx *ResolverContext, edge *basetypes.Edge, receiver string, call *basetypes.Edge) *basetypes.Node {
	if edge == nil || edge.Kind != basetypes.EdgeMemberOf || edge.From == "" {
		return nil
	}
	node := ctx.nodeByID[edge.From]
	if node == nil || node.Name != receiver || node.FilePath != call.SourceFile {
		return nil
	}
	if node.Kind != basetypes.KindLocal && node.Kind != basetypes.KindVariable {
		return nil
	}
	return node
}

// localTypedAsType reads the type name from the local variable's typed_as edge.
func (r *Resolver) localTypedAsType(ctx *ResolverContext, localID string) string {
	for _, edge := range ctx.outEdgesByNode[localID] {
		if edge == nil || edge.Kind != basetypes.EdgeTypedAs {
			continue
		}
		if typeName := typeNameFromEdgeTarget(ctx, edge.To); typeName != "" {
			return typeName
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

// edgeHasBoolMeta checks whether the edge metadata boolean flag is true.
func edgeHasBoolMeta(edge *basetypes.Edge, key string) bool {
	if edge == nil || edge.Meta == nil {
		return false
	}
	value, _ := edge.Meta[key].(bool)
	return value
}

// resolveImplicitReceiverCall resolves implicit this method calls through the owning type of the call source method.
func (r *Resolver) resolveImplicitReceiverCall(ctx *ResolverContext, e *basetypes.Edge, methodName string) bool {
	receiverType := r.implicitReceiverType(ctx, e)
	if receiverType == "" || methodName == "" {
		return false
	}
	candidates := filterCallCandidates(ctx, e, ctx.nodesByName[methodName], languageHint(e, r.callerNode(ctx, e)))
	if candidate := receiverMatchedCandidate(ctx, candidates, receiverType); candidate != nil {
		e.To = candidate.ID
		e.Confidence = ConfidenceImportPath
		e.Origin = basetypes.OriginASTResolved
		return true
	}
	return false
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

// implicitReceiverType gets the receiver type of the method containing the bare method call.
func (r *Resolver) implicitReceiverType(ctx *ResolverContext, e *basetypes.Edge) string {
	caller := r.callerNode(ctx, e)
	if caller == nil || caller.Kind != basetypes.KindMethod {
		return ""
	}
	if caller.TypeName != "" {
		return simpleTypeName(caller.TypeName)
	}
	return r.memberOwnerType(ctx, caller.ID)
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

func edgeReceiverType(e *basetypes.Edge) string {
	if e == nil || e.Meta == nil {
		return ""
	}
	receiverType, _ := e.Meta[basetypes.MetaReceiverType].(string)
	return simpleTypeName(receiverType)
}

func receiverMatchedCandidate(ctx *ResolverContext, candidates []*basetypes.Node, receiverType string) *basetypes.Node {
	for _, c := range candidates {
		if c == nil || c.Kind != basetypes.KindMethod {
			continue
		}
		if receiverTypeMatches(ctx, c.TypeName, receiverType) {
			return c
		}
	}
	return nil
}

func receiverTypeMatches(ctx *ResolverContext, candidateType string, receiverType string) bool {
	candidateType = simpleTypeName(candidateType)
	receiverType = simpleTypeName(receiverType)
	if candidateType == "" || receiverType == "" {
		return false
	}
	if candidateType == receiverType {
		return true
	}
	return receiverHasAncestor(ctx, receiverType, candidateType, map[string]bool{})
}

func receiverHasAncestor(ctx *ResolverContext, receiverType, candidateType string, seen map[string]bool) bool {
	if ctx == nil || seen[receiverType] {
		return false
	}
	seen[receiverType] = true
	for parent := range ctx.typeParents[receiverType] {
		if parent == candidateType || receiverHasAncestor(ctx, parent, candidateType, seen) {
			return true
		}
	}
	return false
}

func builtinMethod(receiverType string, methodName string, e *basetypes.Edge) (builtinMethodSpec, bool) {
	language := edgeLanguage(e)
	symbol := receiverType + "." + methodName
	if !builtin.IsBuiltin(language, symbol) {
		return builtinMethodSpec{}, false
	}
	if pkgName := builtinReceiverPkgName(receiverType, language); pkgName != "" {
		return builtinMethodSpec{pkgName: pkgName, name: symbol}, true
	}
	return builtinMethodSpec{pkgName: receiverType, name: symbol}, true
}

func builtinReceiverPkgName(receiverType string, language string) string {
	if receiverType == "Runtime" && (language == basetypes.LanguageJava || language == basetypes.LanguageKotlin) {
		return "java.lang.Runtime"
	}
	return ""
}

func (r *Resolver) resolveBuiltinMethod(ctx *ResolverContext, e *basetypes.Edge, receiverType string, methodName string, spec builtinMethodSpec) (bool, error) {
	language := edgeLanguage(e)
	toNode := basetypes.ToNode{
		NodeKind:   basetypes.KindMethod,
		Name:       spec.name,
		PkgName:    spec.pkgName,
		TypeName:   receiverType,
		Method:     methodName,
		Language:   language,
		IsResolved: true,
	}
	fallback := ctx.nodeByID[e.From]
	if fallback == nil {
		var err error
		fallback, err = graph_store.ReadNodeStrict(ctx.context, r.graph, e.From)
		if err != nil {
			return false, err
		}
	}
	// Builtin methods keep their canonical package identity. Only inherit the
	// caller scope here; inheriting the caller package would change IDs such as
	// java.lang.Runtime.exec and defeat the builtin-method split.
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
	if r.matchBuiltinCall(ctx, e, language, spec.pkgName, methodName, receiverType) {
		return true, nil
	}
	nodeID := toNode.ToNodeID()
	if ctx.nodeByID[nodeID] == nil {
		node := &basetypes.Node{
			ID:       nodeID,
			Kind:     basetypes.KindMethod,
			Name:     spec.name,
			PkgName:  spec.pkgName,
			TypeName: receiverType,
			Language: language,
			Meta: syntheticNodeMeta(basetypes.SourceStd, map[string]any{
				basetypes.MetaBuiltin: true,
			}),
		}
		registry, _ := r.graph.(graph_store.ScopeRegistry)
		if err := graph_store.PopulateNodeScopeContext(ctx.context, registry, node, fallback); err != nil {
			return false, err
		}
		// Node has no separate Method field. Keep the method identity from the
		// complete ToNode instead of regenerating an ID from Node fields.
		toNode.ScopeID = node.ScopeID
		node.ID = toNode.ToNodeID()
		if err := r.graph.AddNodeContext(ctx.context, node); err != nil {
			return false, err
		}
		nodeID = node.ID
	}
	e.To = nodeID
	e.Confidence = ConfidenceReceiverType
	e.Origin = basetypes.OriginASTResolved
	ctx.nodeByID[nodeID] = &basetypes.Node{ID: nodeID, Kind: basetypes.KindMethod, Name: spec.name, PkgName: spec.pkgName, TypeName: receiverType, Language: language, ScopeID: toNode.ScopeID}
	return true, nil
}

// resolveUnmatchedReceiverCall generates a weak synthetic target for receiver calls that cannot be bound to a local type or builtin.
func (r *Resolver) resolveUnmatchedReceiverCall(ctx *ResolverContext, e *basetypes.Edge, tn basetypes.ToNode, methodName string) (bool, error) {
	receiverType := edgeReceiverType(e)
	if receiverType == "" || methodName == "" {
		return false, nil
	}
	pkgName := tn.PkgName
	if pkgName == "" || pkgName == "*" {
		pkgName = receiverType
	}
	language := tn.Language
	if language == "" {
		if caller := ctx.nodeByID[e.From]; caller != nil {
			language = caller.Language
		}
	}
	toNode := basetypes.ToNode{
		NodeKind:   basetypes.KindMethod,
		Name:       methodName,
		TypeName:   receiverType,
		Method:     methodName,
		PkgName:    pkgName,
		Language:   language,
		ArgCount:   tn.ArgCount,
		IsResolved: true,
	}
	fallback := ctx.nodeByID[e.From]
	inheritSyntheticNodeContext(&toNode, &language, fallback)
	nodeID := toNode.ToNodeID()
	if ctx.nodeByID[nodeID] == nil {
		node := &basetypes.Node{
			ID:       nodeID,
			Kind:     basetypes.KindMethod,
			Name:     methodName,
			TypeName: receiverType,
			PkgName:  pkgName,
			Language: language,
			Meta: syntheticNodeMeta(basetypes.SourceUnknown, map[string]any{
				basetypes.MetaSynthetic: true,
			}),
		}
		registry, _ := r.graph.(graph_store.ScopeRegistry)
		if err := graph_store.PopulateNodeScopeContext(ctx.context, registry, node, fallback); err != nil {
			return false, err
		}
		toNode.ScopeID = node.ScopeID
		node.ID = toNode.ToNodeID()
		if err := r.graph.AddNodeContext(ctx.context, node); err != nil {
			return false, err
		}
		nodeID = node.ID
	}
	e.To = nodeID
	e.Source = basetypes.SourceUnknown
	e.Confidence = ConfidenceSpeculative
	e.Origin = basetypes.OriginASTInferred
	ctx.nodeByID[nodeID] = &basetypes.Node{ID: nodeID, Kind: basetypes.KindMethod, Name: methodName, TypeName: receiverType, PkgName: pkgName, Language: language, ScopeID: toNode.ScopeID}
	return true, nil
}

func edgeLanguage(e *basetypes.Edge) string {
	if e == nil {
		return ""
	}
	tn := basetypes.ParseUnifiedNodeID(e.To)
	if tn.Language != "" {
		return tn.Language
	}
	return ""
}

func simpleTypeName(name string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		return ""
	}
	if idx := strings.LastIndex(name, "."); idx >= 0 {
		name = name[idx+1:]
	}
	if idx := strings.LastIndex(name, "::"); idx >= 0 {
		name = name[idx+2:]
	}
	return strings.TrimSpace(name)
}
