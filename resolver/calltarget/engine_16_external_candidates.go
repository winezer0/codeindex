package calltarget

import (
	"sort"
	"strings"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/resolver/resolution"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/langmeta/externalapi"
	"github.com/winezer0/parser/langmeta/stdlib"
)

const maxCatalogFunctionCandidates = resolution.DefaultCandidateLimit

type rankedFunctionSpec struct {
	function stdlib.Function
	rank     int
}

// resolveUnresolvedFunctionCandidates records bounded catalog candidates for an unqualified function call.
func (r *Resolver) resolveUnresolvedFunctionCandidates(ctx *ResolverContext, edge *basetypes.Edge, functionName string) (bool, error) {
	if r == nil || ctx == nil || edge == nil || edge.Kind != basetypes.EdgeCalls || functionName == "" {
		return false, nil
	}
	specs := rankFunctionCandidates(edge, stdlib.FindFunctionCandidatesByName(edgeLanguage(edge), functionName))
	if len(specs) == 0 {
		return false, nil
	}
	inputs := make([]resolution.Candidate, 0, len(specs))
	for _, spec := range specs {
		node, err := r.materializeExternalFunctionCandidate(ctx, edge, spec.function)
		if err != nil {
			return false, err
		}
		if node != nil {
			inputs = append(inputs, resolution.Candidate{Node: node, Rank: spec.rank, MatchType: basetypes.CandidateMatchFunctionNameArity, Reason: basetypes.ResolverReasonAPIFunctionNameArity})
		}
	}
	if len(inputs) == 0 {
		return false, nil
	}
	return annotateRankedCandidateEvidence(edge, inputs, basetypes.ResolverReasonAPIFunctionNameArity), nil
}

// rankFunctionCandidates filters incompatible arities and orders stronger call-shape matches first.
func rankFunctionCandidates(edge *basetypes.Edge, candidates []stdlib.FunctionCandidate) []rankedFunctionSpec {
	result := make([]rankedFunctionSpec, 0, len(candidates))
	for _, candidate := range candidates {
		function := candidate.Function
		if !apiArityCompatible(function.ArgCount, edge.ArgCount) {
			continue
		}
		rank := 10
		if function.ArgCount != nil && edge.ArgCount != nil {
			rank += 20
			if function.ArgCount.IsExact() && edge.ArgCount.IsExact() && function.ArgCount.String() == edge.ArgCount.String() {
				rank += 10
			}
		}
		result = append(result, rankedFunctionSpec{function: function, rank: rank})
	}
	sort.SliceStable(result, func(i, j int) bool {
		if result[i].rank != result[j].rank {
			return result[i].rank > result[j].rank
		}
		return result[i].function.PackagePath < result[j].function.PackagePath
	})
	return result
}

// structuralCandidateRank orders candidates by call-site evidence without changing confidence.
func structuralCandidateRank(edge *basetypes.Edge, candidate *basetypes.Node, importPath string) int {
	if edge == nil || candidate == nil {
		return 0
	}
	rank := 0
	if language := edgeLanguage(edge); language != "" && candidate.Language == language {
		rank += 10
	}
	expectedPath := strings.TrimSpace(importPath)
	if expectedPath == "" {
		expectedPath = exactImportPath(edge)
	}
	if expectedPath != "" && candidate.PkgName == expectedPath {
		rank += 100
	}
	if receiver := simpleTypeName(edgeReceiverType(edge)); receiver != "" && receiver == simpleTypeName(candidate.TypeName) {
		rank += 80
	}
	if edge.ArgCount != nil && candidate.ArgCount != nil && candidate.ArgCount.Intersects(*edge.ArgCount) {
		rank += 20
	}
	return rank
}

// materializeExternalFunctionCandidate persists a candidate node without confirming the call edge.
func (r *Resolver) materializeExternalFunctionCandidate(ctx *ResolverContext, edge *basetypes.Edge, function stdlib.Function) (*basetypes.Node, error) {
	if r == nil || r.graph == nil || ctx == nil || edge == nil || function.PackagePath == "" || function.Name == "" {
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
	toNode := basetypes.ToNode{
		NodeKind: function.Kind, Name: function.Name, PkgName: function.PackagePath,
		QualName: basetypes.BuildCanonicalQualName(function.Language, function.PackagePath, "", function.Name, function.Kind),
		Language: function.Language, ArgCount: function.ArgCount, IsResolved: true,
	}
	if fallback != nil {
		toNode.ScopeID = fallback.ScopeID
	}
	persisted, err := graph_store.MaterializeExternalNode(toNode)
	if err != nil {
		return nil, err
	}
	persisted.ModuleClass = basetypes.ModuleStandardLibrary
	persisted.ResolutionState = basetypes.ResolutionExternal
	persisted.DeclarationOrigin = basetypes.DeclarationSynthetic
	persisted.Meta = syntheticNodeMeta(map[string]any{basetypes.MetaExternalCall: true, basetypes.MetaCandidate: true})
	registry, _ := r.graph.(graph_store.ScopeRegistry)
	if err := graph_store.PopulateNodeScopeContext(ctx.context, registry, persisted, fallback); err != nil {
		return nil, err
	}
	persisted.InitNodeID()
	if err := ensureResolverNode(ctx, r.graph, persisted); err != nil {
		return nil, err
	}
	return persisted, nil
}

// selectImportBindingAt returns the highest-priority binding visible at a source position.
func selectImportBindingAt(bindings []graph_store.ImportBinding, line, column int) (graph_store.ImportBinding, bool) {
	var best graph_store.ImportBinding
	found := false
	for _, binding := range bindings {
		if !importBindingVisibleAt(binding, line, column) {
			continue
		}
		comparison := compareImportBindingPriority(binding, best)
		if found && comparison < 0 {
			continue
		}
		if found && comparison == 0 && importBindingsConflict(best, binding) {
			return graph_store.ImportBinding{}, false
		}
		best, found = binding, true
	}
	return best, found
}

// importBindingVisibleAt reports whether a binding precedes a source position.
func importBindingVisibleAt(binding graph_store.ImportBinding, line, column int) bool {
	if binding.ResolutionSource == basetypes.ImportBindingSourceUserConfig || line <= 0 {
		return true
	}
	if binding.StartLine != line {
		return binding.StartLine < line
	}
	return column <= 0 || binding.StartCol <= column
}

// compareImportBindingPriority orders configuration and source occurrence precedence.
func compareImportBindingPriority(left, right graph_store.ImportBinding) int {
	leftConfigured := left.ResolutionSource == basetypes.ImportBindingSourceUserConfig
	rightConfigured := right.ResolutionSource == basetypes.ImportBindingSourceUserConfig
	if leftConfigured != rightConfigured {
		if leftConfigured {
			return 1
		}
		return -1
	}
	leftPosition := [3]int{left.StartLine, left.StartCol, left.BindingOrdinal}
	rightPosition := [3]int{right.StartLine, right.StartCol, right.BindingOrdinal}
	for index := range leftPosition {
		if leftPosition[index] > rightPosition[index] {
			return 1
		}
		if leftPosition[index] < rightPosition[index] {
			return -1
		}
	}
	return 0
}

// importBindingsConflict reports whether equal-position bindings identify different targets.
func importBindingsConflict(left, right graph_store.ImportBinding) bool {
	return left.ImportPath != right.ImportPath || left.ImportedName != right.ImportedName || left.TargetUnitID != right.TargetUnitID
}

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
	matchType, reason := basetypes.CandidateMatchMethodNameArity, basetypes.ResolverReasonAPIMethodNameArity
	if hasArgTypeEvidence(edge) {
		matchType, reason = basetypes.CandidateMatchMethodNameArityArgTypes, basetypes.ResolverReasonAPIMethodNameArityArgTypes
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
	for _, candidate := range stdlib.FindReceiverMethodCandidatesByName(language, methodName) {
		method := candidate.Method
		add(method.Language, method.PackagePath, method.ReceiverType, method.Name, method.ArgCount, method.ParamTypes, basetypes.ModuleStandardLibrary, basetypes.OriginASTInferred)
	}
	for _, candidate := range externalapi.FindReceiverMethodCandidatesByName(language, methodName) {
		method := candidate.Method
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
		QualName: basetypes.BuildCanonicalQualName(spec.language, spec.packagePath, spec.receiverType, spec.name, basetypes.KindMethod),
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
	persisted, err := graph_store.MaterializeExternalNode(toNode)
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
