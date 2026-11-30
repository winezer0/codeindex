package graph_memory

import (
	"strings"

	"github.com/winezer0/parser/basetypes"
)

// NodesByKinds is the in-memory reference implementation: batch query for multiple node kinds.
// Iterates over each node kind and delegates to the single-kind iterator; overall cost is
// equivalent to the traditional full-scan-and-filter approach.
// The core optimization of this interface appears in the on-disk backend: it uses an IN
// condition query instead of fetching all nodes, greatly improving performance.
// Deduplicates node kinds upfront to avoid scanning the same kind twice, matching the
// on-disk backend behavior. Returns nil for an empty kinds list without touching the store.
// NodesInFilesByKind is the in-memory reference implementation: query nodes by file + kind.
// On top of the specified node kinds, further filters to nodes belonging to the target file list.
// The in-memory side matches the original local scan-and-filter logic; the on-disk backend can
// push the filtering down into the storage layer, avoiding loading massive amounts of node data
// and returning only the final matching results.
// GetNodesByIDs batch-queries nodes by their qualified names; the batch version of
// GetNodeByQualName. Only returns qualified names for which a node was found; missing
// keys in the result indicate nodes that were not found.
// The in-memory implementation relies on the per-shard qualified-name index, giving O(1)
// per query. This interface primarily exists to align with the storage-layer contract; the
// on-disk backend can coalesce multiple single lookups into one batch retrieval for efficiency.
func (g *Graph) getNodesByQualNames(qualNames []string) map[string]*basetypes.Node {
	g.snapshotMu.RLock()
	defer g.snapshotMu.RUnlock()
	out := make(map[string]*basetypes.Node, len(qualNames))
	for _, q := range qualNames {
		if q == "" {
			continue
		}
		if _, done := out[q]; done {
			continue
		}
		for _, s := range g.shards {
			s.mu.RLock()
			n, ok := s.byQual[q]
			s.mu.RUnlock()
			if ok {
				out[q] = n
				break
			}
		}
	}
	return out
}

// FindNodesByName queries all nodes matching a short name.
//
// Implementation: iterates the name indexes of all shards.
// Uses a two-pass scheme: first counts the total, then allocates memory once. The extra
// read-lock round per shard trades for a single right-sized allocation; the old single-pass
// append approach triggered repeated slice growth on hot shards, which cold-start memory
// analysis showed cumulatively allocated 5.22 GB — 14% of total. The benefit is especially
// pronounced for names with many shared nodes such as Visit, init, and create.
func (g *Graph) findNodesByName(name string) []*basetypes.Node {
	g.snapshotMu.RLock()
	defer g.snapshotMu.RUnlock()
	total := 0
	for _, s := range g.shards {
		s.mu.RLock()
		total += len(s.byName[name])
		s.mu.RUnlock()
	}
	if total == 0 {
		return nil
	}
	out := make([]*basetypes.Node, 0, total)
	for _, s := range g.shards {
		s.mu.RLock()
		if src := s.byName[name]; len(src) > 0 {
			out = append(out, src...)
		}
		s.mu.RUnlock()
	}
	return out
}

// FindNodesByNameContaining performs a fuzzy node query: matches nodes whose name contains
// the specified substring (case-insensitive). The in-memory side maintains no substring
// index, so it iterates the exact-name-grouped index set directly; the cost is roughly
// equivalent to running individual exact-name queries one by one.
// limit caps the number of results; 0 means no limit.
//
// Result ordering: iteration order within a single shard is deterministic, but the overall
// cross-shard order is not guaranteed stable. Callers requiring a stable order must sort
// the results themselves.
func (g *Graph) findNodesByNameContaining(substr string, limit int) []*basetypes.Node {
	g.snapshotMu.RLock()
	defer g.snapshotMu.RUnlock()
	if substr == "" {
		return nil
	}
	needle := strings.ToLower(substr)
	var out []*basetypes.Node
	for _, s := range g.shards {
		s.mu.RLock()
		for name, bucket := range s.byName {
			if !strings.Contains(strings.ToLower(name), needle) {
				continue
			}
			out = append(out, bucket...)
			if limit > 0 && len(out) >= limit {
				s.mu.RUnlock()
				return out[:limit]
			}
		}
		s.mu.RUnlock()
	}
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out
}
