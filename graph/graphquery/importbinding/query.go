// Package importbinding queries source-file import bindings across graph scopes.
package importbinding

import (
	"context"
	"path/filepath"
	"sort"
	"strings"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/graph/graphquery/batchquery"
	"github.com/winezer0/codeindex/scope"
)

// ListForFile returns deduplicated import bindings for every scope represented by filePath.
func ListForFile(ctx context.Context, reader graph_store.ContextQueryReader, filePath string) ([]graph_store.ImportBinding, error) {
	bindingReader, ok := reader.(graph_store.ScopedImportBindingReader)
	if !ok {
		return nil, graph_store.ErrContextReaderUnavailable
	}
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
		items, err := bindingReader.ListImportBindingsInScopeContext(ctx, scope.CodeScope{
			WorkspaceID: current.workspace, RepoPrefix: current.repo, ProjectID: current.project, ScopeID: current.scope,
		}, canonical)
		if err != nil {
			return nil, err
		}
		for _, item := range items {
			key := item.RepoPrefix + "\x00" + item.ProjectID + "\x00" + item.FilePath + "\x00" + item.LocalName + "\x00" + item.ImportPath
			if _, exists := seen[key]; exists {
				continue
			}
			seen[key], item.FilePath = struct{}{}, canonicalPath(item.FilePath)
			result = append(result, item)
		}
	}
	sort.Slice(result, func(i, j int) bool {
		if result[i].FilePath != result[j].FilePath {
			return result[i].FilePath < result[j].FilePath
		}
		if result[i].LocalName != result[j].LocalName {
			return result[i].LocalName < result[j].LocalName
		}
		return result[i].ImportPath < result[j].ImportPath
	})
	return result, nil
}

// canonicalPath normalizes graph paths to slash-separated form.
func canonicalPath(value string) string {
	value = strings.TrimSpace(strings.ReplaceAll(value, `\`, "/"))
	if value == "" {
		return ""
	}
	return filepath.ToSlash(filepath.Clean(value))
}
