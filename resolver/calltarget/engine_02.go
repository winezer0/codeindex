// Migrated declarations: arity_rules.go, lookup_indexes.go, resolve.go, resolve_factory_receiver.go, resolver.go.
package calltarget

import (
	"path/filepath"
	"strings"
	"time"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/langmeta/stdlib"
)

func (r *Resolver) resolveEdge(ctx *ResolverContext, e *basetypes.Edge) (bool, error) {
	if basetypes.IsDynamicCallEdge(e) {
		return false, nil
	}
	request := newResolutionRequest(ctx, e)
	tn := request.Target
	if e.Kind == basetypes.EdgeCalls && e.TargetModuleClass == basetypes.ModuleStandardLibrary && !tn.IsResolved &&
		stdlib.IsStdLib(tn.Language, tn.PkgName) {
		// Keep structured standard-library calls unresolved until the external
		// synthesis pass can materialize the canonical external node. Import/name
		// Fallback must preserve standard-library module and external-boundary provenance.
		return false, nil
	}
	targetName := toNodeSymbolName(tn)
	if e.Kind == basetypes.EdgeComposes && !tn.IsResolved {
		if target := resolveCompositionTargetNode(ctx, e); target != nil {
			setResolvedTypeRelation(ctx, e, target)
			return true, nil
		}
		annotateCompositionTargetFailure(e, compositionTargetFailureReason(ctx, e), compositionTargetCandidates(ctx, e))
		return false, nil
	}
	if targetName != "" && !tn.IsResolved {
		// Receiver resolution must see the import-qualified type before the
		// unmatched-receiver fallback can materialize a synthetic target. This
		// also preserves the stronger receiver evidence for unqualified Go calls.
		if e.Kind == basetypes.EdgeCalls && hasReceiverHint(e) {
			receiverMethod := tn.Method
			if receiverMethod == "" {
				receiverMethod = targetName
			}
			if err := r.applyImportBinding(ctx, e, &tn); err != nil {
				return false, err
			}
			applyReceiverImportPath(e, tn.PkgName)
			request.Target = tn
			resolved, err := r.resolveReceiverCall(ctx, request, receiverMethod)
			if err != nil {
				return false, err
			}
			if resolved {
				return true, nil
			}
			if receiverConstraintModeFor(ctx, e) != receiverConstraintInactive {
				return r.resolveUnmatchedReceiverCall(ctx, e, tn, receiverMethod)
			}
		}
		if e.Kind == basetypes.EdgeCalls && r.resolveImportedFileCall(ctx, e, targetName) {
			return true, nil
		}
		if isTypeRelationEdge(e.Kind) {
			if r.resolveTypeRelation(ctx, e, targetName) {
				return true, nil
			}
			return r.resolveSyntheticTypeRelation(ctx, e, tn, targetName), nil
		}
		if imported, ok := importedSymbolFromRequest(request); ok {
			if r.resolveImportedSymbol(ctx, e, imported) {
				return true, nil
			}
			return r.resolveUnmatchedImportedSymbol(ctx, e, tn, imported), nil
		}
		if resolved, err := r.resolveBuiltinSymbol(ctx, e, tn, targetName); err != nil {
			return false, err
		} else if resolved {
			return true, nil
		}
		if e.Kind == basetypes.EdgeArgOf {
			if r.resolveArgOfByCallsite(ctx, e, targetName) {
				return true, nil
			}
			return r.resolveSyntheticUnresolved(ctx, e, tn, targetName), nil
		}
		if tn.PkgName != "" {
			if imported, ok := ctx.importedSymbolForEdge(e, tn.PkgName); ok {
				// Resolve package-qualified references through the import binding
				// before applying stdlib classification. The local package alias
				// "unsafe" must not shadow its full project import path.
				imported.name = targetName
				if r.resolveImportedSymbol(ctx, e, imported) {
					return true, nil
				}
				if imported.importPath != "" {
					tn.PkgName = imported.importPath
				}
			}
			request.Target = tn
			resolved, err := r.resolveImportedCall(ctx, request)
			if err != nil {
				return false, err
			}
			if resolved {
				return true, nil
			}
		}
		if e.Kind == basetypes.EdgeCalls && !hasReceiverHint(e) && r.resolveImplicitReceiverCall(ctx, e, targetName) {
			return true, nil
		}
		if e.Kind == basetypes.EdgeCalls {
			if recorded, err := r.resolveUnresolvedMethodCandidates(ctx, e, targetName); err != nil {
				return false, err
			} else if recorded {
				return true, nil
			}
		}
		if r.resolveByName(ctx, request, targetName) {
			return true, nil
		}
		return r.resolveSyntheticUnresolved(ctx, e, tn, targetName), nil
	}
	return false, nil
}
func (ctx *ResolverContext) buildReachabilityIndex(g graph_store.ContextReader) error {
	add := func(callerFile, dir string) {
		callerFile = canonicalGraphPath(callerFile)
		dir = canonicalGraphPath(dir)
		if callerFile == "" || dir == "" {
			return
		}
		dir = canonicalGraphPath(filepath.Clean(dir))
		set := ctx.reachableDirsByFile[callerFile]
		if set == nil {
			set = make(map[string]struct{})
			ctx.reachableDirsByFile[callerFile] = set
		}
		set[dir] = struct{}{}
	}
	nodes, err := graph_store.ReadNodesByKindStrict(ctx.context, g, basetypes.KindFile)
	if err != nil {
		return err
	}
	loadedBindingScopes := make(map[string]struct{})
	if snapshotReader, ok := g.(graph_store.ScopedImportBindingSnapshotReader); ok {
		if registry, supportsScopes := g.(graph_store.ScopeRegistry); supportsScopes {
			scopes, scopeErr := registry.ListScopesContext(ctx.context, scope.ScopeFilter{})
			if scopeErr != nil {
				return scopeErr
			}
			for _, codeScope := range scopes {
				bindings, loadErr := snapshotReader.ListAllImportBindingsInScopeContext(ctx.context, codeScope)
				if loadErr != nil {
					return loadErr
				}
				loadedBindingScopes[codeScope.ScopeID] = struct{}{}
				ctx.addPersistedImportBindings(bindings)
				for _, binding := range bindings {
					ctx.persistedImportFiles[importBindingFileKey{scopeID: binding.ScopeID, filePath: canonicalGraphPath(binding.FilePath)}] = struct{}{}
				}
			}
		}
		for _, node := range ctx.nodeByID {
			if node == nil || node.ScopeID == "" {
				continue
			}
			if _, loaded := loadedBindingScopes[node.ScopeID]; loaded {
				continue
			}
			codeScope := scope.CodeScope{WorkspaceID: node.WorkspaceID, RepoPrefix: node.RepoPrefix, ProjectID: node.ProjectID, ScopeID: node.ScopeID}
			bindings, loadErr := snapshotReader.ListAllImportBindingsInScopeContext(ctx.context, codeScope)
			if loadErr != nil {
				return loadErr
			}
			loadedBindingScopes[node.ScopeID] = struct{}{}
			ctx.addPersistedImportBindings(bindings)
			for _, binding := range bindings {
				ctx.persistedImportFiles[importBindingFileKey{scopeID: binding.ScopeID, filePath: canonicalGraphPath(binding.FilePath)}] = struct{}{}
			}
		}
	}
	for n := range nodes {
		if n.FilePath != "" {
			add(n.FilePath, canonicalGraphDir(n.FilePath))
		}
		if n == nil || n.FilePath == "" || n.ScopeID == "" {
			continue
		}
		reader, ok := g.(graph_store.ScopedImportBindingReader)
		if !ok {
			continue
		}
		codeScope := scope.CodeScope{WorkspaceID: n.WorkspaceID, RepoPrefix: n.RepoPrefix, ProjectID: n.ProjectID, ScopeID: n.ScopeID}
		var bindings []graph_store.ImportBinding
		if snapshotReader, supportsSnapshot := g.(graph_store.ScopedImportBindingSnapshotReader); supportsSnapshot {
			if _, loaded := loadedBindingScopes[n.ScopeID]; loaded {
				continue
			}
			loadedBindingScopes[n.ScopeID] = struct{}{}
			bindings, err = snapshotReader.ListAllImportBindingsInScopeContext(ctx.context, codeScope)
		} else {
			bindings, err = reader.ListImportBindingsInScopeContext(ctx.context, codeScope, n.FilePath)
		}
		if err != nil {
			return err
		}
		if len(bindings) > 0 {
			for _, binding := range bindings {
				ctx.persistedImportFiles[importBindingFileKey{scopeID: binding.ScopeID, filePath: canonicalGraphPath(binding.FilePath)}] = struct{}{}
			}
			ctx.addPersistedImportBindings(bindings)
		}
	}
	edges, err := graph_store.ReadEdgesByKindStrict(ctx.context, g, basetypes.EdgeImports)
	if err != nil {
		return err
	}
	for e := range edges {
		ctx.addImportAlias(e)
		if e.To == "" {
			continue
		}
		if e.ResolutionState == basetypes.ResolutionMissing {
			if modulePath := parseModulePath(e.To); modulePath != "" {
				ctx.addReachableImportDir(e.SourceFile, modulePath, add)
			}
			continue
		}
		modulePath, err := localImportModulePath(ctx.context, g, e)
		if err != nil {
			return err
		}
		if modulePath != "" {
			if files := ctx.dirIndex[modulePath]; len(files) > 0 {
				add(e.SourceFile, canonicalGraphDir(files[0].FilePath))
			}
			continue
		}
		importPath, ok := parseImportTarget(e.To)
		if !ok {
			if basetypes.IsExternalEdge(e) {
				continue
			}
			n, err := graph_store.ReadNodeStrict(ctx.context, g, e.To)
			if err != nil {
				return err
			}
			if n != nil && n.Kind == basetypes.KindFile {
				add(e.SourceFile, canonicalGraphDir(n.FilePath))
			}
			continue
		}
		var importedDir string
		if files := ctx.dirIndex[importPath]; len(files) > 0 {
			importedDir = canonicalGraphDir(files[0].FilePath)
		} else if last := lastPathComp(importPath); last != "" {
			if files := ctx.findFilesByLastDirComp(last); len(files) > 0 {
				importedDir = canonicalGraphDir(files[0].FilePath)
			}
		}
		if importedDir != "" {
			add(e.SourceFile, importedDir)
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
	if !apiParamTypesCompatible(spec.paramTypes, edgeArgTypes(edge)) {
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
	persisted.InitNodeID()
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

// SummarizeResolutionMetrics summarizes call-edge outcomes without reading a graph backend.
func SummarizeResolutionMetrics(edges []*basetypes.Edge, duration time.Duration) ResolutionMetrics {
	metrics := ResolutionMetrics{ResolutionDuration: duration, CandidateSources: make(map[string]int)}
	for _, edge := range edges {
		if edge == nil || edge.Kind != basetypes.EdgeCalls {
			continue
		}
		metrics.Edges++
		switch edge.ResolutionState {
		case basetypes.ResolutionResolved:
			metrics.Resolved++
		case basetypes.ResolutionAmbiguous:
			metrics.Ambiguous++
		case basetypes.ResolutionUnresolved:
			metrics.Unresolved++
		case basetypes.ResolutionMissing:
			metrics.Missing++
		case basetypes.ResolutionExternal:
			metrics.External++
		}
		if edge.ResolutionEvidence&basetypes.EvidenceReceiverType != 0 {
			metrics.ReceiverEvidenceEdges++
		}
		if edge.ResolutionEvidence&(basetypes.EvidenceExplicitImport|basetypes.EvidenceModuleBinding) != 0 {
			metrics.ImportEvidenceEdges++
		}
		if edge.ResolutionEvidence&basetypes.EvidenceWorkspaceIndex != 0 {
			metrics.WorkspaceEvidenceEdges++
		}
		if basetypes.IsDynamicCallEdge(edge) {
			metrics.DynamicEdges++
		}
		status, _ := edge.Meta[basetypes.MetaCandidateStatus].(string)
		switch status {
		case basetypes.CandidateStatusConflict:
			metrics.CandidateConflictEdges++
		case basetypes.CandidateStatusTruncated:
			metrics.CandidateTruncatedEdges++
		}
		ids, _ := edge.Meta[basetypes.MetaCandidateIDs].([]string)
		if len(ids) == 0 {
			if basetypes.IsDynamicCallEdge(edge) && status == basetypes.CandidateStatusTruncated {
				metrics.DynamicTruncatedEdges++
			}
			continue
		}
		metrics.CandidateEdges++
		metrics.CandidateCount += len(ids)
		if len(ids) > metrics.MaxCandidates {
			metrics.MaxCandidates = len(ids)
		}
		metadataBytes := candidateMetadataSize(edge)
		metrics.CandidateMetadataBytes += metadataBytes
		if metadataBytes > metrics.MaxCandidateMetadataBytes {
			metrics.MaxCandidateMetadataBytes = metadataBytes
		}
		source, _ := edge.Meta[basetypes.MetaCandidateSource].(string)
		if source == "" {
			source = "unspecified"
		}
		metrics.CandidateSources[source]++
		if basetypes.IsDynamicCallEdge(edge) {
			metrics.DynamicCandidateEdges++
		}
		if strings.HasPrefix(source, "crossrepo_") {
			metrics.CrossRepoCandidateEdges++
		}
	}
	return metrics
}

// isCallableCandidate reports whether a node can be selected as a call target.
func isCallableCandidate(node *basetypes.Node) bool {
	return node != nil && !basetypes.IsCandidateNode(node) && (node.Kind == basetypes.KindFunction || node.Kind == basetypes.KindMethod)
}
