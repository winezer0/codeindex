// Migrated declarations: callsite_index.go, import_bindings.go, lookup_indexes.go, method_set.go, resolve_alias.go, resolve_receiver.go, resolve_reexports.go, synthetic_unresolved.go.
package calltarget

import (
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/resolver/resolution"
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/parser/basetypes"
	"path"
	"strings"
)

// addImportAlias records the mapping from file-level import aliases to original symbol names.
func (ctx *ResolverContext) addImportAlias(edge *basetypes.Edge) {
	if edge == nil || edge.SourceFile == "" {
		return
	}
	key := ctx.importBindingFileKeyForEdge(edge)
	if _, persisted := ctx.persistedImportFiles[key]; persisted {
		ctx.attachPersistedImportTarget(edge)
	}
	if edge.Meta == nil && edge.Alias == "" {
		return
	}
	var importPath string
	if edge.Meta != nil {
		importPath, _ = edge.Meta[basetypes.MetaImportPath].(string)
		if importPath == "" {
			importPath, _ = edge.Meta[basetypes.MetaPath].(string)
		}
	}
	if importPath == "" {
		importPath = basetypes.ParseUnifiedNodeID(edge.To).PkgName
	}
	alias := edge.Alias
	if alias == "" {
		// Go's default package alias is the final import-path component. Keep
		// this binding so a local package named like a standard package (for
		// example ./handler/unsafe) is not classified by alias alone.
		alias = lastPathComp(canonicalGraphPath(importPath))
	}
	if alias == "" {
		return
	}
	var importedName string
	if edge.Meta != nil {
		importedName, _ = edge.Meta[basetypes.MetaImportedName].(string)
	}
	if importedName == "" {
		importedName = alias
	}
	aliases := ctx.importAliasesByFile[key]
	if aliases == nil {
		aliases = make(map[string]importedSymbol)
		ctx.importAliasesByFile[key] = aliases
	}
	aliases[alias] = importedSymbol{
		localName: alias, name: importedName, importPath: importPath,
		declaredPackageName: basetypes.ParseUnifiedNodeID(edge.To).PkgName,
		targetFileID:        edge.To, origin: edge.Origin,
		moduleClass: edge.TargetModuleClass, resolutionState: edge.ResolutionState,
	}
}

func exactReExportTargetFile(ctx *ResolverContext, edge *basetypes.Edge) *basetypes.Node {
	if ctx == nil || edge == nil {
		return nil
	}
	target := basetypes.ParseToNode(edge.To)
	importPath := strings.TrimSpace(target.PkgName)
	if edge.Meta != nil {
		if value, ok := edge.Meta[basetypes.MetaImportPath].(string); ok && strings.TrimSpace(value) != "" {
			importPath = strings.TrimSpace(value)
		}
	}
	if importPath == "" {
		return nil
	}
	if !strings.HasPrefix(importPath, ".") {
		return nil
	}
	base := canonicalGraphPath(importPath)
	if strings.HasPrefix(base, ".") {
		base = canonicalGraphPath(path.Join(path.Dir(canonicalGraphPath(edge.SourceFile)), base))
	}
	paths := []string{base}
	for _, extension := range []string{".ts", ".tsx", ".js", ".jsx", ".mjs", ".cjs"} {
		paths = append(paths, base+extension, path.Join(base, "index"+extension))
	}
	seen := make(map[string]struct{})
	var matched *basetypes.Node
	for _, candidatePath := range paths {
		candidate := ctx.fileByPath[canonicalGraphPath(candidatePath)]
		if candidate == nil {
			continue
		}
		if _, ok := seen[candidate.ID]; ok {
			continue
		}
		seen[candidate.ID] = struct{}{}
		if matched != nil && matched.ID != candidate.ID {
			return nil
		}
		matched = candidate
	}
	if matched != nil {
		return matched
	}
	if files := ctx.dirIndex[base]; len(files) == 1 {
		return files[0]
	}
	return nil
}

// applyImportBinding replaces a local import identifier with its persisted module path.
func (r *Resolver) applyImportBinding(ctx *ResolverContext, edge *basetypes.Edge, target *basetypes.ToNode) error {
	if r == nil || edge == nil || target == nil {
		return nil
	}
	aliases := importBindingAliases(edge, target)
	if len(aliases) == 0 {
		return nil
	}
	for _, alias := range aliases {
		if imported, ok := ctx.importedSymbolForEdge(edge, alias); ok && imported.importPath != "" {
			target.PkgName = imported.importPath
			markResolvedImportPath(edge, imported.importPath)
			applyReceiverImportBinding(edge, alias, imported.importPath)
			return nil
		}
	}
	scopedReader, ok := r.graph.(graph_store.ScopedImportBindingReader)
	if !ok {
		return nil
	}
	caller, err := graph_store.ReadNodeStrict(ctx.context, r.graph, edge.From)
	if err != nil {
		return err
	}
	if caller == nil || caller.FilePath == "" {
		return nil
	}
	if caller.ScopeID == "" {
		return nil
	}
	bindings, err := scopedReader.ListImportBindingsInScopeContext(ctx.context, scope.CodeScope{WorkspaceID: caller.WorkspaceID, RepoPrefix: caller.RepoPrefix, ProjectID: caller.ProjectID, ScopeID: caller.ScopeID}, caller.FilePath)
	if err != nil {
		return err
	}
	for _, binding := range bindings {
		if containsString(aliases, binding.LocalName) && binding.ImportPath != "" {
			target.PkgName = binding.ImportPath
			markResolvedImportPath(edge, binding.ImportPath)
			applyReceiverImportBinding(edge, binding.LocalName, binding.ImportPath)
			return nil
		}
	}
	return nil
}

func (r *Resolver) resolveReceiverCall(ctx *ResolverContext, request resolution.Request, methodName string) (bool, error) {
	e := request.Edge
	receiverType := request.Receiver.TypeName
	mode := receiverConstraintModeFor(ctx, e)
	if receiverType != "" && receiverTypeIsInterface(ctx, e) {
		if candidate := interfaceReceiverCandidate(ctx, e, methodName); candidate != nil {
			queueResolverRetarget(ctx, e, candidate.ID)
			applyResolvedDecision(e, candidate, basetypes.EvidenceReceiverType|basetypes.EvidenceTypeInference, basetypes.OriginASTResolved, "interface_receiver")
			return e.To == candidate.ID && e.ResolutionState == basetypes.ResolutionResolved, nil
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
		applyResolvedDecision(e, candidate, basetypes.EvidenceReceiverType, origin, "typed_receiver")
		return e.To == candidate.ID && e.ResolutionState == basetypes.ResolutionResolved, nil
	}
	if spec, ok := lookupReceiverAPI(e, receiverType, methodName); ok {
		return r.resolveExternalMethod(ctx, e, spec)
	}
	return false, nil
}

// promotedMethodDepth returns the shortest valid Go embedding path.
func (ctx *ResolverContext) promotedMethodDepth(edge *basetypes.Edge, receiverType string, candidate *basetypes.Node) (int, bool) {
	owner := methodOwnerTypeNode(ctx, candidate)
	if owner == nil {
		return 0, false
	}
	rawReceiver := receiverType
	if edge != nil && edge.Meta != nil {
		if value, ok := edge.Meta[basetypes.MetaReceiverType].(string); ok && value != "" {
			rawReceiver = value
		}
	}
	root := methodSetTypeNode(ctx, edge, rawReceiver, ctx.nodeByID[edge.From])
	if root == nil {
		return 0, false
	}
	rootPointer := typeRefIsPointer(rawReceiver)
	type queueItem struct {
		typeID  string
		pointer bool
		depth   int
	}
	queue := []queueItem{{typeID: root.ID, pointer: rootPointer}}
	seen := map[string]bool{methodSetVisitKey(root.ID, rootPointer): true}
	for len(queue) > 0 {
		current := queue[0]
		queue = queue[1:]
		for _, relation := range ctx.methodSetParents[current.typeID] {
			pointer := current.pointer || relation.pointer
			depth := current.depth + 1
			if relation.targetID == owner.ID && methodReceiverAllowed(candidate, pointer) {
				return depth, true
			}
			key := methodSetVisitKey(relation.targetID, pointer)
			if seen[key] {
				continue
			}
			seen[key] = true
			queue = append(queue, queueItem{typeID: relation.targetID, pointer: pointer, depth: depth})
		}
	}
	return 0, false
}

// resolveImportedSymbol resolves an alias symbol by the import edge's exact target file or structured import path.
func (r *Resolver) resolveImportedSymbol(ctx *ResolverContext, edge *basetypes.Edge, imported importedSymbol) bool {
	targetFile := ctx.nodeByID[imported.targetFileID]
	if isTypeReferenceEdge(edge.Kind) {
		candidates := typeCandidates(ctx.nodesByName[imported.name])
		if candidate := uniqueTypeCandidateInFile(candidates, targetFile); candidate != nil {
			return resolveAliasCandidate(ctx, edge, candidate)
		}
		if candidate := uniqueTypeCandidateInDirectory(candidates, targetFile); candidate != nil {
			return resolveAliasCandidate(ctx, edge, candidate)
		}
		if basetypes.IsExternalModuleClass(imported.moduleClass) || imported.importPath == "" {
			return false
		}
		if candidate := uniqueImportPathTypeCandidate(candidates, imported.importPath); candidate != nil {
			return resolveAliasCandidate(ctx, edge, candidate)
		}
		if r.resolveReExportedSymbol(ctx, newResolutionRequest(ctx, edge), imported) {
			return true
		}
		return false
	}
	candidates := filterCallCandidates(ctx, edge, ctx.nodesByName[imported.name], languageHint(edge, r.callerNode(ctx, edge)))
	candidates = filterCandidatesByEdgeTargetKind(edge, candidates)
	if candidate := uniqueCandidateInFile(candidates, targetFile); candidate != nil {
		return resolveAliasCandidate(ctx, edge, candidate)
	}
	if candidate := uniqueCandidateInDirectory(candidates, targetFile); candidate != nil {
		return resolveAliasCandidate(ctx, edge, candidate)
	}
	if basetypes.IsExternalModuleClass(imported.moduleClass) || imported.importPath == "" {
		return false
	}
	if candidate := uniqueImportPathCandidate(candidates, imported.importPath); candidate != nil {
		return resolveAliasCandidate(ctx, edge, candidate)
	}
	if r.resolveReExportedSymbol(ctx, newResolutionRequest(ctx, edge), imported) {
		return true
	}
	annotateCandidateEvidence(edge, candidates, "import_path_or_basename", "resolve_import_alias_weak_path", imported.importPath, imported.name)
	return false
}

// importedSymbolFromImportEdges recovers exact alias metadata when a backend has not persisted its binding side table.
func (ctx *ResolverContext) importedSymbolFromImportEdges(edge *basetypes.Edge, alias string) (importedSymbol, bool) {
	if ctx == nil || edge == nil || alias == "" {
		return importedSymbol{}, false
	}
	wantKey := ctx.importBindingFileKeyForEdge(edge)
	for _, candidate := range ctx.edges {
		if candidate == nil || candidate.Kind != basetypes.EdgeImports ||
			canonicalGraphPath(candidate.SourceFile) != wantKey.filePath ||
			ctx.importBindingFileKeyForEdge(candidate).scopeID != wantKey.scopeID {
			continue
		}
		importPath := ""
		if candidate.Meta != nil {
			importPath, _ = candidate.Meta[basetypes.MetaImportPath].(string)
			if importPath == "" {
				importPath, _ = candidate.Meta[basetypes.MetaPath].(string)
			}
		}
		if importPath == "" {
			importPath = basetypes.ParseUnifiedNodeID(candidate.To).PkgName
		}
		candidateAlias := candidate.Alias
		if candidateAlias == "" {
			candidateAlias = lastPathComp(canonicalGraphPath(importPath))
		}
		if candidateAlias != alias || importPath == "" {
			continue
		}
		return importedSymbol{
			localName: candidateAlias, name: importName(candidate, candidateAlias),
			importPath: importPath, declaredPackageName: basetypes.ParseUnifiedNodeID(candidate.To).PkgName,
			targetFileID: candidate.To, origin: candidate.Origin,
			moduleClass: candidate.TargetModuleClass, resolutionState: candidate.ResolutionState,
		}, true
	}
	return importedSymbol{}, false
}

func (r *Resolver) resolveSyntheticUnresolved(ctx *ResolverContext, e *basetypes.Edge, tn basetypes.ToNode, targetName string) bool {
	if !syntheticEligibleEdge(e.Kind) || targetName == "" {
		return false
	}
	if ctx == nil {
		return false
	}
	language := tn.Language
	if language == "" {
		if caller := ctx.nodeByID[e.From]; caller != nil {
			language = caller.Language
		}
	}
	inheritSyntheticContext(ctx, e, &tn, &language)
	nodeKind := syntheticNodeKind(e.Kind, tn.NodeKind)
	toNode := basetypes.ToNode{
		NodeKind:   nodeKind,
		Name:       targetName,
		TypeName:   tn.TypeName,
		Method:     tn.Method,
		PkgName:    tn.PkgName,
		ScopeID:    tn.ScopeID,
		Language:   language,
		ArgCount:   tn.ArgCount,
		IsResolved: false,
	}
	newTo := toNode.ToNodeID()
	queueResolverRetarget(ctx, e, newTo)
	if e.To != newTo {
		return false
	}
	e.ResolutionState = basetypes.ResolutionUnresolved
	e.Origin = syntheticOrigin(e.Kind)
	markSyntheticEdge(e, syntheticResolverReason(e.Kind))
	annotateSyntheticCandidates(ctx, e, targetName, nodeKind)
	return true
}

type resolvedCallsiteKey struct {
	from     string
	to       string
	kind     basetypes.EdgeKind
	file     string
	line     int
	argCount string
}
