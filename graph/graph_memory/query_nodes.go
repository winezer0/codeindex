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
		if !strings.Contains(strings.ToLower(node.ID), text) {
			return false
		}
	}
	if !matchesString(string(node.Kind), query.Kinds) || !matchesString(node.Language, query.Languages) {
		return false
	}
	if packages := normalizedPackages(query.Packages); len(packages) > 0 {
		matched := false
		for _, pkg := range packages {
			if strings.Contains(strings.ToLower(node.PkgName), pkg) {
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
		!matchesString(node.ProjectID, query.ProjectIDs) ||
		!matchesString(node.ScopeID, query.ScopeIDs) ||
		!matchesExactString(node.UnitID, query.UnitIDs) ||
		!matchesExactString(normalizeQueryPath(node.FilePath), normalizeQueryPaths(query.FilePaths)) {
		return false
	}
	return true
}

// normalizeQueryPath returns a slash-separated path for backend parity.
func normalizeQueryPath(value string) string { return strings.ReplaceAll(value, `\`, "/") }

// normalizeQueryPaths normalizes every requested path.
func normalizeQueryPaths(values []string) []string {
	result := make([]string, len(values))
	for index, value := range values {
		result[index] = normalizeQueryPath(value)
	}
	return result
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

// matchesExactString reports an exact match without changing path case semantics.
func matchesExactString(value string, allowed []string) bool {
	if len(allowed) == 0 {
		return true
	}
	for _, candidate := range allowed {
		if value == candidate {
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

// QueryEdgesContext filters and paginates persisted edges with reference semantics.
func (g *Graph) QueryEdgesContext(ctx context.Context, query graph_store.EdgeQuery) ([]*basetypes.Edge, error) {
	if err := contextErr(ctx); err != nil {
		return nil, err
	}
	nodes := make(map[string]*basetypes.Node)
	for _, node := range g.allNodes() {
		if node != nil {
			nodes[node.ID] = node
		}
	}
	matched := make([]*basetypes.Edge, 0)
	for _, edge := range g.allEdges() {
		if err := contextErr(ctx); err != nil {
			return nil, err
		}
		if edgeMatchesStructuredQuery(edge, nodes, query) {
			matched = append(matched, edge)
		}
	}
	sort.SliceStable(matched, func(i, j int) bool { return edgeQueryKey(matched[i]) < edgeQueryKey(matched[j]) })
	return paginateEdges(matched, query.Offset, query.Limit), nil
}

// EdgeQualityStatsQueryContext returns exact persisted-edge quality counts.
func (g *Graph) EdgeQualityStatsQueryContext(ctx context.Context, query graph_store.EdgeQuery) (graph_store.EdgeQualityStats, error) {
	query.Limit, query.Offset = 0, 0
	edges, err := g.QueryEdgesContext(ctx, query)
	if err != nil {
		return graph_store.EdgeQualityStats{}, err
	}
	return graph_store.SummarizeEdgeQuality(edges), nil
}

// edgeMatchesStructuredQuery applies edge-local and endpoint constraints.
func edgeMatchesStructuredQuery(edge *basetypes.Edge, nodes map[string]*basetypes.Node, query graph_store.EdgeQuery) bool {
	if edge == nil || !matchesEdgeKind(edge.Kind, query.Kinds) ||
		!matchesExactString(edge.From, query.FromIDs) || !matchesExactString(edge.To, query.ToIDs) {
		return false
	}
	if text := strings.ToLower(strings.TrimSpace(query.Text)); text != "" {
		if !strings.Contains(strings.ToLower(string(edge.Kind)+" "+edge.From+" "+edge.To+" "+edge.SourceFile+" "+edge.Alias), text) {
			return false
		}
	}
	from, to := nodes[edge.From], nodes[edge.To]
	return from != nil && nodeMatchesEdgeQuery(from, query) && (to == nil || nodeMatchesEdgeQuery(to, query))
}

// nodeMatchesEdgeQuery applies endpoint scope and package constraints.
func nodeMatchesEdgeQuery(node *basetypes.Node, query graph_store.EdgeQuery) bool {
	if !matchesString(node.WorkspaceID, query.WorkspaceIDs) || !matchesString(node.RepoPrefix, query.RepoPrefixes) || !matchesString(node.ProjectID, query.ProjectIDs) || !matchesString(node.ScopeID, query.ScopeIDs) {
		return false
	}
	packages := normalizedPackages(query.Packages)
	if len(packages) == 0 {
		return true
	}
	haystack := strings.ToLower(node.PkgName)
	for _, pkg := range packages {
		if strings.Contains(haystack, pkg) {
			return true
		}
	}
	return false
}

func normalizedPackages(packages []string) []string {
	result := make([]string, 0, len(packages))
	for _, pkg := range packages {
		if value := strings.ToLower(strings.TrimSpace(pkg)); value != "" {
			result = append(result, value)
		}
	}
	return result
}

// matchesEdgeKind reports whether kind belongs to an optional filter.
func matchesEdgeKind(kind basetypes.EdgeKind, allowed []basetypes.EdgeKind) bool {
	if len(allowed) == 0 {
		return true
	}
	for _, candidate := range allowed {
		if kind == candidate {
			return true
		}
	}
	return false
}

// edgeQueryKey returns the backend-independent edge order key.
func edgeQueryKey(edge *basetypes.Edge) string {
	return edge.From + "\x00" + edge.To + "\x00" + string(edge.Kind) + "\x00" + edge.SourceFile + "\x00" + edge.Alias
}

// paginateEdges applies storage query pagination.
func paginateEdges(edges []*basetypes.Edge, offset, limit int) []*basetypes.Edge {
	if offset < 0 {
		offset = 0
	}
	if offset >= len(edges) {
		return nil
	}
	end := len(edges)
	if limit > 0 && offset+limit < end {
		end = offset + limit
	}
	return edges[offset:end]
}
