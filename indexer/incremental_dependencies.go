package indexer

import (
	"context"
	"fmt"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/graph/graphquery/traverse"
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/parser/basetypes"
)

// ExpandIncrementalDependentsContext returns source files that have exact
// parser import dependencies on the supplied files, including transitive
// dependents. It intentionally does not use basename or similarity matching.
func (idx *Indexer) ExpandIncrementalDependentsContext(ctx context.Context, absRoot string, files []string) ([]string, error) {
	if ctx == nil {
		return nil, graph_store.ErrNilContext
	}
	if idx == nil || idx.graph == nil || idx.prectx == nil {
		return nil, fmt.Errorf("incremental dependency context is unavailable")
	}
	if absRoot == "" {
		absRoot = idx.rootPath
	}
	paths, err := normalizeInvalidationPaths(absRoot, files)
	if err != nil {
		return nil, err
	}
	packageDependents, err := incrementalPackageDependents(ctx, idx.graph, paths, graph_store.NodeQuery{
		WorkspaceIDs: []string{idx.prectx.Repo.WorkspaceID},
		RepoPrefixes: []string{idx.prectx.Repo.RepoPrefix},
	})
	if err != nil {
		return nil, err
	}
	candidateDependents, err := incrementalCandidateDependents(ctx, idx.graph, paths)
	if err != nil {
		return nil, err
	}
	reader, ok := idx.graph.(graph_store.ScopedImportBindingSnapshotReader)
	bindings := make([]graph_store.ImportBinding, 0)
	if ok {
		scopes, err := incrementalScopes(ctx, idx)
		if err != nil {
			return nil, err
		}
		for _, codeScope := range scopes {
			rows, err := reader.ListAllImportBindingsInScopeContext(ctx, codeScope)
			if err != nil {
				return nil, err
			}
			bindings = append(bindings, rows...)
		}
	}
	// ImportBindingFacts intentionally omit side-effect and re-export edges.
	// Read those edges as a second dependency source so changing a re-exported
	// module invalidates the barrel and all of its transitive dependents too.
	edges, err := incrementalImportEdges(ctx, idx.graph)
	if err != nil {
		return nil, err
	}
	bindings = append(bindings, edges...)
	all := make(map[string]struct{}, len(paths))
	queue := append([]string(nil), paths...)
	for _, file := range paths {
		all[file] = struct{}{}
	}
	for len(queue) > 0 {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		target := queue[0]
		queue = queue[1:]
		for _, dependent := range packageDependents[target] {
			if _, exists := all[dependent]; exists {
				continue
			}
			all[dependent] = struct{}{}
			queue = append(queue, dependent)
		}
		for _, dependent := range candidateDependents[target] {
			if _, exists := all[dependent]; exists {
				continue
			}
			all[dependent] = struct{}{}
			queue = append(queue, dependent)
		}
		for _, binding := range bindings {
			if _, exists := all[binding.FilePath]; exists || binding.FilePath == "" {
				continue
			}
			if !idx.bindingTargetsFile(absRoot, binding, target) {
				continue
			}
			dependent, err := scope.NormalizeRepositoryPath(binding.FilePath)
			if err != nil {
				return nil, err
			}
			if _, exists := all[dependent]; exists {
				continue
			}
			all[dependent] = struct{}{}
			queue = append(queue, dependent)
		}
	}
	result := make([]string, 0, len(all))
	for file := range all {
		result = append(result, file)
	}
	sort.Strings(result)
	return result, nil
}

// incrementalCandidateDependents maps a changed target file to source files
// whose unresolved edges retain that target as structured candidate evidence.
// Candidate evidence is a real dependency: deleting or changing the target
// must invalidate the source edge so the resolver can rebuild the evidence.
func incrementalCandidateDependents(ctx context.Context, reader graph_store.ContextReader, paths []string) (map[string][]string, error) {
	if ctx == nil {
		return nil, graph_store.ErrNilContext
	}
	targetIDs := make(map[string]string)
	for _, path := range paths {
		nodes, err := graph_store.ReadFileNodesStrict(ctx, reader, path)
		if err != nil {
			return nil, err
		}
		for _, node := range nodes {
			if node == nil || node.ID == "" || node.FilePath == "" {
				continue
			}
			file, err := scope.NormalizeRepositoryPath(node.FilePath)
			if err != nil {
				return nil, err
			}
			if _, ok := targetIDs[node.ID]; !ok {
				targetIDs[node.ID] = file
			}
		}
	}
	result := make(map[string][]string)
	if len(targetIDs) == 0 {
		return result, nil
	}
	edges, err := graph_store.ReadEdgesWithUnresolvedTargetStrict(ctx, reader)
	if err != nil {
		return nil, err
	}
	seen := make(map[string]map[string]struct{})
	for edge := range edges {
		if edge == nil || edge.SourceFile == "" {
			continue
		}
		source, err := scope.NormalizeRepositoryPath(edge.SourceFile)
		if err != nil {
			return nil, err
		}
		for _, candidateID := range traverse.CandidateNodeIDsFromEdge(edge) {
			targetFile, ok := targetIDs[candidateID]
			if !ok || source == targetFile {
				continue
			}
			if seen[targetFile] == nil {
				seen[targetFile] = make(map[string]struct{})
			}
			if _, exists := seen[targetFile][source]; exists {
				continue
			}
			seen[targetFile][source] = struct{}{}
			result[targetFile] = append(result[targetFile], source)
		}
	}
	for target := range result {
		sort.Strings(result[target])
	}
	return result, nil
}
func incrementalImportEdges(ctx context.Context, reader graph_store.ContextReader) ([]graph_store.ImportBinding, error) {
	if ctx == nil {
		return nil, graph_store.ErrNilContext
	}
	result := make([]graph_store.ImportBinding, 0)
	for _, kind := range []basetypes.EdgeKind{basetypes.EdgeImports, basetypes.EdgeReExports} {
		edges, err := graph_store.ReadEdgesByKindStrict(ctx, reader, kind)
		if err != nil {
			return nil, err
		}
		for edge := range edges {
			if edge == nil || edge.SourceFile == "" {
				continue
			}
			to := basetypes.ToNodeFromID(edge.To)
			importPath := to.PkgName
			if edge.Meta != nil {
				if value, ok := edge.Meta[basetypes.MetaImportPath].(string); ok && value != "" {
					importPath = value
				}
			}
			if importPath == "" {
				continue
			}
			result = append(result, graph_store.ImportBinding{
				FilePath: edge.SourceFile, Language: to.Language, ImportPath: importPath,
			})
		}
	}
	return result, nil
}

type incrementalPackageKey struct {
	scopeID, projectID, language, packageName string
}

func incrementalPackageDependents(ctx context.Context, reader graph_store.ContextReader, paths []string, query graph_store.NodeQuery) (map[string][]string, error) {
	nodes, err := incrementalPackageNodes(ctx, reader, query)
	if err != nil {
		return nil, err
	}
	filesByPackage := make(map[incrementalPackageKey]map[string]struct{})
	packagesByFile := make(map[string]map[incrementalPackageKey]struct{})
	for _, node := range nodes {
		if node == nil || node.FilePath == "" || node.PkgName == "" || node.ScopeID == "" {
			continue
		}
		file, err := scope.NormalizeRepositoryPath(node.FilePath)
		if err != nil {
			return nil, err
		}
		key := incrementalPackageKey{scopeID: node.ScopeID, projectID: node.ProjectID, language: node.Language, packageName: node.PkgName}
		if filesByPackage[key] == nil {
			filesByPackage[key] = make(map[string]struct{})
		}
		filesByPackage[key][file] = struct{}{}
		if packagesByFile[file] == nil {
			packagesByFile[file] = make(map[incrementalPackageKey]struct{})
		}
		packagesByFile[file][key] = struct{}{}
	}
	result := make(map[string][]string)
	for _, path := range paths {
		seen := make(map[string]struct{})
		for key := range packagesByFile[path] {
			for file := range filesByPackage[key] {
				if file != path {
					seen[file] = struct{}{}
				}
			}
		}
		for file := range seen {
			result[path] = append(result[path], file)
		}
		sort.Strings(result[path])
	}
	return result, nil
}
func incrementalPackageNodes(ctx context.Context, reader graph_store.ContextReader, query graph_store.NodeQuery) ([]*basetypes.Node, error) {
	if queryReader, ok := reader.(graph_store.ContextNodeQueryReader); ok {
		return queryReader.QueryNodesContext(ctx, query)
	}
	return graph_store.ReadAllNodesStrict(ctx, reader)
}
func incrementalScopes(ctx context.Context, idx *Indexer) ([]scope.CodeScope, error) {
	if registry, ok := idx.graph.(graph_store.ScopeRegistry); ok {
		values, err := registry.ListScopesContext(ctx, scope.ScopeFilter{
			WorkspaceID: idx.prectx.Repo.WorkspaceID,
			RepoPrefix:  idx.prectx.Repo.RepoPrefix,
		})
		if err != nil {
			return nil, err
		}
		if len(values) > 0 {
			return values, nil
		}
	}
	projectIDs := []string{"."}
	if idx != nil && idx.prectx != nil && idx.prectx.ProjectIndex != nil {
		projectIDs = projectIDs[:0]
		for _, project := range idx.prectx.ProjectIndex.Projects() {
			projectIDs = append(projectIDs, project.ID)
		}
	}
	seen := make(map[string]struct{}, len(projectIDs))
	values := make([]scope.CodeScope, 0, len(projectIDs))
	for _, projectID := range projectIDs {
		value, err := scopeForIndexerProject(idx, projectID)
		if err != nil {
			return nil, err
		}
		if _, ok := seen[value.ScopeID]; ok {
			continue
		}
		seen[value.ScopeID] = struct{}{}
		values = append(values, value)
	}
	return values, nil
}
func (idx *Indexer) bindingTargetsFile(absRoot string, binding graph_store.ImportBinding, target string) bool {
	importPath := strings.TrimSpace(binding.ImportPath)
	if importPath == "" {
		return false
	}
	if strings.HasPrefix(importPath, ".") {
		base := path.Clean(path.Join(path.Dir(binding.FilePath), filepath.ToSlash(importPath)))
		targetStem := strings.TrimSuffix(target, filepath.Ext(target))
		if base == target || base == targetStem {
			return true
		}
		return base == path.Dir(target) && strings.HasPrefix(path.Base(target), "index.")
	}
	if idx.prectx.ModuleIndex == nil {
		return false
	}
	module, ok := idx.prectx.ModuleIndex.LookupRelPath(target, binding.Language)
	if !ok || module.Name == "" {
		return false
	}
	targetAbs := filepath.Join(absRoot, filepath.FromSlash(target))
	relDir, err := filepath.Rel(module.Root, filepath.Dir(targetAbs))
	if err != nil || relDir == ".." || strings.HasPrefix(filepath.ToSlash(relDir), "../") {
		return false
	}
	modulePath := module.Name
	if relDir != "." && relDir != "" {
		modulePath += "/" + filepath.ToSlash(relDir)
	}
	return importPath == modulePath
}
