package indexer

import (
	"context"
	"fmt"
	"sort"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/indexer/internal/incremental"
	"github.com/winezer0/codeindex/scope"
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
	paths, err := incremental.NormalizeInvalidationPaths(absRoot, files)
	if err != nil {
		return nil, err
	}
	packageDependents, err := incremental.PackageDependents(ctx, idx.graph, paths, graph_store.NodeQuery{
		WorkspaceIDs: []string{idx.prectx.Repo.WorkspaceID},
		RepoPrefixes: []string{idx.prectx.Repo.RepoPrefix},
	})
	if err != nil {
		return nil, err
	}
	candidateDependents, err := incremental.CandidateDependents(ctx, idx.graph, paths)
	if err != nil {
		return nil, err
	}
	reader, ok := idx.graph.(graph_store.ScopedImportBindingSnapshotReader)
	if !ok {
		return nil, graph_store.ErrContextReaderUnavailable
	}
	bindings := make([]graph_store.ImportBinding, 0)
	scopes, err := incrementalScopes(ctx, idx)
	if err != nil {
		return nil, err
	}
	for _, codeScope := range scopes {
		rows, readErr := reader.ListAllImportBindingsInScopeContext(ctx, codeScope)
		if readErr != nil {
			return nil, readErr
		}
		bindings = append(bindings, rows...)
	}
	unitFiles, err := incremental.UnitFiles(ctx, idx.graph)
	if err != nil {
		return nil, err
	}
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
			if !incremental.BindingTargetsFile(absRoot, binding, target, unitFiles, idx.prectx.ModuleIndex) {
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

func incrementalScopes(ctx context.Context, idx *Indexer) ([]scope.CodeScope, error) {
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
	return incremental.ListScopes(ctx, idx.graph, scope.ScopeFilter{
		WorkspaceID: idx.prectx.Repo.WorkspaceID,
		RepoPrefix:  idx.prectx.Repo.RepoPrefix,
	}, values)
}
