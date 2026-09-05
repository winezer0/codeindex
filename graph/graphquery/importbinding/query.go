// Package importbinding queries source-file import bindings across graph scopes.
package importbinding

import (
	"context"
	"fmt"
	"path/filepath"
	"sort"
	"strings"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/graph/graphquery/batchquery"
	"github.com/winezer0/codeindex/scope"
)

// ListForFile returns deduplicated import bindings for every scope represented by filePath.
func ListForFile(ctx context.Context, reader interface {
	graph_store.ContextStructuredQueryReader
	graph_store.ScopedImportBindingReader
}, filePath string) ([]graph_store.ImportBinding, error) {
	canonical := canonicalPath(filePath)
	if canonical == "" {
		return nil, nil
	}
	nodes, err := batchquery.FileNodes(ctx, reader, canonical)
	if err != nil {
		return nil, err
	}
	type scopeKey struct{ workspace, repo, project, scope string }
	scopes := make(map[scopeKey]struct{})
	for _, node := range nodes {
		scopes[scopeKey{node.WorkspaceID, node.RepoPrefix, node.ProjectID, node.ScopeID}] = struct{}{}
	}
	result := make([]graph_store.ImportBinding, 0)
	seen := make(map[string]struct{})
	for current := range scopes {
		if current.scope == "" {
			continue
		}
		items, err := ListForFileInScope(ctx, reader, scope.CodeScope{
			WorkspaceID: current.workspace, RepoPrefix: current.repo, ProjectID: current.project, ScopeID: current.scope,
		}, canonical)
		if err != nil {
			return nil, err
		}
		for _, item := range items {
			key := importBindingIdentity(item)
			if _, exists := seen[key]; exists {
				continue
			}
			seen[key] = struct{}{}
			result = append(result, item)
		}
	}
	sortImportBindings(result)
	return result, nil
}

// ListForFileInScope returns import bindings for one canonical project scope.
func ListForFileInScope(ctx context.Context, reader graph_store.ScopedImportBindingReader, codeScope scope.CodeScope, filePath string) ([]graph_store.ImportBinding, error) {
	canonical := canonicalPath(filePath)
	if canonical == "" || codeScope.ScopeID == "" {
		return nil, nil
	}
	items, err := reader.ListImportBindingsInScopeContext(ctx, codeScope, canonical)
	if err != nil {
		return nil, err
	}
	for index := range items {
		items[index].FilePath = canonicalPath(items[index].FilePath)
	}
	sortImportBindings(items)
	return items, nil
}

// importBindingIdentity returns the complete cross-scope occurrence identity.
func importBindingIdentity(item graph_store.ImportBinding) string {
	return strings.Join([]string{
		item.WorkspaceID, item.ScopeID, item.RepoPrefix, item.ProjectID, item.FilePath,
		item.LocalName, item.ImportedName, item.ImportPath, item.BindingKind,
		fmt.Sprint(item.StartLine), fmt.Sprint(item.StartCol), fmt.Sprint(item.BindingOrdinal),
	}, "\x00")
}

// sortImportBindings orders bindings by their stable source occurrence.
func sortImportBindings(result []graph_store.ImportBinding) {
	sort.Slice(result, func(i, j int) bool {
		if result[i].FilePath != result[j].FilePath {
			return result[i].FilePath < result[j].FilePath
		}
		if result[i].StartLine != result[j].StartLine {
			return result[i].StartLine < result[j].StartLine
		}
		if result[i].StartCol != result[j].StartCol {
			return result[i].StartCol < result[j].StartCol
		}
		if result[i].BindingOrdinal != result[j].BindingOrdinal {
			return result[i].BindingOrdinal < result[j].BindingOrdinal
		}
		if result[i].LocalName != result[j].LocalName {
			return result[i].LocalName < result[j].LocalName
		}
		return result[i].ImportPath < result[j].ImportPath
	})
}

// canonicalPath normalizes graph paths to slash-separated form.
func canonicalPath(value string) string {
	value = strings.TrimSpace(strings.ReplaceAll(value, `\`, "/"))
	if value == "" {
		return ""
	}
	return filepath.ToSlash(filepath.Clean(value))
}
