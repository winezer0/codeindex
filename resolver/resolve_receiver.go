package resolver

import (
	"strings"

	"github.com/winezer0/codeindex/resolver/resolution"
	"github.com/winezer0/parser/basetypes"
)

func (r *Resolver) resolveReceiverCall(ctx *ResolverContext, request resolution.Request, methodName string) (bool, error) {
	e := request.Edge
	receiverType := request.Receiver.TypeName
	mode := receiverConstraintModeFor(ctx, e)
	if receiverType != "" && receiverTypeIsInterface(ctx, e) {
		if candidate := interfaceReceiverCandidate(ctx, e, methodName); candidate != nil {
			queueResolverRetarget(ctx, e, candidate.ID)
			return applyResolvedDecision(e, candidate, basetypes.EvidenceReceiverType|basetypes.EvidenceTypeInference, basetypes.OriginASTResolved, "interface_receiver"), nil
		}
	}
	if receiverType != "" && mode != receiverConstraintHard {
		if spec, ok := lookupReceiverAPI(e, receiverType, methodName); ok && spec.moduleClass == basetypes.ModuleStandardLibrary {
			return r.resolveExternalMethod(ctx, e, spec)
		}
	}
	if receiverType != "" && mode != receiverConstraintHard {
		return false, nil
	}
	if receiverType == "" {
		receiverType = r.inferReceiverVariableType(ctx, e, methodName)
	}
	if receiverType == "" || methodName == "" {
		return false, nil
	}
	// A confirmed standard-library receiver is authoritative. Resolve it
	// before local same-name candidates so a project type cannot shadow it.
	if spec, ok := builtinMethod(receiverType, methodName, e); ok {
		return r.resolveBuiltinMethod(ctx, e, receiverType, methodName, spec)
	}
	if spec, ok := lookupReceiverAPI(e, receiverType, methodName); ok && spec.moduleClass == basetypes.ModuleStandardLibrary {
		return r.resolveExternalMethod(ctx, e, spec)
	}
	candidates := filterCallCandidates(ctx, e, ctx.nodesByName[methodName], languageHint(e, r.callerNode(ctx, e)))
	if candidate, origin := receiverCandidateDecision(ctx, candidates, receiverType, e); candidate != nil {
		queueResolverRetarget(ctx, e, candidate.ID)
		return applyResolvedDecision(e, candidate, basetypes.EvidenceReceiverType, origin, "typed_receiver"), nil
	}
	if spec, ok := lookupReceiverAPI(e, receiverType, methodName); ok {
		return r.resolveExternalMethod(ctx, e, spec)
	}
	return false, nil
}

func interfaceReceiverCandidate(ctx *ResolverContext, edge *basetypes.Edge, methodName string) *basetypes.Node {
	if ctx == nil || edge == nil || methodName == "" {
		return nil
	}
	receiverType := simpleTypeName(edgeReceiverType(edge))
	qualifiedPackage := ""
	if edge.Meta != nil {
		if raw, ok := edge.Meta[basetypes.MetaReceiverType].(string); ok {
			qualifiedPackage = qualifiedReceiverPackage(raw)
		}
	}
	var matches []*basetypes.Node
	for _, candidate := range ctx.nodesByName[methodName] {
		if candidate == nil || candidate.Kind != basetypes.KindMethod || simpleTypeName(candidate.TypeName) != receiverType {
			continue
		}
		if qualifiedPackage != "" && candidate.PkgName != "" &&
			candidate.PkgName != qualifiedPackage && !strings.HasSuffix(candidate.PkgName, "."+qualifiedPackage) {
			continue
		}
		matches = append(matches, candidate)
	}
	if len(matches) == 1 {
		return matches[0]
	}
	return nil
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

func receiverEvidenceSource(e *basetypes.Edge) string {
	if e != nil && e.Meta != nil {
		if evidence, ok := e.Meta[basetypes.MetaReceiverEvidence].(string); ok {
			switch strings.TrimSpace(evidence) {
			case basetypes.ReceiverEvidenceExplicit, basetypes.ReceiverEvidenceTyped, basetypes.ReceiverEvidenceNone:
				return strings.TrimSpace(evidence)
			}
		}
		if source, ok := e.Meta[basetypes.MetaReceiverTypeSource].(string); ok && strings.TrimSpace(source) != "" {
			switch strings.TrimSpace(source) {
			case basetypes.ReceiverEvidenceExplicitAnnotation:
				return basetypes.ReceiverEvidenceExplicit
			case basetypes.ReceiverEvidenceTypedBinding:
				return basetypes.ReceiverEvidenceTyped
			default:
				return basetypes.ReceiverEvidenceNone
			}
		}
	}
	return basetypes.ReceiverEvidenceNone
}

func receiverConstraintIsStrong(e *basetypes.Edge) bool {
	return receiverConstraintModeOf(e) == receiverConstraintHard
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
		return applyResolvedDecision(e, candidate, basetypes.EvidenceReceiverType, origin, "implicit_receiver")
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

// resolveUnmatchedReceiverCall records receiver evidence without materializing an unconfirmed target.
func (r *Resolver) resolveUnmatchedReceiverCall(ctx *ResolverContext, e *basetypes.Edge, tn basetypes.ToNode, methodName string) (bool, error) {
	receiverType := edgeReceiverType(e)
	if receiverType == "" || methodName == "" || receiverConstraintModeFor(ctx, e) == receiverConstraintInactive {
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
