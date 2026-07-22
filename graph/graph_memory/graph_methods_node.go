package graph_memory

import (
	"iter"
	"strings"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// NodesByKind iterates over all nodes matching the given kind.
// Semantics and implementation cost match EdgesByKind; the in-memory side uses a full
// scan-and-filter.
func (g *Graph) NodesByKind(kind basetypes.NodeKind) iter.Seq[*basetypes.Node] {
	return func(yield func(*basetypes.Node) bool) {
		for _, n := range g.AllNodes() {
			if n == nil || n.Kind != kind {
				continue
			}
			if !yield(n) {
				return
			}
		}
	}
}

// GetNodesByIDs batch-queries nodes by their IDs.
// The in-memory side loops over the single-ID query method; performance is equivalent to
// a hand-written caller loop with no additional concurrency benefit.
// This batch interface primarily serves the on-disk storage backend, which can coalesce
// multiple single lookups into one query, greatly reducing I/O and query count.
func (g *Graph) GetNodesByIDs(ids []string) map[string]*basetypes.Node {
	if len(ids) == 0 {
		return nil
	}
	out := make(map[string]*basetypes.Node, len(ids))
	for _, id := range ids {
		if id == "" {
			continue
		}
		if _, ok := out[id]; ok {
			continue
		}
		if n := g.GetNode(id); n != nil {
			out[id] = n
		}
	}
	return out
}

// FindNodesByNames batch-queries nodes by name; the batch version of FindNodesByName.
func (g *Graph) FindNodesByNames(names []string) map[string][]*basetypes.Node {
	if len(names) == 0 {
		return nil
	}
	out := make(map[string][]*basetypes.Node, len(names))
	for _, name := range names {
		if name == "" {
			continue
		}
		if _, ok := out[name]; ok {
			continue
		}
		matches := g.FindNodesByName(name)
		if len(matches) > 0 {
			out[name] = matches
		}
	}
	return out
}

// NodeDegreeByKinds (in-memory): batch-counts in-degree and out-degree grouped by node kind.
// Iterates nodes of the specified kinds and reads each node's in-edge / out-edge counts;
// the on-disk backend aggregates directly with a type filter, avoiding the inefficient
// approach of batch-passing node IDs.
func (g *Graph) NodeDegreeByKinds(kinds []basetypes.NodeKind, pathPrefix string) []graph_store.NodeDegreeRow {
	if len(kinds) == 0 {
		return nil
	}
	pool := g.NodesByKinds(kinds)
	out := make([]graph_store.NodeDegreeRow, 0, len(pool))
	for _, n := range pool {
		if n == nil {
			continue
		}
		if pathPrefix != "" && !strings.HasPrefix(n.FilePath, pathPrefix) {
			continue
		}
		out = append(out, graph_store.NodeDegreeRow{
			NodeID:   n.ID,
			InCount:  len(g.GetInEdges(n.ID)),
			OutCount: len(g.GetOutEdges(n.ID)),
		})
	}
	return out
}

// NodeFanCounts (in-memory): batch-counts fan-in and fan-out for nodes.
// Given a node ID list, counts total in-edges (fan-in) and out-edges (fan-out) per node
// for the specified edge kinds. The in-memory side iterates the existing in/out edge
// containers; the on-disk backend optimizes this to a targeted single query, avoiding a
// full edge load.
func (g *Graph) NodeFanCounts(ids []string, fanInKinds []basetypes.EdgeKind, fanOutKinds []basetypes.EdgeKind) []graph_store.NodeFanRow {
	if len(ids) == 0 {
		return nil
	}
	inSet := make(map[basetypes.EdgeKind]struct{}, len(fanInKinds))
	for _, k := range fanInKinds {
		inSet[k] = struct{}{}
	}
	outSet := make(map[basetypes.EdgeKind]struct{}, len(fanOutKinds))
	for _, k := range fanOutKinds {
		outSet[k] = struct{}{}
	}
	seen := make(map[string]struct{}, len(ids))
	out := make([]graph_store.NodeFanRow, 0, len(ids))
	for _, id := range ids {
		if id == "" {
			continue
		}
		if _, dup := seen[id]; dup {
			continue
		}
		seen[id] = struct{}{}
		if g.GetNode(id) == nil {
			continue
		}
		row := graph_store.NodeFanRow{NodeID: id}
		if len(inSet) > 0 {
			for _, e := range g.GetInEdges(id) {
				if e == nil {
					continue
				}
				if _, ok := inSet[e.Kind]; ok {
					row.FanIn++
				}
			}
		}
		if len(outSet) > 0 {
			for _, e := range g.GetOutEdges(id) {
				if e == nil {
					continue
				}
				if _, ok := outSet[e.Kind]; ok {
					row.FanOut++
				}
			}
		}
		out = append(out, row)
	}
	return out
}

// NodeIDsByKinds (in-memory): batch-queries node ID lists grouped by node kind.
// Scans all nodes once, filters by kind set, and returns only node IDs without the full
// node objects. The on-disk backend's advantage is projecting only the ID column, reducing
// data transfer and memory footprint. Input kinds are automatically deduplicated to avoid
// repeated scans and redundant results.
func (g *Graph) NodeIDsByKinds(kinds []basetypes.NodeKind) []string {
	if len(kinds) == 0 {
		return nil
	}
	seen := make(map[basetypes.NodeKind]struct{}, len(kinds))
	for _, k := range kinds {
		if k == "" {
			continue
		}
		seen[k] = struct{}{}
	}
	if len(seen) == 0 {
		return nil
	}
	var out []string
	for _, n := range g.AllNodes() {
		if n == nil {
			continue
		}
		if _, ok := seen[n.Kind]; !ok {
			continue
		}
		out = append(out, n.ID)
	}
	return out
}

// NodeDegreeCounts (in-memory): batch-counts node degrees.
// Iterates the specified node ID list and counts total in-edges and out-edges per node,
// optionally filtering by edge kind to count usage-class in-edges. Automatically skips
// non-existent nodes, matching the on-disk backend query semantics.
func (g *Graph) NodeDegreeCounts(ids []string, usageKinds []basetypes.EdgeKind) []graph_store.NodeDegreeRow {
	if len(ids) == 0 {
		return nil
	}
	usage := make(map[basetypes.EdgeKind]struct{}, len(usageKinds))
	for _, k := range usageKinds {
		usage[k] = struct{}{}
	}
	seen := make(map[string]struct{}, len(ids))
	out := make([]graph_store.NodeDegreeRow, 0, len(ids))
	for _, id := range ids {
		if id == "" {
			continue
		}
		if _, dup := seen[id]; dup {
			continue
		}
		seen[id] = struct{}{}
		// Skip unknown ids — the disk backend's WHERE n.id IN $ids
		// clause naturally drops them; mirror that here so both
		// backends return the same row count.
		if g.GetNode(id) == nil {
			continue
		}
		in := g.GetInEdges(id)
		row := graph_store.NodeDegreeRow{
			NodeID:   id,
			InCount:  len(in),
			OutCount: len(g.GetOutEdges(id)),
		}
		if len(usage) > 0 {
			for _, e := range in {
				if e == nil {
					continue
				}
				if _, ok := usage[e.Kind]; ok {
					row.UsageInCount++
				}
			}
		}
		out = append(out, row)
	}
	return out
}

// GetNodeByQualName retrieves a node by its qualified name; returns nil if not found.
// The qualified-name index is sharded, with each shard maintaining only its own nodes'
// index, so all shards must be traversed.
func (g *Graph) GetNodeByQualName(qualName string) *basetypes.Node {
	for _, s := range g.shards {
		s.mu.RLock()
		if n, ok := s.byQual[qualName]; ok {
			s.mu.RUnlock()
			return n
		}
		s.mu.RUnlock()
	}
	return nil
}
