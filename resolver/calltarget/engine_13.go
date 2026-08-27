// Migrated declarations: api_catalog.go, arity_rules.go, builtin_symbols.go, candidate_meta.go, constructor_calls.go, import_bindings.go, lookup_indexes.go, method_set.go, receiver_matching.go, receiver_scope.go, resolve.go, resolve_alias.go, resolve_argof.go, resolve_from.go, resolve_name.go, resolve_receiver.go, type_relations.go, upgrade_weak_origins.go.
package calltarget

import (
	"context"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/graph/repoutils"
	"github.com/winezer0/codeindex/resolver/resolution"
	"github.com/winezer0/parser/basetypes"
	"path"
	"strconv"
	"strings"
)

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

func (r *Resolver) removeDuplicateResolvedTypeEdge(ctx *ResolverContext, e *basetypes.Edge) bool {
	if e == nil || !isTypeRelationEdge(e.Kind) || !repoutils.IsUnresolvedTarget(e.To) {
		return false
	}
	targetName := typeNameFromEdgeTarget(ctx, e.To)
	if targetName == "" || !r.hasResolvedRelationTarget(ctx, e, targetName) {
		return false
	}
	removed, err := r.graph.RemoveEdgeContext(ctx.context, e.From, e.To, e.Kind)
	return err == nil && removed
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
	return basetypes.ParseUnifiedNodeID(edge.To).Language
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

// applyResolvedDecision writes exact-target classification and clears stale candidate projections.
func applyResolvedDecision(edge *basetypes.Edge, target *basetypes.Node, evidence basetypes.ResolutionEvidence, origin, reason string) bool {
	if edge == nil || target == nil {
		return false
	}
	if edge.Kind != basetypes.EdgeCalls {
		return applyResolvedRelationDecision(edge, target, evidence, origin, reason)
	}
	return resolution.ResolvedDecision(target, evidence, origin, reason).Apply(edge).Changed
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

func constructorTypeCandidate(ctx *ResolverContext, e *basetypes.Edge, targetName string) *basetypes.Node {
	candidates := typeRelationCandidates(ctx.nodesByName[targetName], basetypes.EdgeExtends)
	if candidate := relationCandidateInReachableDir(ctx, e, candidates); candidate != nil {
		return candidate
	}
	if len(candidates) == 1 {
		return candidates[0]
	}
	return nil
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

func typeCandidates(candidates []*basetypes.Node) []*basetypes.Node {
	filtered := make([]*basetypes.Node, 0, len(candidates))
	for _, candidate := range candidates {
		if candidate == nil || (candidate.Kind != basetypes.KindType && candidate.Kind != basetypes.KindInterface) {
			continue
		}
		filtered = append(filtered, candidate)
	}
	return filtered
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

// reachableCandidate returns the first candidate located in the caller's reachable directories.
func reachableCandidate(candidates []*basetypes.Node, dirs map[string]struct{}) *basetypes.Node {
	return firstCandidate(candidates, func(node *basetypes.Node) bool {
		if node.FilePath == "" {
			return false
		}
		_, ok := dirs[path.Dir(canonicalGraphPath(node.FilePath))]
		return ok
	})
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

func relationScopeAllows(edge *basetypes.Edge, child, parent *basetypes.Node) bool {
	if sameTypeRelationScope(child, parent) {
		return true
	}
	if edge == nil || child == nil || parent == nil || child.ScopeID != "" || parent.ScopeID != "" {
		return false
	}
	target := basetypes.ParseToNode(edge.To)
	return target.NodeKind == basetypes.KindImport
}

func typeRelationCandidates(nodes []*basetypes.Node, kind basetypes.EdgeKind) []*basetypes.Node {
	out := make([]*basetypes.Node, 0, len(nodes))
	for _, node := range nodes {
		if node == nil || !typeRelationKindMatches(node.Kind, kind) {
			continue
		}
		out = append(out, node)
	}
	return out
}

func setResolvedTypeRelation(ctx *ResolverContext, edge *basetypes.Edge, target *basetypes.Node) {
	if ctx == nil || edge == nil || target == nil {
		return
	}
	queueResolverRetarget(ctx, edge, target.ID)
	if edge.To != target.ID {
		return
	}
	applyResolvedDecision(edge, target, basetypes.EvidenceTypeInference, basetypes.OriginASTResolved, "type_relation")
}

func setInferredOrigin(edge *basetypes.Edge, reason string) {
	if edge == nil {
		return
	}
	edge.Origin = basetypes.OriginASTInferred
	if edge.Meta != nil {
		delete(edge.Meta, basetypes.MetaSpeculative)
	}
	setResolverReason(edge, reason)
}

type resolverFactorySpec struct {
	language    string
	packagePath string
	name        string
	returnType  string
	argCount    *basetypes.ArityRange
	moduleClass basetypes.ModuleClass
	origin      string
}

type resolverMethodSpec struct {
	language     string
	packagePath  string
	receiverType string
	name         string
	argCount     *basetypes.ArityRange
	moduleClass  basetypes.ModuleClass
	origin       string
}

func builtinEligibleEdge(kind basetypes.EdgeKind) bool {
	switch kind {
	case basetypes.EdgeCalls, basetypes.EdgeTypedAs, basetypes.EdgeReturns, basetypes.EdgeThrows, basetypes.EdgeReferences,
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
		strconv.Itoa(int(edge.ResolutionEvidence)) + "\x00" + strconv.Itoa(int(edge.BoundaryKind)) + "\x00" + edge.Origin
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
	if targetFile == nil || targetFile.FilePath == "" {
		return nil
	}
	return uniqueCallableCandidate(candidates, func(candidate *basetypes.Node) bool {
		return canonicalGraphPath(candidate.FilePath) == canonicalGraphPath(targetFile.FilePath)
	})
}

func uniqueTypeCandidateInDirectory(candidates []*basetypes.Node, targetFile *basetypes.Node) *basetypes.Node {
	if targetFile == nil || targetFile.FilePath == "" {
		return nil
	}
	targetDir := path.Dir(canonicalGraphPath(targetFile.FilePath))
	return uniqueTypeCandidate(candidates, func(candidate *basetypes.Node) bool {
		return path.Dir(canonicalGraphPath(candidate.FilePath)) == targetDir
	})
}

func typeCandidatesMatching(candidates []*basetypes.Node, matches func(*basetypes.Node) bool) []*basetypes.Node {
	filtered := make([]*basetypes.Node, 0, len(candidates))
	for _, candidate := range typeCandidates(candidates) {
		if matches(candidate) {
			filtered = append(filtered, candidate)
		}
	}
	return filtered
}

// promoteEdgeResolutionFromCall promotes the confidence and origin of the dataflow edge at the same callsite to the resolved call edge.
func promoteEdgeResolutionFromCall(edge, call *basetypes.Edge) bool {
	if edge == nil || call == nil || edge.Origin == call.Origin {
		return false
	}
	copyEdgeResolution(edge, call)
	edge.Origin = call.Origin
	return true
}

type receiverConstraintMode uint8
