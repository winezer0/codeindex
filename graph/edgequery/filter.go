// Package edgequery provides query-side edge filtering helpers.
package edgequery

import (
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// FilterOptions 定义查询侧边过滤条件。
type FilterOptions struct {
	MinConfidence      float64
	IncludeSpeculative bool
	OnlyPrecise        bool
	Origins            []string
	Tiers              []string
}

// AllEdges 返回符合过滤条件的全量边。
func AllEdges(reader graph_store.Reader, opts FilterOptions) []*basetypes.Edge {
	if reader == nil {
		return nil
	}
	return FilterEdges(reader.AllEdges(), opts)
}

// OutEdges 返回符合过滤条件的出边。
func OutEdges(reader graph_store.Reader, nodeID string, opts FilterOptions) []*basetypes.Edge {
	if reader == nil {
		return nil
	}
	return FilterEdges(reader.GetOutEdges(nodeID), opts)
}

// InEdges 返回符合过滤条件的入边。
func InEdges(reader graph_store.Reader, nodeID string, opts FilterOptions) []*basetypes.Edge {
	if reader == nil {
		return nil
	}
	return FilterEdges(reader.GetInEdges(nodeID), opts)
}

// FilterEdges 过滤传入边集合并保持原顺序。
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

// edgeMatches 判断单条边是否满足过滤条件。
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

// isSpeculative 判断边是否为推测型关系。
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

// isPrecise 判断边是否来自精确来源层级。
func isPrecise(edge *basetypes.Edge) bool {
	tier := edgeTier(edge)
	return tier == basetypes.TierLSP || tier == basetypes.TierAST
}

// edgeTier 返回边的有效 Tier，缺省时由 Origin 派生。
func edgeTier(edge *basetypes.Edge) string {
	if edge.Tier != "" {
		return edge.Tier
	}
	return basetypes.OriginToTier(edge.Origin)
}

// edgeScore 返回查询侧使用的 Origin/Tier 派生置信分。
func edgeScore(edge *basetypes.Edge) float64 {
	return basetypes.EdgeTierScore(edge.Origin, edge.Kind)
}

// containsString 判断字符串集合中是否包含目标值。
func containsString(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}
