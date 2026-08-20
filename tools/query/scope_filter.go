package query

import (
	"context"
	"strings"

	"github.com/winezer0/codeindex/graph/graph_store"
	toolscontract "github.com/winezer0/codeindex/tools/contract"
	"github.com/winezer0/parser/basetypes"
)

func requestScopeFilter(workspaceID, repositoryID, repoPrefix, projectID, scopeID, packageName, language string) toolscontract.ScopeFilter {
	return toolscontract.ScopeFilter{
		WorkspaceID: workspaceID, RepositoryID: repositoryID, RepoPrefix: repoPrefix,
		ProjectID: projectID, ScopeID: scopeID, Package: packageName, Language: language,
	}
}

func nodeMatchesScopeFilter(node *basetypes.Node, filter toolscontract.ScopeFilter) bool {
	if node == nil {
		return false
	}
	return (filter.WorkspaceID == "" || node.WorkspaceID == filter.WorkspaceID) &&
		(filter.RepositoryID == "" || node.RepositoryID == filter.RepositoryID) &&
		(filter.RepoPrefix == "" || node.RepoPrefix == filter.RepoPrefix) &&
		(filter.ProjectID == "" || node.ProjectID == filter.ProjectID) &&
		(filter.ScopeID == "" || node.ScopeID == filter.ScopeID) &&
		(filter.Package == "" || node.PkgName == filter.Package) &&
		(filter.Language == "" || node.Language == filter.Language)
}

func filterNodesByScope(nodes []*basetypes.Node, filter toolscontract.ScopeFilter) []*basetypes.Node {
	out := make([]*basetypes.Node, 0, len(nodes))
	for _, node := range nodes {
		if nodeMatchesScopeFilter(node, filter) {
			out = append(out, node)
		}
	}
	return out
}

func scopeFilterEmpty(filter toolscontract.ScopeFilter) bool {
	return filter == (toolscontract.ScopeFilter{})
}

func edgeMatchesScopeFilter(ctx context.Context, store graph_store.ContextReader, edge *basetypes.Edge, filter toolscontract.ScopeFilter) (bool, error) {
	if edge == nil {
		return false, nil
	}
	if scopeFilterEmpty(filter) {
		return true, nil
	}
	from, err := readNode(ctx, store, edge.From)
	if err != nil {
		return false, err
	}
	to, err := readNode(ctx, store, edge.To)
	if err != nil {
		return false, err
	}
	return nodeMatchesScopeFilter(from, filter) && nodeMatchesScopeFilter(to, filter), nil
}

func filterEdgesByScope(ctx context.Context, store graph_store.ContextReader, edges []*basetypes.Edge, filter toolscontract.ScopeFilter) ([]*basetypes.Edge, error) {
	if scopeFilterEmpty(filter) {
		return edges, nil
	}
	out := make([]*basetypes.Edge, 0, len(edges))
	for _, edge := range edges {
		matched, err := edgeMatchesScopeFilter(ctx, store, edge, filter)
		if err != nil {
			return nil, err
		}
		if matched {
			out = append(out, edge)
		}
	}
	return out, nil
}

func nodeIDsMatchScope(ctx context.Context, store graph_store.ContextReader, ids []string, filter toolscontract.ScopeFilter) (bool, error) {
	if scopeFilterEmpty(filter) {
		return true, nil
	}
	for _, id := range ids {
		node, err := readNode(ctx, store, id)
		if err != nil {
			return false, err
		}
		if !nodeMatchesScopeFilter(node, filter) {
			return false, nil
		}
	}
	return true, nil
}

func readScopedNodes(ctx context.Context, store graph_store.ContextReader, kinds []basetypes.NodeKind, filter toolscontract.ScopeFilter) ([]*basetypes.Node, error) {
	var nodes []*basetypes.Node
	if reader, ok := store.(graph_store.ContextNodeQueryReader); ok {
		query := graph_store.NodeQuery{
			WorkspaceIDs:  optionalFilter(filter.WorkspaceID),
			RepositoryIDs: optionalFilter(filter.RepositoryID),
			RepoPrefixes:  optionalFilter(filter.RepoPrefix),
			ProjectIDs:    optionalFilter(filter.ProjectID),
			ScopeIDs:      optionalFilter(filter.ScopeID),
			Packages:      optionalFilter(filter.Package),
			Languages:     optionalFilter(filter.Language),
		}
		for _, kind := range kinds {
			if kind != "" {
				query.Kinds = append(query.Kinds, string(kind))
			}
		}
		var err error
		nodes, err = reader.QueryNodesContext(ctx, query)
		if err != nil {
			return nil, wrapBackendError("query_scoped_nodes", err)
		}
	} else if len(kinds) == 0 {
		var err error
		nodes, err = readAllNodes(ctx, store)
		if err != nil {
			return nil, err
		}
	} else {
		for _, kind := range kinds {
			kindNodes, err := readNodesByKind(ctx, store, kind)
			if err != nil {
				return nil, err
			}
			nodes = append(nodes, kindNodes...)
		}
	}
	nodes = filterNodesByScope(nodes, filter)
	sortNodes(nodes)
	return nodes, nil
}

func readScopedTextNodes(ctx context.Context, store graph_store.ContextReader, text string, filter toolscontract.ScopeFilter) ([]*basetypes.Node, error) {
	var nodes []*basetypes.Node
	if reader, ok := store.(graph_store.ContextNodeQueryReader); ok {
		query := graph_store.NodeQuery{
			Text:          text,
			WorkspaceIDs:  optionalFilter(filter.WorkspaceID),
			RepositoryIDs: optionalFilter(filter.RepositoryID),
			RepoPrefixes:  optionalFilter(filter.RepoPrefix),
			ProjectIDs:    optionalFilter(filter.ProjectID),
			ScopeIDs:      optionalFilter(filter.ScopeID),
			Packages:      optionalFilter(filter.Package),
			Languages:     optionalFilter(filter.Language),
		}
		var err error
		nodes, err = reader.QueryNodesContext(ctx, query)
		if err != nil {
			return nil, wrapBackendError("query_scoped_text_nodes", err)
		}
	} else {
		var err error
		nodes, err = readAllNodes(ctx, store)
		if err != nil {
			return nil, err
		}
	}
	needle := strings.ToLower(text)
	filtered := make([]*basetypes.Node, 0, len(nodes))
	for _, node := range nodes {
		if !nodeMatchesScopeFilter(node, filter) {
			continue
		}
		if needle != "" && !strings.Contains(strings.ToLower(node.Name), needle) && !strings.Contains(strings.ToLower(node.QualName), needle) {
			continue
		}
		filtered = append(filtered, node)
	}
	sortNodes(filtered)
	return filtered, nil
}

func optionalFilter(value string) []string {
	if value == "" {
		return nil
	}
	return []string{value}
}
