// Final resolution decisions, evidence promotion, and candidate constraints.
package calltarget

import (
	"context"
	"path"
	"sort"
	"strconv"
	"strings"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/graph/repoutils"
	"github.com/winezer0/codeindex/resolver/callresolution"
	"github.com/winezer0/codeindex/resolver/resolution"
	"github.com/winezer0/parser/basetypes"
)

// concreteCallHasStructuralEvidence checks receiver evidence before promotion.
func concreteCallHasStructuralEvidence(ctx *ResolverContext, edge *basetypes.Edge, target *basetypes.Node) bool {
	if ctx == nil || edge == nil || target == nil || target.Kind != basetypes.KindMethod || target.FilePath == "" {
		return false
	}
	caller := ctx.nodeByID[edge.From]
	if caller == nil || caller.ScopeID == "" || target.ScopeID == "" || caller.ScopeID != target.ScopeID {
		return false
	}
	receiverType := edgeReceiverType(edge)
	if receiverType != "" {
		_, _, ok := receiverCandidateRank(ctx, target, receiverType, edge)
		return ok
	}
	if caller.Kind != basetypes.KindMethod || caller.TypeName == "" {
		return false
	}
	callerType := simpleTypeName(caller.TypeName)
	_, _, ok := receiverCandidateRank(ctx, target, callerType, edge)
	return ok
}

// sortResolverContext makes candidate selection independent of graph storage iteration order.
func sortResolverContext(ctx *ResolverContext) {
	if ctx == nil {
		return
	}
	for name := range ctx.nodesByName {
		sortResolverNodes(ctx.nodesByName[name])
	}
	for dir := range ctx.dirIndex {
		sortResolverNodes(ctx.dirIndex[dir])
	}
	for repo := range ctx.depModuleIndex {
		if len(ctx.depModuleIndex[repo]) < 2 {
			continue
		}
		keys := make(map[*basetypes.Node]string, len(ctx.depModuleIndex[repo]))
		for _, entry := range ctx.depModuleIndex[repo] {
			keys[entry.node] = resolverNodeKey(entry.node)
		}
		sort.SliceStable(ctx.depModuleIndex[repo], func(i, j int) bool {
			left, right := ctx.depModuleIndex[repo][i], ctx.depModuleIndex[repo][j]
			if left.modulePath != right.modulePath {
				return left.modulePath < right.modulePath
			}
			return keys[left.node] < keys[right.node]
		})
	}
	// Callsite buckets retain the stable order of their already sorted source edges.
}

// implicitReceiverType gets the receiver type of the method containing the bare method call.
func (r *Resolver) implicitReceiverType(ctx *ResolverContext, e *basetypes.Edge) string {
	caller := r.callerNode(ctx, e)
	if caller == nil {
		return ""
	}
	declaredType := simpleTypeName(caller.TypeName)
	ownerType := ""
	if declaredType == "" {
		ownerType = r.memberOwnerType(ctx, caller.ID)
	}
	return callresolution.InferImplicitReceiverType(caller.Kind, declaredType, ownerType)
}
func (r *Resolver) removeDuplicateResolvedTypeEdge(ctx *ResolverContext, e *basetypes.Edge) bool {
	if e == nil || !isTypeRelationEdge(e.Kind) || !repoutils.IsUnresolvedTarget(e.To) {
		return false
	}
	targetName := typeNameFromEdgeTarget(ctx, e.To)
	if targetName == "" || !r.hasResolvedRelationTarget(ctx, e, targetName) {
		return false
	}
	_, err := r.graph.ApplyEdgeMutationContext(ctx.context, basetypes.EdgeMutation{RemoveKeys: []basetypes.EdgeKey{basetypes.EdgeKeyOf(e)}})
	return err == nil
}
func setResolverReason(edge *basetypes.Edge, reason string) {
	if edge == nil || reason == "" {
		return
	}
	if edge.Meta == nil {
		edge.Meta = make(map[string]any)
	}
	if _, exists := edge.Meta[basetypes.MetaResolverReason]; !exists {
		edge.Meta[basetypes.MetaResolverReason] = reason
	}
}

// declarationArity reads the accepted parameter range from a callable node.
func declarationArity(ctx *ResolverContext, node *basetypes.Node) (basetypes.ArityRange, bool) {
	if node == nil {
		return basetypes.ArityRange{}, false
	}
	if node.ArgCount != nil {
		return *node.ArgCount, true
	}
	return basetypes.ArityRange{}, false
}

// languageHint prefers the caller language and falls back to the target language.
func languageHint(edge *basetypes.Edge, caller *basetypes.Node) string {
	if caller != nil && caller.Language != "" {
		return caller.Language
	}
	if edge == nil {
		return ""
	}
	return basetypes.ToNodeFromID(edge.To).Language
}
func resolverCallerLanguage(ctx context.Context, g graph_store.ContextReader, nodeID string) (string, error) {
	node, err := graph_store.ReadNodeStrict(ctx, g, nodeID)
	if err != nil {
		return "", err
	}
	if node == nil {
		return "", nil
	}
	return node.Language, nil
}

// applyResolvedDecision writes exact-target classification and clears stale candidate metadata.
func applyResolvedDecision(ctx *ResolverContext, edge *basetypes.Edge, target *basetypes.Node, evidence basetypes.ResolutionEvidence, origin, reason string) bool {
	if edge == nil || target == nil {
		return false
	}
	if basetypes.IsCandidateNode(target) {
		return false
	}
	if edge.Kind == basetypes.EdgeCalls {
		if conflict, found := callCandidateConflict(ctx, edge, target); found {
			if edge.Meta == nil {
				edge.Meta = make(map[string]any)
			}
			appendCandidateExclusions(edge.Meta, []basetypes.CandidateExclusion{conflict})
			return false
		}
	}
	if !callablePolicyAllowsResolution(ctx, edge, target) {
		return false
	}
	retargeted := false
	if edge.To != target.ID {
		retargeted = queueResolverRetarget(ctx, edge, target.ID)
		if !retargeted && edge.To != target.ID {
			return false
		}
	}
	return resolution.AuthoritativeDecision(target, evidence, origin, reason).Apply(edge).Changed || retargeted
}

// clearResolvedParserMetaAll clears stale parser markers and returns the changed edges.
func clearResolvedParserMetaAll(edges []*basetypes.Edge) []*basetypes.Edge {
	changed := make([]*basetypes.Edge, 0)
	for _, edge := range edges {
		if clearResolvedParserMeta(edge) {
			changed = append(changed, edge)
		}
	}
	return changed
}

// clearCompilerConfirmedMeta removes provisional state superseded by semantic proof.
func clearCompilerConfirmedMeta(edge *basetypes.Edge) bool {
	if edge == nil || !basetypes.IsResolvedTarget(edge.To) || (edge.Origin != basetypes.OriginLSPResolved && edge.Origin != basetypes.OriginLSPDispatch) {
		return false
	}
	changed := basetypes.HasCandidateEvidence(edge)
	basetypes.ClearCandidateEvidence(edge)
	if edge.Meta != nil {
		if _, exists := edge.Meta[basetypes.MetaResolverReason]; exists {
			delete(edge.Meta, basetypes.MetaResolverReason)
			changed = true
		}
	}
	return changed
}
func constructorTypeCandidate(ctx *ResolverContext, e *basetypes.Edge, targetName string) *basetypes.Node {
	if ctx == nil || e == nil {
		return nil
	}
	candidates := ctx.nodesByName[targetName]
	if language := edgeLanguage(e); language == basetypes.LanguageTypeScript || language == basetypes.LanguageJavaScript {
		if e.Meta[basetypes.MetaImportShadowed] == true || e.Meta[basetypes.MetaReceiverEvidence] == basetypes.ReceiverEvidenceNone {
			return nil
		}
		target := basetypes.ToNodeFromID(e.To)
		callerFile := canonicalGraphPath(e.SourceFile)
		importPath := ""
		if target.PkgName != "" && strings.HasPrefix(target.PkgName, ".") {
			importPath = path.Clean(path.Join(path.Dir(callerFile), target.PkgName))
		}
		filtered := make([]*basetypes.Node, 0, len(candidates))
		for _, candidate := range candidates {
			if candidate == nil {
				continue
			}
			candidateFile := canonicalGraphPath(candidate.FilePath)
			if target.PkgName == "" && callerFile != "" && candidateFile == callerFile || importPath != "" && moduleFileMatchesImport(candidateFile, importPath) {
				filtered = append(filtered, candidate)
			}
		}
		candidates = filtered
	}
	request := typeRelationRequest(ctx, e, candidates)
	request.EdgeKind = basetypes.EdgeExtends
	return callresolution.ResolveTypeRelation(request)
}

// markResolvedImportPath carries an exact resolver import binding to later enrichment stages.
func markResolvedImportPath(edge *basetypes.Edge, importPath string) {
	if edge == nil || importPath == "" {
		return
	}
	if edge.Meta == nil {
		edge.Meta = make(map[string]any)
	}
	edge.Meta[basetypes.MetaImportPath] = importPath
}

// qualifiedReceiverPackage extracts a package qualifier from a receiver type.
func qualifiedReceiverPackage(receiverType string) string {
	if index := strings.LastIndex(receiverType, "::"); index > 0 {
		return receiverType[:index]
	}
	if index := strings.LastIndex(receiverType, "."); index > 0 {
		return receiverType[:index]
	}
	return ""
}

// receiverCallerScopeAllows applies caller identity only when it is available.
func receiverCallerScopeAllows(caller, receiver *basetypes.Node) bool {
	if caller == nil {
		return true
	}
	if caller.ScopeID == "" && caller.RepoPrefix == "" && caller.PkgName == "" {
		return true
	}
	return receiverRelationScopeAllows(caller, receiver)
}

// promoteReturnsToByCallsite promotes the returns-to edge source to the resolved call edge at the same callsite.
func (r *Resolver) promoteReturnsToByCallsite(ctx *ResolverContext, e *basetypes.Edge) bool {
	for _, call := range ctx.callsiteCalls(e) {
		if e.From != call.To {
			continue
		}
		return promoteEdgeResolutionFromCall(e, call)
	}
	return false
}

// needsFromResolution checks whether the From endpoint of the edge is still an unresolved placeholder.
func needsFromResolution(e *basetypes.Edge) bool {
	if e == nil {
		return false
	}
	if e.Kind != basetypes.EdgeArgOf && e.Kind != basetypes.EdgeValueFlow && e.Kind != basetypes.EdgeReturnsTo {
		return false
	}
	return isUnresolvedEndpoint(e.From)
}

func edgeLanguage(e *basetypes.Edge) string {
	if e == nil {
		return ""
	}
	tn := basetypes.ToNodeFromID(e.To)
	if tn.Language != "" {
		return tn.Language
	}
	return ""
}
func relationScopeAllows(edge *basetypes.Edge, child, parent *basetypes.Node) bool {
	if sameTypeRelationScope(child, parent) {
		return true
	}
	if edge == nil || child == nil || parent == nil || child.ScopeID != "" || parent.ScopeID != "" {
		return false
	}
	return false
}
func setResolvedTypeRelation(ctx *ResolverContext, edge *basetypes.Edge, target *basetypes.Node) {
	if ctx == nil || edge == nil || target == nil {
		return
	}
	applyResolvedDecision(ctx, edge, target, basetypes.EvidenceTypeInference, basetypes.OriginASTResolved, basetypes.ResolverReasonTypeRelation)
}
func setInferredOrigin(edge *basetypes.Edge, reason string) {
	if edge == nil {
		return
	}
	edge.Origin = basetypes.OriginASTInferred
	setResolverReason(edge, reason)
}

type resolverFactorySpec struct {
	resultProjection  string
	awaitedReturnType string
	returnPackage     string
	language          string
	packagePath       string
	name              string
	returnTypes       []string
	argCount          *basetypes.ArityRange
	moduleClass       basetypes.ModuleClass
	origin            string
}
type resolverMethodSpec struct {
	language     string
	packagePath  string
	receiverType string
	name         string
	argCount     *basetypes.ArityRange
	paramTypes   []string
	moduleClass  basetypes.ModuleClass
	origin       string
}

func builtinEligibleEdge(kind basetypes.EdgeKind) bool {
	switch kind {
	case basetypes.EdgeCalls, basetypes.EdgeTypedAs, basetypes.EdgeTypeCandidate, basetypes.EdgeReturns, basetypes.EdgeThrows, basetypes.EdgeReferences,
		basetypes.EdgeArgOf, basetypes.EdgeAnnotated:
		return true
	default:
		return false
	}
}

// containsString reports whether a string is already present in a small alias list.
func containsString(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}

// importName returns the imported symbol name recorded on an import edge.
func importName(edge *basetypes.Edge, fallback string) string {
	if edge != nil && edge.Meta != nil {
		if name, ok := edge.Meta[basetypes.MetaImportedName].(string); ok && name != "" {
			return name
		}
	}
	return fallback
}
func promotesMethods(edge *basetypes.Edge) bool {
	if edge == nil || edge.Kind != basetypes.EdgeComposes || edge.Meta == nil {
		return false
	}
	kind, _ := edge.Meta[basetypes.MetaCompositionKind].(string)
	promotes, _ := edge.Meta[basetypes.MetaPromotesMethods].(bool)
	_, hasPointerMetadata := edge.Meta[basetypes.MetaEmbeddedPointer]
	return kind == basetypes.CompositionKindEmbedded && promotes && hasPointerMetadata
}

// receiverConstraintModeFor applies the persisted evidence rule and also guards
// against interface types that are declared in another indexed file.
func receiverConstraintModeFor(ctx *ResolverContext, e *basetypes.Edge) receiverConstraintMode {
	mode := receiverConstraintModeOf(e)
	if mode == receiverConstraintInactive || receiverTypeIsInterface(ctx, e) {
		return receiverConstraintInactive
	}
	return mode
}

// resolverEdgeKey returns a stable ordering key for same-callsite dataflow edges.
func resolverEdgeKey(edge *basetypes.Edge) string {
	if edge == nil {
		return ""
	}
	return edge.From + "\x00" + edge.To + "\x00" + string(edge.Kind) + "\x00" + edge.SourceFile + "\x00" + strconv.Itoa(edge.Line) + "\x00" +
		strconv.Itoa(int(edge.TargetModuleClass)) + "\x00" + strconv.Itoa(int(edge.ResolutionState)) + "\x00" + strconv.Itoa(int(edge.TargetRelation)) + "\x00" +
		strconv.Itoa(int(edge.ResolutionEvidence)) + "\x00" + strconv.Itoa(int(edge.CallBoundaryKind)) + "\x00" + edge.Origin
}
func pkgName(n *basetypes.Node) string {
	if n == nil {
		return ""
	}
	if n.PkgName != "" {
		return n.PkgName
	}
	return n.RepoPrefix
}

// uniqueCandidateInFile returns the unique callable candidate within the authoritative target file.
func uniqueCandidateInFile(candidates []*basetypes.Node, targetFile *basetypes.Node) *basetypes.Node {
	return callresolution.ResolveScopedImport(callresolution.ScopedImportRequest{FileCandidates: candidatesInFile(callresolution.FilterCallableNodes(candidates, nil), targetFile)})
}
func typeCandidatesMatching(candidates []*basetypes.Node, matches func(*basetypes.Node) bool) []*basetypes.Node {
	filtered := make([]*basetypes.Node, 0, len(candidates))
	for _, candidate := range callresolution.FilterTypeNodes(candidates) {
		if matches(candidate) {
			filtered = append(filtered, candidate)
		}
	}
	return filtered
}

// promoteEdgeResolutionFromCall promotes the confidence and origin of the dataflow edge at the same callsite to the resolved call edge.
func promoteEdgeResolutionFromCall(edge, call *basetypes.Edge) bool {
	if edge == nil || call == nil {
		return false
	}
	changed := edge.Origin != call.Origin
	if changed {
		copyEdgeResolution(edge, call)
		edge.Origin = call.Origin
	}
	if !basetypes.HasCandidateEvidence(call) && basetypes.HasCandidateEvidence(edge) {
		basetypes.ClearCandidateEvidence(edge)
		changed = true
	}
	return changed
}

type receiverConstraintMode uint8
