// Package edgequery provides query-side edge filtering helpers.
package edgequery

import (
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// FilterOptions defines query-side edge filtering conditions.
type FilterOptions struct {
	MinConfidence      float64
	IncludeSpeculative bool
	OnlyPrecise        bool
	Origins            []string
	Tiers              []string
}

// AllEdges returns all edges matching the filter conditions.
func AllEdges(reader graph_store.Reader, opts FilterOptions) []*basetypes.Edge {
	if reader == nil {
		return nil
	}
	return FilterEdges(reader.AllEdges(), opts)
}

// OutEdges returns outgoing edges matching the filter conditions.
func OutEdges(reader graph_store.Reader, nodeID string, opts FilterOptions) []*basetypes.Edge {
	if reader == nil {
		return nil
	}
	return FilterEdges(reader.GetOutEdges(nodeID), opts)
}

// InEdges returns incoming edges matching the filter conditions.
func InEdges(reader graph_store.Reader, nodeID string, opts FilterOptions) []*basetypes.Edge {
	if reader == nil {
		return nil
	}
	return FilterEdges(reader.GetInEdges(nodeID), opts)
}

// FilterEdges filters the given edge collection while preserving original order.
func FilterEdges(edges []*basetypes.Edge, opts FilterOptions) []*basetypes.Edge {
	if len(edges) == 0 {
		return nil
	}
	out := make([]*basetypes.Edge, 0, len(edges))
	for _, edge := range edges {
		if edgeMatches(edge, opts) {
			out = append(out, edge)
		}
	}
	return out
}

// edgeMatches determines whether a single edge satisfies the filter conditions.
func edgeMatches(edge *basetypes.Edge, opts FilterOptions) bool {
	if edge == nil {
		return false
	}
	if !opts.IncludeSpeculative && isSpeculative(edge) {
		return false
	}
	if opts.OnlyPrecise && !isPrecise(edge) {
		return false
	}
	if len(opts.Origins) > 0 && !containsString(opts.Origins, edge.Origin) {
		return false
	}
	if len(opts.Tiers) > 0 && !containsString(opts.Tiers, edgeTier(edge)) {
		return false
	}
	if opts.MinConfidence > 0 && edgeScore(edge) < opts.MinConfidence {
		return false
	}
	return true
}

// isSpeculative determines whether the edge represents a speculative relationship.
func isSpeculative(edge *basetypes.Edge) bool {
	if edge.Origin == basetypes.OriginSpeculative {
		return true
	}
	if edge.Meta == nil {
		return false
	}
	value, ok := edge.Meta[basetypes.MetaSpeculative].(bool)
	return ok && value
}

// isPrecise determines whether the edge originates from a precise source tier.
func isPrecise(edge *basetypes.Edge) bool {
	tier := edgeTier(edge)
	return tier == basetypes.TierLSP || tier == basetypes.TierAST
}

// edgeTier returns the effective Tier of the edge, deriving from Origin when absent.
func edgeTier(edge *basetypes.Edge) string {
	if edge.Tier != "" {
		return edge.Tier
	}
	return basetypes.OriginToTier(edge.Origin)
}

// edgeScore returns the Origin/Tier-derived confidence score used on the query side.
func edgeScore(edge *basetypes.Edge) float64 {
	return basetypes.EdgeTierScore(edge.Origin, edge.Kind)
}

// containsString determines whether the string collection contains the target value.
func containsString(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}
