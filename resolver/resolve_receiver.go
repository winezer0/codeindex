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
	if candidate, origin := receiverCandidateDecision(ctx, candidates, receiverType, e); candidate != nil {
		queueResolverRetarget(ctx, e, candidate.ID)
		e.Origin = origin
		return true, nil
	}
	if spec, ok := lookupReceiverAPI(e, receiverType, methodName); ok {
		return r.resolveExternalMethod(ctx, e, spec)
	}
	if spec, ok := builtinMethod(receiverType, methodName, e); ok {
		return r.resolveBuiltinMethod(ctx, e, receiverType, methodName, spec)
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
		return r.inferFactoryReceiverType(ctx, e, methodName)
	}
	if typeName := r.localTypedAsType(ctx, local.ID); typeName != "" {
		if importPath := r.inferReceiverImportPath(ctx, e, typeName, methodName); importPath != "" {
			markResolvedImportPath(e, importPath)
		}
		return typeName
	}
	if typeName := r.localConstructorType(ctx, e, local); typeName != "" {
		return typeName
	}
	return r.inferFactoryReceiverType(ctx, e, methodName)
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

// localTypedAsType reads the type name from the local variable's typed_as edge.
func (r *Resolver) localTypedAsType(ctx *ResolverContext, localID string) string {
	for _, edge := range ctx.outEdgesByNode[localID] {
		if edge == nil || edge.Kind != basetypes.EdgeTypedAs {
			continue
		}
		typeName := typeNameFromEdgeTarget(ctx, edge.To)
		if typeName == "" {
			continue
		}
		if typeName == "pointer" {
			if composed := composedTypeName(ctx, edge.To, edge); composed != "" {
				return composed
			}
		}
		return typeName
	}
	return ""
}

func composedTypeName(ctx *ResolverContext, typeID string, typedAs *basetypes.Edge) string {
	if ctx == nil || typedAs == nil {
		return ""
	}
	for _, edge := range ctx.outEdgesByNode[typeID] {
		if edge == nil || edge.Kind != basetypes.EdgeComposes {
			continue
		}
		if target := resolveCompositionTargetNode(ctx, edge); target != nil {
			return typeNameFromNode(target)
		}
	}
	return ""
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
			importPath = basetypes.ParseUnifiedNodeID(candidate.To).PkgName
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
	if candidate, origin := receiverCandidateDecision(ctx, candidates, receiverType, e); candidate != nil {
		queueResolverRetarget(ctx, e, candidate.ID)
		e.Origin = origin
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

func receiverMatchedCandidate(ctx *ResolverContext, candidates []*basetypes.Node, receiverType string, edge *basetypes.Edge) *basetypes.Node {
	candidate, origin := receiverCandidateDecision(ctx, candidates, receiverType, edge)
	if origin != basetypes.OriginASTResolved {
		return nil
	}
	return candidate
}

func receiverCandidateDecision(ctx *ResolverContext, candidates []*basetypes.Node, receiverType string, edge *basetypes.Edge) (*basetypes.Node, string) {
	var best *basetypes.Node
	bestRank := int(^uint(0) >> 1)
	bestOrigin := ""
	ambiguous := false
	allowWeak := uniqueWeakReceiverCandidate(ctx, candidates, receiverType, edge)
	for _, c := range candidates {
		if c == nil || c.Kind != basetypes.KindMethod {
			continue
		}
		rank, origin, ok := receiverCandidateRank(ctx, c, receiverType, edge, allowWeak)
		if ok && rank < bestRank {
			best = c
			bestRank = rank
			bestOrigin = origin
			ambiguous = false
		} else if ok && rank == bestRank && best != nil && c.ID != best.ID {
			ambiguous = true
		}
	}
	if ambiguous {
		return nil, ""
	}
	return best, bestOrigin
}

func receiverCandidateRank(ctx *ResolverContext, candidate *basetypes.Node, receiverType string, edge *basetypes.Edge, allowWeak bool) (int, string, bool) {
	if candidate == nil {
		return 0, "", false
	}
	candidateType := simpleTypeName(candidate.TypeName)
	receiverType = simpleTypeName(receiverType)
	if candidateType == "" || receiverType == "" {
		return 0, "", false
	}
	if candidateType == receiverType {
		if receiverCandidateScopeMatches(ctx, edge, candidate, receiverType) {
			return 0, basetypes.OriginASTResolved, true
		}
		if allowWeak {
			return 1000, basetypes.OriginASTInferred, true
		}
		return 0, "", false
	}
	if depth, ok := ctx.promotedMethodDepth(edge, receiverType, candidate); ok {
		// The concrete embedding path already proves the candidate's package
		// identity. Reapplying caller-package filtering would reject valid
		// cross-package promotion.
		return depth, basetypes.OriginASTResolved, true
	}
	// An explicit inheritance edge is stronger than incomplete package
	// metadata. The graph already proves this candidate belongs to the
	// receiver's type hierarchy, so do not discard it merely because the
	// parent node comes from another package or an older record lacks scope.
	if receiverHasAncestor(ctx, receiverType, candidateType, map[string]bool{}) {
		return 1000, basetypes.OriginASTResolved, true
	}
	return 0, "", false
}

func uniqueWeakReceiverCandidate(ctx *ResolverContext, candidates []*basetypes.Node, receiverType string, edge *basetypes.Edge) bool {
	if ctx == nil || edge == nil || receiverType == "" || qualifiedReceiverPackage(receiverType) != "" {
		return false
	}
	caller := ctx.nodeByID[edge.From]
	if caller == nil || caller.ScopeID != "" || pkgName(caller) != "" {
		return false
	}
	count := 0
	for _, candidate := range candidates {
		if candidate != nil && candidate.Kind == basetypes.KindMethod &&
			simpleTypeName(candidate.TypeName) == simpleTypeName(receiverType) {
			count++
		}
	}
	return count == 1
}

func receiverCandidateScopeMatches(ctx *ResolverContext, edge *basetypes.Edge, candidate *basetypes.Node, receiverType string) bool {
	if ctx == nil || edge == nil || candidate == nil {
		return false
	}
	rawReceiverType := receiverType
	if edge.Meta != nil {
		if raw, ok := edge.Meta[basetypes.MetaReceiverType].(string); ok && raw != "" {
			rawReceiverType = raw
		}
	}
	caller := ctx.nodeByID[edge.From]
	if caller == nil {
		qualifier := qualifiedReceiverPackage(rawReceiverType)
		candidatePkg := pkgName(candidate)
		return qualifier != "" && candidatePkg != "" &&
			(candidatePkg == qualifier || strings.HasSuffix(candidatePkg, "."+qualifier))
	}
	if qualifier := qualifiedReceiverPackage(rawReceiverType); qualifier != "" {
		candidatePkg := pkgName(candidate)
		if candidatePkg != "" {
			return candidatePkg == qualifier || strings.HasSuffix(candidatePkg, "."+qualifier)
		}
	}
	if caller.ScopeID != "" {
		// A complete caller scope must match a complete candidate scope.
		return candidate.ScopeID != "" && caller.ScopeID == candidate.ScopeID
	}
	callerPkg := pkgName(caller)
	if callerPkg != "" {
		candidatePkg := pkgName(candidate)
		return candidatePkg != "" && callerPkg == candidatePkg
	}
	// Without scope or package identity, the receiver type alone is not enough
	// to confirm a method target. The caller keeps candidate evidence instead.
	return false
}

func qualifiedReceiverPackage(receiverType string) string {
	if index := strings.LastIndex(receiverType, "::"); index > 0 {
		return receiverType[:index]
	}
	if index := strings.LastIndex(receiverType, "."); index > 0 {
		return receiverType[:index]
	}
	return ""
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
	qualName := spec.pkgName + "." + receiverType + "." + methodName
	if strings.HasSuffix(spec.pkgName, "."+receiverType) {
		qualName = spec.pkgName + "." + methodName
	}
	toNode := basetypes.ToNode{
		NodeKind:   basetypes.KindMethod,
		Name:       methodName,
		QualName:   qualName,
		PkgName:    spec.pkgName,
		TypeName:   receiverType,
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
			ID:        nodeID,
			Kind:      basetypes.KindMethod,
			Name:      methodName,
			QualName:  toNode.QualName,
			FilePath:  toNode.FilePath,
			StartLine: toNode.StartLine,
			StartCol:  toNode.StartCol,
			PkgName:   spec.pkgName,
			TypeName:  receiverType,
			Language:  language,
			Ecosys:    toNode.Ecosys,
			ArgCount:  toNode.ArgCount,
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
	queueResolverRetarget(ctx, e, nodeID)
	e.Origin = basetypes.OriginASTResolved
	ctx.nodeByID[nodeID] = &basetypes.Node{ID: nodeID, Kind: basetypes.KindMethod, Name: methodName, QualName: qualName, PkgName: spec.pkgName, TypeName: receiverType, Language: language, ScopeID: toNode.ScopeID}
	return true, nil
}

// resolveUnmatchedReceiverCall records receiver evidence without materializing an unconfirmed target.
func (r *Resolver) resolveUnmatchedReceiverCall(ctx *ResolverContext, e *basetypes.Edge, tn basetypes.ToNode, methodName string) (bool, error) {
	receiverType := edgeReceiverType(e)
	if receiverType == "" || methodName == "" {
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
