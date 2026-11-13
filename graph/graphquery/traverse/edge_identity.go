package traverse

import (
	"context"
	"sort"

	"github.com/winezer0/codeindex/graph/graphquery/edgeidentity"
	"github.com/winezer0/parser/basetypes"
)

type identityResult struct {
	key string
	err error
}

type edgeIdentityCache struct {
	evidence map[*basetypes.Edge]identityResult
	coverage map[*basetypes.Edge]identityResult
}

type edgeIdentityCacheKey struct{}

// newEdgeIdentityCache creates a cache owned by one query or local operation.
func newEdgeIdentityCache() *edgeIdentityCache {
	return &edgeIdentityCache{evidence: make(map[*basetypes.Edge]identityResult), coverage: make(map[*basetypes.Edge]identityResult)}
}

// identityCache borrows a query-local cache without retaining graph pointers globally.
func identityCache(ctx context.Context) *edgeIdentityCache {
	if cache, ok := ctx.Value(edgeIdentityCacheKey{}).(*edgeIdentityCache); ok {
		return cache
	}
	return newEdgeIdentityCache()
}

// key computes each immutable edge identity once within the current query.
func (c *edgeIdentityCache) key(edge *basetypes.Edge, coverage bool) (string, error) {
	entries := c.evidence
	if coverage {
		entries = c.coverage
	}
	if entry, exists := entries[edge]; exists {
		return entry.key, entry.err
	}
	key, err := edgeidentity.Edge(edge, coverage)
	entries[edge] = identityResult{key: key, err: err}
	return key, err
}

// uniqueEdges validates and deduplicates evidence outside a query-owned cache.
func uniqueEdges(edges []*basetypes.Edge) ([]*basetypes.Edge, error) {
	return newEdgeIdentityCache().retain(edges, false)
}

// retain unions annotations while preserving every distinct semantic binding.
func (c *edgeIdentityCache) retain(edges []*basetypes.Edge, coverage bool) ([]*basetypes.Edge, error) {
	seen := make(map[string]int, len(edges))
	out := make([]*basetypes.Edge, 0, len(edges))
	keys := make([]string, 0, len(edges))
	for _, edge := range edges {
		if edge == nil || edge.From == "" || edge.To == "" {
			continue
		}
		key, err := c.key(edge, coverage)
		if err != nil {
			return nil, err
		}
		if index, exists := seen[key]; exists {
			merged := edgeidentity.Merge(out[index], edge)
			out[index] = merged
			entries := c.evidence
			if coverage {
				entries = c.coverage
			}
			entries[merged] = identityResult{key: key}
			continue
		}
		seen[key] = len(out)
		keys = append(keys, key)
		out = append(out, edge)
	}
	if coverage {
		return out, nil
	}
	indexes := make([]int, len(out))
	for i := range indexes {
		indexes[i] = i
	}
	sort.SliceStable(indexes, func(i, j int) bool { return keys[indexes[i]] < keys[indexes[j]] })
	ordered := make([]*basetypes.Edge, len(out))
	for i, index := range indexes {
		ordered[i] = out[index]
	}
	return ordered, nil
}

// convergeCallEdges keeps occurrence evidence for taint and converges only Calls coverage.
func convergeCallEdges(edges []*basetypes.Edge, policy Policy) ([]*basetypes.Edge, error) {
	if policy.Profile != basetypes.FlowCall || len(edges) < 2 {
		return edges, nil
	}
	return newEdgeIdentityCache().retain(edges, true)
}
