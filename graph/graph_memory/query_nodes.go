package graph_memory

import (
	"context"
	"sort"
	"strings"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

func (g *Graph) QueryNodesContext(ctx context.Context, query graph_store.NodeQuery) ([]*basetypes.Node, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	result := g.queryNodes(query)
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return result, nil
}

// QueryNodes implements the optional structured node-query capability. The
// memory backend keeps the reference semantics; SQLite pushes the same filters
// into SQL to avoid materializing the full graph.
func (g *Graph) queryNodes(query graph_store.NodeQuery) []*basetypes.Node {
	matched := make([]*basetypes.Node, 0)
	for _, node := range g.allNodes() {
		if nodeMatchesQuery(node, query) {
			matched = append(matched, node)
		}
	}
	sort.SliceStable(matched, func(i, j int) bool {
		left, right := matched[i], matched[j]
		if left.WorkspaceID != right.WorkspaceID {
			return left.WorkspaceID < right.WorkspaceID
		}
		if left.RepoPrefix != right.RepoPrefix {
			return left.RepoPrefix < right.RepoPrefix
		}
		if left.RepositoryID != right.RepositoryID {
			return left.RepositoryID < right.RepositoryID
		}
		if left.ProjectID != right.ProjectID {
			return left.ProjectID < right.ProjectID
		}
		if left.Language != right.Language {
			return left.Language < right.Language
		}
		return left.ID < right.ID
	})
	return paginateNodes(matched, query.Offset, query.Limit)
}

func nodeMatchesQuery(node *basetypes.Node, query graph_store.NodeQuery) bool {
	if node == nil {
		return false
	}
	if query.Text != "" {
		text := strings.ToLower(query.Text)
		if !strings.Contains(strings.ToLower(node.Name), text) && !strings.Contains(strings.ToLower(node.QualName), text) {
			return false
		}
	}
	if !matchesString(string(node.Kind), query.Kinds) || !matchesString(node.Language, query.Languages) {
		return false
	}
	if len(query.Packages) > 0 {
		matched := false
		for _, pkg := range query.Packages {
			needle := strings.ToLower(pkg)
			if strings.Contains(strings.ToLower(node.PkgName), needle) || strings.Contains(strings.ToLower(node.QualName), needle) {
				matched = true
				break
			}
		}
		if !matched {
			return false
		}
	}
	if !matchesString(node.RepoPrefix, query.RepoPrefixes) {
		return false
	}
	if !matchesString(node.WorkspaceID, query.WorkspaceIDs) ||
		!matchesString(node.RepositoryID, query.RepositoryIDs) ||
		!matchesString(node.ProjectID, query.ProjectIDs) ||
		!matchesString(node.ScopeID, query.ScopeIDs) {
		return false
	}
	return true
}

func matchesString(value string, allowed []string) bool {
	if len(allowed) == 0 {
		return true
	}
	value = strings.ToLower(value)
	for _, candidate := range allowed {
		if value == strings.ToLower(candidate) {
			return true
		}
	}
	return false
}

func paginateNodes(nodes []*basetypes.Node, offset, limit int) []*basetypes.Node {
	if offset < 0 {
		offset = 0
	}
	if offset >= len(nodes) {
		return nil
	}
	end := len(nodes)
	if limit > 0 && offset+limit < end {
		end = offset + limit
	}
	return nodes[offset:end]
}
