// Per-edge target resolution and reachability indexing.
package calltarget

import (
	"context"
	"path/filepath"
	"strings"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/resolver/argumentcompat"
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/langmeta/callshape"
	"github.com/winezer0/parser/langmeta/externalapi"
	"github.com/winezer0/parser/langmeta/stdlib"
	"github.com/winezer0/parser/modelutils/dynamicdispatch"
)

// resolverContextReader keeps follow-up queries on the immutable resolver snapshot.
type resolverContextReader struct{ ctx *ResolverContext }

func (r resolverContextReader) GetNodeContext(ctx context.Context, id string) (*basetypes.Node, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return r.ctx.nodeByID[id], nil
}

func (r resolverContextReader) GetNodesByIDsContext(ctx context.Context, ids []string) (map[string]*basetypes.Node, error) {
	result := make(map[string]*basetypes.Node, len(ids))
	for _, id := range ids {
		node, err := r.GetNodeContext(ctx, id)
		if err != nil {
			return nil, err
		}
		if node != nil {
			result[id] = node
		}
	}
	return result, nil
}

func (r resolverContextReader) GetOutEdgesContext(ctx context.Context, id string) ([]*basetypes.Edge, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return append([]*basetypes.Edge(nil), r.ctx.outEdgesByNode[id]...), nil
}

func (r resolverContextReader) GetInEdgesContext(ctx context.Context, id string) ([]*basetypes.Edge, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return append([]*basetypes.Edge(nil), r.ctx.inEdgesByNode[id]...), nil
}

func (r resolverContextReader) GetOutEdgesByNodeIDsContext(ctx context.Context, ids []string) (map[string][]*basetypes.Edge, error) {
	return resolverEdgesByNodeIDs(ctx, ids, r.GetOutEdgesContext)
}

func (r resolverContextReader) GetInEdgesByNodeIDsContext(ctx context.Context, ids []string) (map[string][]*basetypes.Edge, error) {
	return resolverEdgesByNodeIDs(ctx, ids, r.GetInEdgesContext)
}

func (r resolverContextReader) AllNodesContext(ctx context.Context) ([]*basetypes.Node, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	result := make([]*basetypes.Node, 0, len(r.ctx.nodeByID))
	for _, node := range r.ctx.nodeByID {
		result = append(result, node)
	}
	return result, nil
}

func (r resolverContextReader) AllEdgesContext(ctx context.Context) ([]*basetypes.Edge, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return append([]*basetypes.Edge(nil), r.ctx.edges...), nil
}

func resolverEdgesByNodeIDs(ctx context.Context, ids []string, read func(context.Context, string) ([]*basetypes.Edge, error)) (map[string][]*basetypes.Edge, error) {
	result := make(map[string][]*basetypes.Edge, len(ids))
	for _, id := range ids {
		edges, err := read(ctx, id)
		if err != nil {
			return nil, err
		}
		result[id] = edges
	}
	return result, nil
}

func (r *Resolver) resolveEdge(ctx *ResolverContext, e *basetypes.Edge) (bool, error) {
	if dynamicdispatch.IsEdge(e) {
		return false, nil
	}
	if javaReturnChainMarked(e) && (e.Kind == basetypes.EdgeReads || e.Kind == basetypes.EdgeWrites || e.Kind == basetypes.EdgeCalls) {
		return false, nil
	}
	request := newResolutionRequest(ctx, e)
	tn := request.Target
	if !tn.IsResolved && edgeLanguage(e) == basetypes.LanguageMyBatis && e.Kind == basetypes.EdgeReferences {
		return resolveMyBatisReference(ctx, e, tn), nil
	}
	if e.Kind == basetypes.EdgeCalls && !tn.IsResolved && resolveLexicalCallableValue(ctx, e, toNodeSymbolName(tn)) {
		return true, nil
	}
	if !tn.IsResolved && edgeLanguage(e) == basetypes.LanguageCpp && (e.Kind == basetypes.EdgeReads || e.Kind == basetypes.EdgeWrites) && tn.NodeKind == basetypes.KindField {
		if target := cppFieldCandidate(ctx, e); target != nil {
			return applyResolvedDecision(ctx, e, target, basetypes.EvidenceModuleBinding, basetypes.OriginASTResolved, basetypes.ResolverReasonResolvedTarget), nil
		}
		return false, nil
	}
	if !tn.IsResolved {
		if target := cFieldCandidate(ctx, e); target != nil {
			return applyResolvedDecision(ctx, e, target, basetypes.EvidenceModuleBinding, basetypes.OriginASTResolved, basetypes.ResolverReasonResolvedTarget), nil
		}
	}
	if !tn.IsResolved && edgeLanguage(e) == basetypes.LanguageGo &&
		(e.Kind == basetypes.EdgeReads || e.Kind == basetypes.EdgeWrites) && tn.NodeKind == basetypes.KindField {
		if target := r.goFieldCandidate(ctx, e); target != nil {
			return applyResolvedDecision(ctx, e, target, basetypes.EvidenceReceiverType|basetypes.EvidenceTypeInference, basetypes.OriginASTResolved, basetypes.ResolverReasonResolvedTarget), nil
		}
	}
	if (e.Kind == basetypes.EdgeReads || e.Kind == basetypes.EdgeWrites) && tn.NodeKind == basetypes.KindField &&
		e.Meta != nil && e.Meta[basetypes.MetaReceiverEvidence] == basetypes.ReceiverEvidenceNone {
		return r.resolveSyntheticUnresolved(ctx, e, tn, tn.Name), nil
	}
	if javaInheritedFieldEdge(e) && !tn.IsResolved {
		if target := javaInheritedFieldCandidate(ctx, e); target != nil {
			return applyResolvedDecision(ctx, e, target, basetypes.EvidenceModuleBinding, basetypes.OriginASTResolved, basetypes.ResolverReasonResolvedTarget), nil
		}
		return false, nil
	}
	if e.Kind == basetypes.EdgeCalls && e.TargetModuleClass == basetypes.ModuleStandardLibrary && !tn.IsResolved &&
		stdlib.IsStdLib(tn.Language, tn.PkgName) {
		// Keep structured standard-library calls unresolved until the external
		// synthesis pass can materialize the canonical external node. Import/name
		// Fallback must preserve standard-library module and external-boundary provenance.
		return false, nil
	}
	targetName := toNodeSymbolName(tn)
	if targetName != "" && !tn.IsResolved && (e.Kind == basetypes.EdgeReads || e.Kind == basetypes.EdgeWrites) {
		if resolved, err := r.resolveCatalogField(ctx, e, targetName); resolved || err != nil {
			return resolved, err
		}
	}
	if e.Kind == basetypes.EdgeComposes && !tn.IsResolved {
		if target := resolveCompositionTargetNode(ctx, e); target != nil {
			setResolvedTypeRelation(ctx, e, target)
			return true, nil
		}
		annotateCompositionTargetFailure(e, compositionTargetFailureReason(ctx, e), compositionTargetCandidates(ctx, e))
		return false, nil
	}
	if targetName != "" && !tn.IsResolved {
		if resolved, err := r.resolveImportedTypeReference(ctx, e, &tn, targetName); resolved || err != nil {
			return resolved, err
		}
		request.Target = tn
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
			if resolved, err := r.resolveImportedExtension(ctx, e, receiverMethod); resolved || err != nil {
				return resolved, err
			}
			if receiverConstraintModeFor(ctx, e) != receiverConstraintInactive {
				return r.resolveUnmatchedReceiverCall(ctx, e, tn, receiverMethod)
			}
		}
		if e.Kind == basetypes.EdgeCalls && !hasReceiverHint(e) {
			if resolved, err := r.resolveImportedExtension(ctx, e, targetName); resolved || err != nil {
				return resolved, err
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
		if r.resolveIncludedCatalogCall(ctx, e) {
			return true, nil
		}
		if imported, ok := importedSymbolFromRequest(request); ok {
			if r.resolveImportedSymbol(ctx, e, imported) {
				return true, nil
			}
			if resolved, err := r.resolveCatalogImportedValue(ctx, e, imported); resolved || err != nil {
				return resolved, err
			}
			if resolved, err := r.resolveCatalogImportedCallable(ctx, e, tn, imported); resolved || err != nil {
				return resolved, err
			}
			return r.resolveUnmatchedImportedSymbol(ctx, e, tn, imported), nil
		}
		if resolved, err := r.resolveBuiltinSymbol(ctx, e, tn, targetName); err != nil {
			return false, err
		} else if resolved {
			return true, nil
		}
		if resolved, err := r.resolveCatalogPreludeCallable(ctx, e, tn); resolved || err != nil {
			return resolved, err
		}
		if e.Kind == basetypes.EdgeArgOf {
			if r.resolveArgOfByCallsite(ctx, e, targetName) {
				return true, nil
			}
			if resolved, err := r.resolveCatalogImportedCallable(ctx, e, tn, importedSymbol{
				name: targetName, importPath: tn.PkgName, moduleClass: e.TargetModuleClass,
			}); resolved || err != nil {
				return resolved, err
			}
			return r.resolveSyntheticUnresolved(ctx, e, tn, targetName), nil
		}
		if tn.PkgName != "" {
			catalogImport := importedSymbol{name: targetName, importPath: tn.PkgName, moduleClass: e.TargetModuleClass}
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
					catalogImport = imported
				}
			}
			if resolved, err := r.resolveCatalogImportedValue(ctx, e, catalogImport); resolved || err != nil {
				return resolved, err
			}
			if resolved, err := r.resolveCatalogImportedCallable(ctx, e, tn, catalogImport); resolved || err != nil {
				return resolved, err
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
		if e.Kind == basetypes.EdgeCalls && tn.NodeKind != basetypes.KindMethod && tn.PkgName == "" && exactImportPath(e) == "" {
			if recorded, err := r.resolveUnresolvedFunctionCandidates(ctx, e, targetName); err != nil {
				return false, err
			} else if recorded {
				return true, nil
			}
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

// resolveCatalogImportedValue materializes an exact external global for a qualified read.
func (r *Resolver) resolveCatalogImportedValue(ctx *ResolverContext, edge *basetypes.Edge, imported importedSymbol) (bool, error) {
	if r == nil || r.graph == nil || ctx == nil || edge == nil || edge.Kind != basetypes.EdgeReads || imported.importPath == "" || imported.name == "" {
		return false, nil
	}
	language := edgeLanguage(edge)
	kind, name, packagePath := basetypes.NodeKind(""), "", ""
	moduleClass, systemLayer := basetypes.ModuleDependency, basetypes.SystemLayerNone
	if global, ok := stdlib.LookupGlobal(language, imported.importPath, imported.name); ok {
		kind, name, packagePath = global.Kind, global.Name, global.PackagePath
		moduleClass, systemLayer = basetypes.ModuleStandardLibrary, basetypes.SystemLayerStdlib
	} else if global, ok := externalapi.LookupGlobal(language, imported.importPath, imported.name); ok {
		kind, name, packagePath = global.Kind, global.Name, global.PackagePath
	}
	if kind == "" || edge.ResolutionEvidence&basetypes.EvidenceExplicitImport == 0 {
		return false, nil
	}
	toNode := basetypes.ToNode{
		NodeKind: kind, Name: name, QualName: packagePath + "." + name,
		PkgName: packagePath, Language: language, SystemLayer: systemLayer, IsResolved: true,
	}
	node, err := graph_store.MaterializeExternalNode(toNode)
	if err != nil {
		return false, err
	}
	registry, _ := r.graph.(graph_store.ScopeRegistry)
	if err := graph_store.PopulateNodeScopeContext(ctx.context, registry, node, r.callerNode(ctx, edge)); err != nil {
		return false, err
	}
	node.ModuleClass = moduleClass
	node.SystemLayer = systemLayer
	node.ResolutionState = basetypes.ResolutionExternal
	node.DeclarationOrigin = basetypes.DeclarationSynthetic
	node.Meta = syntheticNodeMeta(nil)
	node.InitNodeID()
	if err := ensureResolverNode(ctx, r.graph, node); err != nil {
		return false, err
	}
	edge.TargetModuleClass = moduleClass
	edge.ResolutionState = basetypes.ResolutionExternal
	edge.TargetRelation = basetypes.RelationExternalModule
	edge.Origin = basetypes.OriginASTResolved
	return queueResolverRetarget(ctx, edge, node.ID), nil
}

// resolveCatalogField materializes a field only when package, receiver type, and field name match an exact catalog entry.
func (r *Resolver) resolveCatalogField(ctx *ResolverContext, edge *basetypes.Edge, name string) (bool, error) {
	receiverTypeRaw := ""
	if edge != nil && edge.Meta != nil {
		receiverTypeRaw, _ = edge.Meta[basetypes.MetaReceiverType].(string)
	}
	receiverTypeRaw = strings.TrimLeft(strings.TrimSpace(receiverTypeRaw), "*")
	packagePath, receiverType := exactImportPath(edge), simpleTypeName(receiverTypeRaw)
	if r == nil || r.graph == nil || ctx == nil || receiverType == "" || name == "" {
		return false, nil
	}
	if packagePath == "" {
		// A fully qualified API return type carries package identity even when the caller imports only its wrapper package.
		if qualifiedPackage, qualifiedType := splitReceiverType(receiverTypeRaw); qualifiedPackage != "" {
			packagePath, receiverType = qualifiedPackage, qualifiedType
		}
	}
	if packagePath == "" {
		packagePath = inferCatalogFieldImportPath(ctx, edge, receiverType, name)
	}
	if packagePath == "" {
		return false, nil
	}
	fieldType, moduleClass, ok := "", basetypes.ModuleUnknown, false
	if value, found := stdlib.LookupFieldType(edgeLanguage(edge), packagePath, receiverType, name); found {
		fieldType, moduleClass, ok = value, basetypes.ModuleStandardLibrary, true
	} else if value, found := externalapi.LookupFieldType(edgeLanguage(edge), packagePath, receiverType, name); found {
		fieldType, moduleClass, ok = value, basetypes.ModuleDependency, true
	}
	if !ok {
		return false, nil
	}
	fallback := ctx.nodeByID[edge.From]
	toNode := basetypes.ToNode{
		NodeKind: basetypes.KindField, Name: name, QualName: packagePath + "." + receiverType + "." + name,
		PkgName: packagePath, TypeName: receiverType, Language: edgeLanguage(edge), IsResolved: true,
	}
	node, err := graph_store.MaterializeExternalNode(toNode)
	if err != nil {
		return false, err
	}
	registry, _ := r.graph.(graph_store.ScopeRegistry)
	if err := graph_store.PopulateNodeScopeContext(ctx.context, registry, node, fallback); err != nil {
		return false, err
	}
	node.ModuleClass = moduleClass
	node.ResolutionState = basetypes.ResolutionExternal
	node.DeclarationOrigin = basetypes.DeclarationSynthetic
	node.Meta = syntheticNodeMeta(map[string]any{basetypes.MetaReceiver: receiverType, basetypes.MetaFieldType: fieldType})
	node.InitNodeID()
	if err := ensureResolverNode(ctx, r.graph, node); err != nil {
		return false, err
	}
	edge.TargetModuleClass = moduleClass
	edge.ResolutionState = basetypes.ResolutionExternal
	edge.Origin = basetypes.OriginASTResolved
	return queueResolverRetarget(ctx, edge, node.ID), nil
}

// inferCatalogFieldImportPath selects a package only when one imported catalog exposes the exact receiver field.
func inferCatalogFieldImportPath(ctx *ResolverContext, edge *basetypes.Edge, receiverType, name string) string {
	key := ctx.importBindingFileKeyForEdge(edge)
	selected := ""
	for _, binding := range ctx.bindingsByFile[key] {
		path := binding.ImportPath
		_, std := stdlib.LookupFieldType(edgeLanguage(edge), path, receiverType, name)
		_, external := externalapi.LookupFieldType(edgeLanguage(edge), path, receiverType, name)
		if !std && !external {
			continue
		}
		if selected != "" && selected != path {
			return ""
		}
		selected = path
	}
	return selected
}

// resolveCatalogImportedCallable materializes an imported callable backed by exact catalog evidence.
func (r *Resolver) resolveCatalogImportedCallable(ctx *ResolverContext, edge *basetypes.Edge, target basetypes.ToNode, imported importedSymbol) (bool, error) {
	if r == nil || r.graph == nil || ctx == nil || edge == nil {
		return false, nil
	}
	language := target.Language
	if language == "" {
		language = languageHint(edge, r.callerNode(ctx, edge))
	}
	packagePath := stdlib.CanonicalPackagePath(language, imported.importPath)
	name := imported.name
	kind := catalogNamespaceCallableKind(edge, target, language, packagePath, name)
	if kind == basetypes.KindFunction {
		target.TypeName = ""
	}
	if packagePath == "" || name == "" || (kind != basetypes.KindFunction && kind != basetypes.KindMethod) {
		return false, nil
	}
	var arity *basetypes.ArityRange
	exact := false
	moduleClass := basetypes.ModuleStandardLibrary
	switch kind {
	case basetypes.KindFunction:
		if function, ok := stdlib.LookupFunction(language, packagePath, name); ok {
			function, ok = stdlib.MatchFunction(function, callshape.FromEdge(edge))
			if !ok {
				return false, nil
			}
			arity, exact = function.ArgCount, true
		} else if factory, ok := stdlib.LookupFactoryReturn(language, packagePath, name); ok {
			if !stdlib.ArityCompatible(factory.ArgCount, edgeCallArgCount(edge, target)) {
				return false, nil
			}
			arity, exact = factory.ArgCount, true
		} else if function, ok := externalapi.LookupFunction(language, packagePath, name); ok {
			if !stdlib.ArityCompatible(function.ArgCount, edgeCallArgCount(edge, target)) {
				return false, nil
			}
			arity, exact, moduleClass = function.ArgCount, true, basetypes.ModuleDependency
		}
	case basetypes.KindMethod:
		if target.TypeName == "" {
			return false, nil
		}
		packagePath = catalogReceiverPackage(language, packagePath, target.TypeName)
		if method, ok := stdlib.LookupReceiverMethod(language, packagePath, target.TypeName, name); ok && method.ReceiverPackage == "" {
			shape := callshape.FromEdge(edge)
			shape.Arity = receiverCallArgCount(edge)
			method, ok = stdlib.MatchMethod(method, shape)
			if !ok {
				return false, nil
			}
			arity, exact = method.ArgCount, true
		} else if method, ok := externalapi.LookupReceiverMethod(language, packagePath, target.TypeName, name); ok && method.ReceiverPackage == "" {
			if !stdlib.ArityCompatible(method.ArgCount, receiverCallArgCount(edge)) {
				return false, nil
			}
			arity, exact, moduleClass = method.ArgCount, true, basetypes.ModuleDependency
		}
	}
	fallbackAllowed := moduleClass == basetypes.ModuleStandardLibrary && r.stdlibCallableFallbackEnabled && stdlib.AllowsCallableFallback(language, packagePath, kind)
	if !exact && !fallbackAllowed {
		return false, nil
	}
	if imported.moduleClass != moduleClass && edge.ResolutionEvidence&basetypes.EvidenceExplicitImport == 0 {
		return false, nil
	}

	fallback := ctx.nodeByID[edge.From]
	if fallback == nil {
		var err error
		fallback, err = graph_store.ReadNodeStrict(ctx.context, r.graph, edge.From)
		if err != nil {
			return false, err
		}
	}
	toNode := basetypes.ToNode{
		NodeKind: kind, Name: name, PkgName: packagePath, TypeName: target.TypeName,
		Language: language, ArgCount: arity, IsResolved: true,
	}
	if fallback != nil {
		toNode.ScopeID = fallback.ScopeID
	}
	persisted, err := graph_store.MaterializeExternalNode(toNode)
	if err != nil {
		return false, err
	}
	registry, _ := r.graph.(graph_store.ScopeRegistry)
	if err := graph_store.PopulateNodeScopeContext(ctx.context, registry, persisted, fallback); err != nil {
		return false, err
	}
	persisted.ModuleClass = moduleClass
	if moduleClass == basetypes.ModuleStandardLibrary {
		persisted.SystemLayer = basetypes.SystemLayerStdlib
	}
	persisted.ResolutionState = basetypes.ResolutionExternal
	persisted.DeclarationOrigin = basetypes.DeclarationSynthetic
	persisted.Meta = syntheticNodeMeta(map[string]any{basetypes.MetaExternalCall: true})
	if kind == basetypes.KindMethod && name == target.TypeName && edgeHasBoolMeta(edge, basetypes.MetaIsConstructor) {
		persisted.Meta[basetypes.MetaIsConstructor] = true
	}
	persisted.InitNodeID()
	if err := ensureResolverNode(ctx, r.graph, persisted); err != nil {
		return false, err
	}
	edge.TargetModuleClass = moduleClass
	edge.ResolutionState = basetypes.ResolutionExternal
	edge.TargetRelation = basetypes.RelationExternalModule
	edge.ResolutionEvidence |= basetypes.EvidenceExplicitImport
	if exact {
		if edge.Meta != nil {
			delete(edge.Meta, basetypes.MetaCallableFallback)
		}
		edge.ResolutionEvidence |= basetypes.EvidenceSystemCatalog
		edge.Origin = basetypes.OriginASTResolved
	} else {
		if edge.Meta == nil {
			edge.Meta = make(map[string]any)
		}
		edge.Meta[basetypes.MetaCallableFallback] = true
		edge.ResolutionEvidence |= basetypes.EvidenceHeuristic
		edge.Origin = basetypes.OriginASTInferred
	}
	changed := queueResolverRetarget(ctx, edge, persisted.ID)
	if !changed {
		if err := r.graph.PersistEdgeAttributesContext(ctx.context, edge); err != nil {
			return false, err
		}
	}
	return true, nil
}
func (ctx *ResolverContext) buildReachabilityIndex(g graph_store.ContextFactReader) error {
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
	for key, bindings := range ctx.bindingsByFile {
		for _, binding := range bindings {
			if owner := ctx.fileOwnerForUnit(binding.TargetUnitID); owner != nil {
				add(key.filePath, canonicalGraphDir(owner.FilePath))
				continue
			}
			ctx.addReachableImportDir(key.filePath, binding.ImportPath, add)
		}
	}
	return nil
}

// resolveExternalMethod creates a canonical external method node for a typed receiver.
func (r *Resolver) resolveExternalMethod(ctx *ResolverContext, edge *basetypes.Edge, spec resolverMethodSpec) (bool, error) {
	if r == nil || r.graph == nil || edge == nil || spec.packagePath == "" || spec.name == "" {
		return false, nil
	}
	if spec.moduleClass == basetypes.ModuleStandardLibrary {
		method, ok := stdlib.LookupReceiverMethod(spec.language, spec.packagePath, spec.receiverType, spec.name)
		shape := callshape.FromEdge(edge)
		shape.Arity = receiverCallArgCount(edge)
		if !ok {
			return false, nil
		}
		if _, ok = stdlib.MatchMethod(method, shape); !ok {
			return false, nil
		}
	}
	if !apiArityCompatible(spec.argCount, receiverCallArgCount(edge)) {
		return false, nil
	}
	fixed := spec.argCount == nil || spec.argCount.Max != nil
	if fixed && argumentcompat.EvaluateLanguage(spec.language, spec.paramTypes, argumentcompat.EdgeTypes(edge)) == basetypes.EvidenceConflict {
		return false, nil
	}
	node := &basetypes.Node{
		Kind:              basetypes.KindMethod,
		Name:              spec.name,
		PkgName:           spec.packagePath,
		TypeName:          spec.receiverType,
		Language:          spec.language,
		ModuleClass:       spec.moduleClass,
		ResolutionState:   basetypes.ResolutionExternal,
		DeclarationOrigin: basetypes.DeclarationSynthetic,
		Meta:              syntheticNodeMeta(map[string]any{basetypes.MetaExternalCall: true}),
	}
	if spec.name == spec.receiverType && edgeHasBoolMeta(edge, basetypes.MetaIsConstructor) {
		node.Meta[basetypes.MetaIsConstructor] = true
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
		PkgName:    spec.packagePath,
		TypeName:   spec.receiverType,
		Language:   spec.language,
		ScopeID:    node.ScopeID,
		ArgCount:   spec.argCount,
		IsResolved: true,
	}
	persisted, err := graph_store.MaterializeExternalNode(toNode)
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

// isCallableCandidate reports whether a node can be selected as a call target.
func isCallableCandidate(node *basetypes.Node) bool {
	return node != nil && !basetypes.IsCandidateNode(node) && (node.Kind == basetypes.KindFunction || node.Kind == basetypes.KindMethod || node.Kind == basetypes.KindClosure)
}
