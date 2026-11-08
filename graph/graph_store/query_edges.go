package graph_store

import (
	"strings"

	"github.com/winezer0/parser/basetypes"
)

// EdgeMatchesQuery applies catalog identity, literal text and endpoint constraints before pagination.
func EdgeMatchesQuery(edge *basetypes.Edge, nodes map[string]*basetypes.Node, query EdgeQuery) bool {
	if edge == nil || !edgeKindMatches(edge.Kind, query.Kinds) ||
		!edgeEndpointMatches(edge.From, query.FromIDs) || !edgeEndpointMatches(edge.To, query.ToIDs) {
		return false
	}
	text := strings.ToLower(strings.TrimSpace(query.Text))
	if text != "" && !strings.Contains(strings.ToLower(string(edge.Kind)+" "+edge.From+" "+edge.To+" "+edge.SourceFile+" "+edge.Alias), text) {
		return false
	}
	filter := NodeQuery{WorkspaceIDs: query.WorkspaceIDs, RepoPrefixes: query.RepoPrefixes,
		ProjectIDs: query.ProjectIDs, ScopeIDs: query.ScopeIDs, Packages: query.Packages}
	from, to := nodes[edge.From], nodes[edge.To]
	return from != nil && NodeMatchesQuery(from, filter) && (to == nil || NodeMatchesQuery(to, filter))
}

// edgeEndpointMatches treats identifiers as exact values, including empty filters.
func edgeEndpointMatches(id string, allowed []string) bool {
	if len(allowed) == 0 {
		return true
	}
	for _, candidate := range allowed {
		if id == candidate {
			return true
		}
	}
	return false
}

// edgeKindMatches applies the canonical case-sensitive relation kind selector.
func edgeKindMatches(kind basetypes.EdgeKind, allowed []basetypes.EdgeKind) bool {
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
