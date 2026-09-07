// Migrated declarations: arity_rules.go, builtin_symbols.go, candidate_meta.go, id_helpers.go, lookup_indexes.go, method_set.go, receiver_matching.go, resolve.go, resolve_factory_receiver.go, resolve_from.go, resolve_name.go, resolve_receiver.go, resolver.go, stdlib_receiver.go, synthetic_unresolved.go, type_relations.go, upgrade_weak_origins.go.
package calltarget

import (
	"context"
	"sort"
	"strings"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/resolver/passes"
	"github.com/winezer0/codeindex/resolver/resolution"
	"github.com/winezer0/parser/basetypes"
)

// callArity reads the argument range at the call site from the edge or unresolved target.
func callArity(e *basetypes.Edge) (basetypes.ArityRange, bool) {
	if e == nil {
		return basetypes.ArityRange{}, false
	}
	if e.ArgCount != nil {
		return *e.ArgCount, true
	}
	target := basetypes.ToNodeFromID(e.To)
	if target.ArgCount == nil {
		return basetypes.ArityRange{}, false
	}
	return *target.ArgCount, true
}

// localImportModulePath returns the package path of a local import module.
func localImportModulePath(ctx context.Context, g graph_store.ContextReader, edge *basetypes.Edge) (string, error) {
	if edge == nil || basetypes.IsExternalEdge(edge) {
		return "", nil
	}
	target, err := graph_store.ReadNodeStrict(ctx, g, edge.To)
	if err != nil {
		return "", err
	}
	if target == nil || target.Kind != basetypes.KindModule {
		return "", nil
	}
	return canonicalGraphPath(target.PkgName), nil
}

// receiverTargetConflicts reports whether a persisted method target violates hard receiver evidence.
func receiverTargetConflicts(edge *basetypes.Edge, targetNode *basetypes.Node) bool {
	if receiverConstraintModeOf(edge) != receiverConstraintHard {
		return false
	}
	targetType := ""
	if targetNode != nil {
		targetType = simpleTypeName(targetNode.TypeName)
	}
	if targetType == "" && edge != nil {
		targetType = simpleTypeName(basetypes.ToNodeFromID(edge.To).TypeName)
	}
	return targetType != "" && targetType != edgeReceiverType(edge)
}
func receiverNodeScopeMatches(ctx *ResolverContext, edge *basetypes.Edge, node *basetypes.Node) bool {
	if ctx == nil || edge == nil || node == nil {
		return false
	}
	caller := ctx.nodeByID[edge.From]
	if caller == nil {
		return true
	}
	if caller.ScopeID != "" {
		return node.ScopeID == "" || node.ScopeID == caller.ScopeID
	}
	callerPkg := pkgName(caller)
	return callerPkg == "" || node.PkgName == "" || node.PkgName == callerPkg
}

// resolverEdges returns a stable graph-wide edge snapshot for resolver passes.
func resolverEdges(runCtx context.Context, g graph_store.ContextReader) ([]*basetypes.Edge, error) {
	if g == nil {
		return nil, nil
	}
	edges, err := graph_store.ReadAllEdgesStrict(runCtx, g)
	if err != nil {
		return nil, err
	}
	sort.SliceStable(edges, func(i, j int) bool {
		return resolverEdgeKey(edges[i]) < resolverEdgeKey(edges[j])
	})
	return edges, nil
}

// resolvedCallTargetNameMatches checks whether the resolved call target matches the given name.
func (r *Resolver) resolvedCallTargetNameMatches(ctx *ResolverContext, call *basetypes.Edge, targetName string) (bool, error) {
	if resolvedCallTargetMatches(call, targetName) {
		return true, nil
	}
	node, err := graph_store.ReadNodeStrict(ctx.context, r.graph, call.To)
	if err != nil {
		return false, err
	}
	if node == nil {
		return false, nil
	}
	return node.Name == targetName || simpleTypeName(node.TypeName) == targetName, nil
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

// resolveImplicitReceiverCall resolves implicit this method calls through the owning type of the call source method.
func (r *Resolver) resolveImplicitReceiverCall(ctx *ResolverContext, e *basetypes.Edge, methodName string) bool {
	receiverType := r.implicitReceiverType(ctx, e)
	if receiverType == "" || methodName == "" {
		return false
	}
	candidates := filterCallCandidates(ctx, e, ctx.nodesByName[methodName], languageHint(e, r.callerNode(ctx, e)))
	if candidate, origin := receiverCandidateDecision(ctx, candidates, receiverType, e); candidate != nil {
		queueResolverRetarget(ctx, e, candidate.ID)
		applyResolvedDecision(e, candidate, basetypes.EvidenceReceiverType, origin, "implicit_receiver")
		return e.To == candidate.ID && e.ResolutionState == basetypes.ResolutionResolved
	}
	return false
}
func inheritSyntheticNodeContext(tn *basetypes.ToNode, language *string, node *basetypes.Node) {
	if node == nil {
		return
	}
	if tn.PkgName == "" {
		tn.PkgName = pkgName(node)
	}
	if tn.ScopeID == "" {
		tn.ScopeID = node.ScopeID
	}
	if language != nil && *language == "" {
		*language = node.Language
	}
}
func hasStrongCallsiteEvidence(ctx *ResolverContext, edge *basetypes.Edge) bool {
	if ctx == nil || edge == nil {
		return false
	}
	for _, candidate := range ctx.edges {
		if candidate == nil || candidate == edge || candidate.Kind != basetypes.EdgeCalls {
			continue
		}
		if candidate.SourceFile == edge.SourceFile && candidate.Line == edge.Line && candidate.Origin != basetypes.OriginTextMatched {
			return true
		}
	}
	return false
}
func materializeBuiltinSymbolNode(ctx context.Context, g graph_store.ContextGraphWriter, tn basetypes.ToNode, fallback *basetypes.Node) (*basetypes.Node, error) {
	node, err := graph_store.MaterializeResolvedNode(tn)
	if err != nil {
		return nil, err
	}
	registry, _ := g.(graph_store.ScopeRegistry)
	if err := graph_store.PopulateNodeScopeContext(ctx, registry, node, fallback); err != nil {
		return nil, err
	}
	node.InitNodeID()
	return node, nil
}
func cloneCandidateMetadata(edge *basetypes.Edge) map[string]any {
	if edge == nil || edge.Meta == nil {
		return nil
	}
	return map[string]any{
		basetypes.MetaCandidateCount:     edge.Meta[basetypes.MetaCandidateCount],
		basetypes.MetaCandidateTotal:     edge.Meta[basetypes.MetaCandidateTotal],
		basetypes.MetaCandidateLimit:     edge.Meta[basetypes.MetaCandidateLimit],
		basetypes.MetaCandidateTruncated: edge.Meta[basetypes.MetaCandidateTruncated],
		basetypes.MetaCandidateIDs:       append([]string(nil), candidateIDsFromEdge(edge)...),
		basetypes.MetaCandidateSource:    edge.Meta[basetypes.MetaCandidateSource],
		basetypes.MetaCandidateEvidence:  edge.Meta[basetypes.MetaCandidateEvidence],
		basetypes.MetaCandidateStatus:    edge.Meta[basetypes.MetaCandidateStatus],
		basetypes.MetaResolverReason:     edge.Meta[basetypes.MetaResolverReason],
	}
}
func parseImportTarget(target string) (string, bool) {
	toNode := basetypes.ToNodeFromID(target)
	if toNode.Name == "" && toNode.PkgName == "" {
		return "", false
	}
	if toNode.NodeKind != "" && toNode.NodeKind != basetypes.KindImport {
		return "", false
	}
	if toNode.PkgName != "" {
		return toNode.PkgName, true
	}
	return toNode.Name, true
}
func (ctx *ResolverContext) importBindingFileKeyForEdge(edge *basetypes.Edge) importBindingFileKey {
	if edge == nil {
		return importBindingFileKey{}
	}
	key := importBindingFileKey{filePath: canonicalGraphPath(edge.SourceFile)}
	if node := ctx.nodeByID[edge.From]; node != nil {
		key.scopeID = node.ScopeID
		if key.filePath == "" {
			key.filePath = canonicalGraphPath(node.FilePath)
		}
	}
	if key.scopeID == "" && key.filePath != "" {
		var matched importBindingFileKey
		for candidate := range ctx.importAliasesByFile {
			if candidate.filePath != key.filePath {
				continue
			}
			if matched.scopeID != "" && matched.scopeID != candidate.scopeID {
				return key
			}
			matched = candidate
		}
		if matched.scopeID != "" {
			return matched
		}
	}
	return key
}
func uniqueMethodSetTypeNode(candidates []*basetypes.Node, matches func(*basetypes.Node) bool) *basetypes.Node {
	var result *basetypes.Node
	for _, candidate := range candidates {
		if !isMethodSetTypeNode(candidate) || !matches(candidate) {
			continue
		}
		if result != nil && result.ID != candidate.ID {
			return nil
		}
		result = candidate
	}
	return result
}
func (r *Resolver) buildResolverContextInSession(ctx context.Context) (*ResolverContext, error) {
	provider, ok := r.graph.(graph_store.ContextReadSessionProvider)
	if !ok {
		return buildResolverContext(ctx, r.graph)
	}
	var result *ResolverContext
	err := provider.WithContextReadSession(ctx, func(reader graph_store.ContextReader) error {
		var err error
		result, err = buildResolverContext(ctx, reader)
		return err
	})
	return result, err
}

// importedSymbolFromRequest restores the internal import candidate from the runtime request.
func importedSymbolFromRequest(request resolution.Request) (importedSymbol, bool) {
	if request.Import == nil || request.Import.ImportedName == "" {
		return importedSymbol{}, false
	}
	return importedSymbol{
		localName: request.Import.LocalName, name: request.Import.ImportedName,
		importPath: request.Import.ImportPath, declaredPackageName: request.Import.DeclaredPackageName,
		targetFileID: request.Import.TargetFileID, targetUnitID: request.Import.TargetUnitID, bindingKind: request.Import.BindingKind,
		resolutionSource: request.Import.ResolutionSource, origin: request.Import.Origin,
		moduleClass: request.Import.ModuleClass, resolutionState: request.Import.ResolutionState,
	}, true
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

// typeNodeCandidates filters type candidates that can serve as constructor sources.
func typeNodeCandidates(nodes []*basetypes.Node) []*basetypes.Node {
	out := make([]*basetypes.Node, 0, len(nodes))
	for _, node := range nodes {
		if node == nil {
			continue
		}
		if node.Kind == basetypes.KindType || node.Kind == basetypes.KindInterface {
			out = append(out, node)
		}
	}
	return out
}

// filterCandidatesByTargetKind preserves the parser's function-versus-method distinction for imported calls.
func filterCandidatesByTargetKind(candidates []*basetypes.Node, targetKind basetypes.NodeKind) []*basetypes.Node {
	if targetKind != basetypes.KindFunction && targetKind != basetypes.KindMethod {
		return candidates
	}
	filtered := make([]*basetypes.Node, 0, len(candidates))
	for _, candidate := range candidates {
		if candidate != nil && candidate.Kind == targetKind {
			filtered = append(filtered, candidate)
		}
	}
	return filtered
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

// SynthesizeExternalCalls creates placeholder nodes for external calls.
func (r *Resolver) SynthesizeExternalCalls(ctx context.Context) (int, error) {
	if ctx == nil {
		return 0, graph_store.ErrNilContext
	}
	filter, err := r.ensureCallFilter()
	if err != nil {
		return 0, err
	}
	count, stats, err := passes.SynthesizeExternalCallsWithFilter(ctx, r.graph, filter)
	r.filterStats.Merge(stats)
	return count, err
}

// exactImportPath extracts the exact package path carried by parser/import binding metadata.
func exactImportPath(edge *basetypes.Edge) string {
	if edge == nil {
		return ""
	}
	if edge.Meta != nil {
		if path, ok := edge.Meta[basetypes.MetaImportPath].(string); ok && strings.TrimSpace(path) != "" {
			return strings.TrimSpace(path)
		}
	}
	target := basetypes.ToNodeFromID(edge.To)
	return strings.TrimSpace(target.PkgName)
}
func (ctx *ResolverContext) addTypeParent(child, parent string) {
	child = simpleTypeName(child)
	parent = simpleTypeName(parent)
	if child == "" || parent == "" || child == parent {
		return
	}
	parents := ctx.typeParents[child]
	if parents == nil {
		parents = map[string]struct{}{}
		ctx.typeParents[child] = parents
	}
	parents[parent] = struct{}{}
}
func typeNameFromEdgeTarget(ctx *ResolverContext, to string) string {
	if node := ctx.nodeByID[to]; node != nil {
		return typeNameFromNode(node)
	}
	target := basetypes.ToNodeFromID(to)
	if target.TypeName != "" {
		return simpleTypeName(target.TypeName)
	}
	if target.Name == "" && target.PkgName != "" {
		return simpleTypeName(target.PkgName)
	}
	return simpleTypeName(target.Name)
}

// FilterCallCandidatesByArity removes callable candidates incompatible with the call arity.
// It is shared with resolver paths that do not build a full ResolverContext.
func FilterCallCandidatesByArity(e *basetypes.Edge, candidates []*basetypes.Node) []*basetypes.Node {
	return filterCallCandidates(nil, e, candidates, "")
}
