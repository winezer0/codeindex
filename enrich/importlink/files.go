package importlink

import (
	"context"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/langmeta/stdlib"
)

var importProbeExts = []string{"", ".go", ".ts", ".tsx", ".js", ".jsx", ".py", ".php", ".kt", ".java", ".cs", ".c", ".h", ".cpp", ".hpp", ".rs"}

// ResolveFileImports deterministically links import paths to existing file nodes.
func ResolveFileImports(ctx context.Context, g graph_store.ContextGraphWriter) (int, error) {
	if g == nil {
		return 0, nil
	}
	resolved := 0
	snapshot, err := readImportSnapshot(ctx, g, true, false, false)
	if err != nil {
		return 0, err
	}
	files := buildFileIndexFromNodes(snapshot.files)
	var batch []graph_store.EdgeReindex
	for _, e := range snapshot.edges {
		importPath, ok := parseImportTarget(edgeTarget(e))
		if !ok {
			continue
		}
		if file := findImportFile(files, e, importPath); file != nil {
			reindex, _ := graph_store.RetargetEdgeWithOrigin(e, file.ID, basetypes.OriginASTResolved)
			batch = append(batch, reindex)
			resolved++
			continue
		}
		if e.Meta != nil && e.Meta[basetypes.MetaResolverReason] == basetypes.ResolverReasonAmbiguousFallback {
			if err := g.PersistEdgeAttributesContext(ctx, e); err != nil {
				return resolved, err
			}
		}
	}
	if len(batch) > 0 {
		if err := g.ReindexEdgesContext(ctx, batch); err != nil {
			return resolved, err
		}
	}
	return resolved, nil
}

// ResolveExternalImports deterministically materializes still-unlinked external imports as module nodes.
func ResolveExternalImports(ctx context.Context, g graph_store.ContextGraphWriter) (int, error) {
	if g == nil {
		return 0, nil
	}
	var snapshot importReadSnapshot
	var pendingNodes map[string]*basetypes.Node
	var existingModules map[string]*basetypes.Node
	oldKeys := make(map[*basetypes.Edge]basetypes.EdgeKey)
	err := withImportReadSession(ctx, g, func(reader graph_store.ContextReader) error {
		var err error
		edges, readErr := graph_store.ReadEdgesByKindStrict(ctx, reader, basetypes.EdgeImports)
		err = readErr
		if err != nil {
			return err
		}
		snapshot.edges = slices.Collect(edges)
		ids := make([]string, 0, len(snapshot.edges))
		seen := make(map[string]struct{}, len(snapshot.edges))
		for _, edge := range snapshot.edges {
			importPath, ok := parseImportTarget(edgeTarget(edge))
			if !ok {
				continue
			}
			oldKeys[edge] = basetypes.EdgeKeyOf(edge)
			id := externalModuleID(edge, importPath)
			if _, ok := seen[id]; !ok {
				seen[id] = struct{}{}
				ids = append(ids, id)
			}
		}
		existing, err := reader.GetNodesByIDsContext(ctx, ids)
		if err != nil {
			return err
		}
		moduleNodes, err := graph_store.ReadNodesByKindStrict(ctx, reader, basetypes.KindModule)
		if err != nil {
			return err
		}
		modules := slices.Collect(moduleNodes)
		sort.SliceStable(modules, func(i, j int) bool { return modules[i].ID < modules[j].ID })
		existingModules = make(map[string]*basetypes.Node)
		for _, module := range modules {
			if module == nil || module.PkgName == "" {
				continue
			}
			key := module.PkgName + "\x00" + module.Language
			if _, ok := existingModules[key]; !ok {
				existingModules[key] = module
			}
		}
		callerIDs := make([]string, 0, len(snapshot.edges))
		seenCallers := make(map[string]struct{})
		for _, edge := range snapshot.edges {
			if edge != nil && edge.From != "" {
				if _, ok := seenCallers[edge.From]; !ok {
					seenCallers[edge.From] = struct{}{}
					callerIDs = append(callerIDs, edge.From)
				}
			}
		}
		callers, err := reader.GetNodesByIDsContext(ctx, callerIDs)
		if err != nil {
			return err
		}
		pendingNodes = make(map[string]*basetypes.Node)
		for _, edge := range snapshot.edges {
			importPath, ok := parseImportTarget(edgeTarget(edge))
			if !ok {
				continue
			}
			if isLocalLookingImport(edge, importPath) {
				markLocalMiss(edge)
			} else {
				edge.TargetModuleClass = externalImportClass(edge, importPath)
				edge.ResolutionState = basetypes.ResolutionExternal
				edge.Origin = basetypes.OriginASTInferred
			}
			if caller := callers[edge.From]; caller != nil {
				if edge.Meta == nil {
					edge.Meta = make(map[string]any)
				}
				edge.Meta[basetypes.MetaScopeID] = caller.ScopeID
				edge.Meta[basetypes.MetaRepoPrefix] = caller.RepoPrefix
				edge.Meta[basetypes.MetaWorkspaceID] = caller.WorkspaceID
				edge.Meta[basetypes.MetaProjectID] = caller.ProjectID
			}
			node := externalModuleNode(edge, importPath)
			if existing[node.ID] == nil {
				if shared := existingModules[importPath+"\x00"+node.Language]; shared != nil {
					node.ID = shared.ID
				} else {
					pendingNodes[node.ID] = node
				}
			}
			if node.ID == "" {
				continue
			}
			if existing[node.ID] == nil && pendingNodes[node.ID] == nil {
				// The ID may have been replaced by an existing shared module.
				existing[node.ID] = &basetypes.Node{ID: node.ID}
			}
			edge.To = node.ID
			if edge.Origin != basetypes.OriginSpeculative {
				edge.Origin = basetypes.OriginASTInferred
			}
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	if len(pendingNodes) > 0 {
		nodes := make([]*basetypes.Node, 0, len(pendingNodes))
		for _, node := range pendingNodes {
			nodes = append(nodes, node)
		}
		if err := g.AddBatchContext(ctx, nodes, nil); err != nil {
			return 0, err
		}
	}
	resolved := 0
	var batch []graph_store.EdgeReindex
	for _, edge := range snapshot.edges {
		if edge == nil || (edge.Origin != basetypes.OriginASTInferred && edge.Origin != basetypes.OriginSpeculative) {
			continue
		}
		if node := pendingNodes[edge.To]; node != nil {
			edge.To = node.ID
		}
		oldKey, tracked := oldKeys[edge]
		if !tracked {
			continue
		}
		batch = append(batch, graph_store.NewEdgeReindex(edge, oldKey))
		resolved++
	}
	if len(batch) > 0 {
		if err := g.ReindexEdgesContext(ctx, batch); err != nil {
			return resolved, err
		}
	}
	return resolved, nil
}
func edgeTarget(e *basetypes.Edge) string {
	if e == nil {
		return ""
	}
	return e.To
}
func findImportFile(idx *fileIndex, e *basetypes.Edge, importPath string) *basetypes.Node {
	for _, candidate := range importPathCandidates(e, importPath) {
		if file := idx.exact(candidate); file != nil {
			return file
		}
	}
	matchPath := structuredImportPath(e, importPath)
	if candidates := idx.inDir(matchPath); len(candidates) == 1 {
		return candidates[0]
	}
	if last := lastPathComp(matchPath); last != "" {
		if file, candidates := idx.uniqueByName(last); file != nil {
			return file
		} else {
			annotateImportCandidates(e, candidates, "file_name")
		}
		candidates := idx.inLastDir(last)
		if len(candidates) == 1 {
			return candidates[0]
		}
	}
	return nil
}
func importPathCandidates(e *basetypes.Edge, importPath string) []string {
	base := normalizeImportPath(importPath)
	var out []string
	if structured := structuredImportPath(e, base); structured != base {
		out = append(out, structured)
	}
	out = append(out, languagePathCandidates(e, base)...)
	if e.TargetModuleClass == basetypes.ModuleLocalProject {
		sourceDir := importSourceDir(e)
		out = append(out, filepath.ToSlash(filepath.Clean(filepath.Join(sourceDir, base))))
	}
	out = append(out, base)
	if strings.Contains(base, ".") && !strings.Contains(base, "/") {
		out = append(out, strings.ReplaceAll(base, ".", "/"))
	}
	if strings.HasPrefix(base, "./") || strings.HasPrefix(base, "../") {
		if sourceDir := importSourceDir(e); sourceDir != "" {
			out = append(out, filepath.ToSlash(filepath.Clean(filepath.Join(sourceDir, base))))
		}
	}
	return uniqueStrings(out)
}
func structuredImportPath(edge *basetypes.Edge, fallback string) string {
	if edge == nil || edge.Meta == nil {
		return fallback
	}
	path, _ := edge.Meta[basetypes.MetaImportPath].(string)
	if path == "" {
		return fallback
	}
	return normalizeImportPath(path)
}
func languagePathCandidates(e *basetypes.Edge, path string) []string {
	sourceDir := importSourceDir(e)
	if strings.Contains(path, "__DIR__") {
		path = strings.ReplaceAll(path, "__DIR__", sourceDir)
		path = strings.NewReplacer(" . ", "", "'", "", "\"", "").Replace(path)
		return []string{path}
	}
	if strings.HasPrefix(path, "crate::") {
		return rustPathCandidates("", strings.TrimPrefix(path, "crate::"))
	}
	if strings.HasPrefix(path, "self::") {
		return rustPathCandidates(sourceDir, strings.TrimPrefix(path, "self::"))
	}
	if strings.HasPrefix(path, "super::") {
		return rustPathCandidates(sourceDir, strings.TrimPrefix(path, "super::"))
	}
	return nil
}
func rustPathCandidates(baseDir, path string) []string {
	parts := strings.Split(strings.ReplaceAll(path, "::", "/"), "/")
	var out []string
	for end := len(parts); end > 0; end-- {
		allParts := append([]string{baseDir}, parts[:end]...)
		modulePath := filepath.ToSlash(filepath.Join(allParts...))
		out = append(out, modulePath+".rs", modulePath+"/mod.rs")
	}
	return out
}
func normalizeImportPath(importPath string) string {
	importPath = strings.TrimSpace(importPath)
	importPath = strings.Trim(importPath, "\"'")
	return filepath.ToSlash(importPath)
}
func importSourceDir(e *basetypes.Edge) string {
	if e == nil || e.SourceFile == "" {
		return ""
	}
	dir := filepath.ToSlash(filepath.Dir(e.SourceFile))
	if dir == "." {
		return ""
	}
	return dir
}
func uniqueStrings(values []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(values))
	for _, value := range values {
		if value == "" || seen[value] {
			continue
		}
		seen[value] = true
		out = append(out, value)
	}
	return out
}
func lastPathComp(path string) string {
	parts := strings.Split(filepath.ToSlash(path), "/")
	if len(parts) == 0 {
		return path
	}
	return parts[len(parts)-1]
}
func isLocalLookingImport(e *basetypes.Edge, importPath string) bool {
	if e == nil {
		return false
	}
	if basetypes.IsLocalModuleClass(e.TargetModuleClass) {
		return true
	}
	return strings.HasPrefix(importPath, "./") || strings.HasPrefix(importPath, "../") ||
		strings.Contains(importPath, "__DIR__") || strings.HasPrefix(importPath, "crate::") ||
		strings.HasPrefix(importPath, "self::") || strings.HasPrefix(importPath, "super::")
}
func markLocalMiss(e *basetypes.Edge) {
	e.ResolutionState = basetypes.ResolutionMissing
	e.Origin = basetypes.OriginSpeculative
	if e.Meta == nil {
		e.Meta = make(map[string]any)
	}
	e.Meta[basetypes.MetaResolverReason] = basetypes.ResolverReasonLocalMiss
}
func externalModuleID(e *basetypes.Edge, importPath string) string {
	return externalModuleNode(e, importPath).ID
}
func externalModuleNode(e *basetypes.Edge, importPath string) *basetypes.Node {
	toNode := basetypes.ToNode{
		NodeKind:   basetypes.KindModule,
		Name:       basetypes.ShortModuleName(importPath),
		PkgName:    importPath,
		Language:   edgeLanguage(e),
		ImportType: basetypes.ImportTypePackage,
		IsResolved: true,
	}
	if toNode.Name == "" {
		toNode.Name = importPath
	}
	toNode = basetypes.CanonicalExternalTarget(toNode)
	// ImportType is parser-only identity; persisted module Nodes do not carry
	// it, so the edge target must use the same canonical ID as the Node.
	toNode.ImportType = ""
	var repoPrefix, workspaceID, projectID string
	if e != nil && e.Meta != nil {
		toNode.ScopeID, _ = e.Meta[basetypes.MetaScopeID].(string)
		repoPrefix, _ = e.Meta[basetypes.MetaRepoPrefix].(string)
		workspaceID, _ = e.Meta[basetypes.MetaWorkspaceID].(string)
		projectID, _ = e.Meta[basetypes.MetaProjectID].(string)
	}
	// The canonical source endpoint is the authoritative scope for a module
	// imported by that file. Metadata can be absent on legacy edges; deriving
	// from the source prevents a module node from falling into the repository
	// root or another repo's scope during scoped enrichment.
	if e != nil {
		from := basetypes.ToNodeFromID(e.From)
		if from.ID != "" {
			if toNode.ScopeID == "" {
				toNode.ScopeID = from.ScopeID
			}
			if repoPrefix == "" {
				repoPrefix = from.RepoPrefix
			}
			if workspaceID == "" {
				workspaceID = from.WorkspaceID
			}
			if projectID == "" {
				projectID = from.ProjectID
			}
		}
	}
	if projectID != "" && repoPrefix != "" && workspaceID != "" {
		if scoped, err := scope.BuildScopeID(workspaceID, repoPrefix, projectID); err == nil {
			toNode.ScopeID = scoped
		}
	}
	nodeID := toNode.ToNodeID()
	moduleClass := externalImportClass(e, importPath)
	return &basetypes.Node{
		ID:         nodeID,
		Kind:       basetypes.KindModule,
		Name:       toNode.Name,
		QualName:   toNode.QualName,
		PkgName:    importPath,
		Language:   toNode.Language,
		ScopeID:    toNode.ScopeID,
		RepoPrefix: repoPrefix, WorkspaceID: workspaceID, ProjectID: projectID,
		ModuleClass: moduleClass, ResolutionState: externalNodeState(e),
		DeclarationOrigin: basetypes.DeclarationSynthetic,
		Meta:              externalModuleMeta(e.ResolutionState),
	}
}
func externalNodeState(edge *basetypes.Edge) basetypes.ResolutionState {
	if edge != nil && edge.ResolutionState == basetypes.ResolutionMissing {
		return basetypes.ResolutionMissing
	}
	return basetypes.ResolutionExternal
}
func externalModuleMeta(state basetypes.ResolutionState) map[string]any {
	meta := map[string]any{
		basetypes.MetaSynthetic: true,
	}
	if state == basetypes.ResolutionMissing {
		meta[basetypes.MetaResolverReason] = basetypes.ResolverReasonLocalMiss
	}
	return meta
}
func externalImportClass(e *basetypes.Edge, importPath string) basetypes.ModuleClass {
	if stdlib.IsStdLib(edgeLanguage(e), importPath) {
		return basetypes.ModuleStandardLibrary
	}
	if basetypes.IsExternalModuleClass(e.TargetModuleClass) {
		return e.TargetModuleClass
	}
	if basetypes.IsLocalModuleClass(e.TargetModuleClass) {
		return e.TargetModuleClass
	}
	if e.ResolutionEvidence&basetypes.EvidenceExplicitImport != 0 {
		return basetypes.ModuleDependency
	}
	return basetypes.ModuleUnknown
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
