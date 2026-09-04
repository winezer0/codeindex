package calltarget

import (
	"strings"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/langmeta/externalapi"
	"github.com/winezer0/parser/langmeta/stdlib"
)

// resolveUnresolvedMethodCandidates records catalog candidates when a method
// call has a name and arity but its receiver type is not known yet.
func (r *Resolver) resolveUnresolvedMethodCandidates(ctx *ResolverContext, edge *basetypes.Edge, methodName string) (bool, error) {
	if r == nil || ctx == nil || edge == nil || edge.Kind != basetypes.EdgeCalls || methodName == "" {
		return false, nil
	}
	specs := lookupReceiverAPICandidates(edge, methodName)
	if len(specs) == 0 {
		return false, nil
	}
	candidates := make([]*basetypes.Node, 0, len(specs))
	for _, spec := range specs {
		node, err := r.materializeExternalMethodCandidate(ctx, edge, spec)
		if err != nil {
			return false, err
		}
		if node != nil {
			candidates = append(candidates, node)
		}
	}
	if len(candidates) == 0 {
		return false, nil
	}
	matchType, reason := "method_name_arity", "resolve_api_method_name_arity"
	if hasArgTypeEvidence(edge) {
		matchType, reason = "method_name_arity_type", "resolve_api_method_name_arity_type"
	}
	changed := annotateCandidateEvidence(edge, candidates, matchType, reason, "", methodName)
	return changed || len(candidates) > 0, nil
}

func lookupReceiverAPICandidates(edge *basetypes.Edge, methodName string) []resolverMethodSpec {
	if edge == nil || methodName == "" {
		return nil
	}
	language := edgeLanguage(edge)
	if language == "" {
		return nil
	}
	result := make([]resolverMethodSpec, 0)
	seen := make(map[string]struct{})
	add := func(language, packagePath, receiverType, name string, argCount *basetypes.ArityRange, paramTypes []string, module basetypes.ModuleClass, origin string) {
		if packagePath == "" || receiverType == "" || name == "" || !apiArityCompatible(argCount, receiverCallArgCount(edge)) {
			return
		}
		if !apiParamTypesCompatible(paramTypes, edgeArgTypes(edge)) {
			return
		}
		if expected := exactImportPath(edge); expected != "" && packagePath != expected {
			return
		}
		key := language + "\x00" + packagePath + "\x00" + receiverType + "\x00" + name + "\x00" + arityKey(argCount)
		if _, ok := seen[key]; ok {
			return
		}
		seen[key] = struct{}{}
		result = append(result, resolverMethodSpec{language: language, packagePath: packagePath, receiverType: receiverType, name: name, argCount: argCount, paramTypes: append([]string(nil), paramTypes...), moduleClass: module, origin: origin})
	}
	for _, method := range stdlib.LookupReceiverMethodsByName(language, methodName) {
		add(method.Language, method.PackagePath, method.ReceiverType, method.Name, method.ArgCount, method.ParamTypes, basetypes.ModuleStandardLibrary, basetypes.OriginASTInferred)
	}
	for _, method := range externalapi.LookupReceiverMethodsByName(language, methodName) {
		add(method.Language, method.PackagePath, method.ReceiverType, method.Name, method.ArgCount, method.ParamTypes, basetypes.ModuleDependency, basetypes.OriginASTInferred)
	}
	return result
}

func arityKey(value *basetypes.ArityRange) string {
	if value == nil {
		return ""
	}
	return value.String()
}

func (r *Resolver) materializeExternalMethodCandidate(ctx *ResolverContext, edge *basetypes.Edge, spec resolverMethodSpec) (*basetypes.Node, error) {
	if r == nil || r.graph == nil || ctx == nil || edge == nil || spec.packagePath == "" || spec.receiverType == "" || spec.name == "" {
		return nil, nil
	}
	fallback := ctx.nodeByID[edge.From]
	if fallback == nil {
		var err error
		fallback, err = graph_store.ReadNodeStrict(ctx.context, r.graph, edge.From)
		if err != nil {
			return nil, err
		}
	}
	node := &basetypes.Node{
		Kind: basetypes.KindMethod, Name: spec.name,
		QualName: spec.packagePath + "." + spec.receiverType + "." + spec.name,
		PkgName:  spec.packagePath, TypeName: spec.receiverType, Language: spec.language,
		ModuleClass: spec.moduleClass, ResolutionState: basetypes.ResolutionExternal,
		DeclarationOrigin: basetypes.DeclarationSynthetic,
		Meta:              syntheticNodeMeta(map[string]any{basetypes.MetaExternalCall: true, basetypes.MetaCandidate: true}),
	}
	if len(spec.paramTypes) > 0 {
		node.Meta[basetypes.MetaSignature] = spec.name + "(" + strings.Join(spec.paramTypes, ", ") + ")"
	}
	if fallback != nil {
		node.ScopeID, node.WorkspaceID, node.RepoPrefix, node.ProjectID = fallback.ScopeID, fallback.WorkspaceID, fallback.RepoPrefix, fallback.ProjectID
	}
	registry, _ := r.graph.(graph_store.ScopeRegistry)
	if err := graph_store.PopulateNodeScopeContext(ctx.context, registry, node, fallback); err != nil {
		return nil, err
	}
	toNode := basetypes.ToNode{NodeKind: basetypes.KindMethod, Name: spec.name, QualName: node.QualName, PkgName: spec.packagePath, TypeName: spec.receiverType, Language: spec.language, ScopeID: node.ScopeID, ArgCount: spec.argCount, IsResolved: true}
	persisted, err := graph_store.MaterializeResolvedNode(toNode)
	if err != nil {
		return nil, err
	}
	persisted.ModuleClass, persisted.ResolutionState, persisted.DeclarationOrigin, persisted.Meta = node.ModuleClass, node.ResolutionState, node.DeclarationOrigin, node.Meta
	if err := graph_store.PopulateNodeScopeContext(ctx.context, registry, persisted, fallback); err != nil {
		return nil, err
	}
	persisted.InitNodeID()
	if err := ensureResolverNode(ctx, r.graph, persisted); err != nil {
		return nil, err
	}
	return persisted, nil
}
