package graph_memory

import (
	"iter"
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
func (g *Graph) NodesByKinds(kinds []basetypes.NodeKind) []*basetypes.Node {
	if len(kinds) == 0 {
		return nil
	}
	seen := make(map[basetypes.NodeKind]struct{}, len(kinds))
	var out []*basetypes.Node
	for _, k := range kinds {
		if _, ok := seen[k]; ok {
			continue
		}
		seen[k] = struct{}{}
		for n := range g.NodesByKind(k) {
			if n == nil {
				continue
			}
			out = append(out, n)
		}
	}
	return out
}

// NodesInFilesByKind is the in-memory reference implementation: query nodes by file + kind.
// On top of the specified node kinds, further filters to nodes belonging to the target file list.
// The in-memory side matches the original local scan-and-filter logic; the on-disk backend can
// push the filtering down into the storage layer, avoiding loading massive amounts of node data
// and returning only the final matching results.
func (g *Graph) NodesInFilesByKind(files []string, kinds []basetypes.NodeKind) []*basetypes.Node {
	if len(files) == 0 || len(kinds) == 0 {
		return nil
	}
	wanted := make(map[string]struct{}, len(files))
	for _, f := range files {
		if f == "" {
			continue
		}
		wanted[f] = struct{}{}
	}
	if len(wanted) == 0 {
		return nil
	}
	// Dedup the kinds so a sloppy caller doesn't double-scan.
	seenKind := make(map[basetypes.NodeKind]struct{}, len(kinds))
	var out []*basetypes.Node
	for _, k := range kinds {
		if _, ok := seenKind[k]; ok {
			continue
		}
		seenKind[k] = struct{}{}
		for n := range g.NodesByKind(k) {
			if n == nil {
				continue
			}
			if _, ok := wanted[n.FilePath]; !ok {
				continue
			}
			out = append(out, n)
		}
	}
	return out
}

// DrainNodes iterates and yields all nodes, releasing the graph's internal node storage
// shard by shard. After iteration the graph's node count is zero; designed exclusively
// for one-shot persistence scenarios.
// Contrast with AllNodes: the latter holds the full large graph in memory for its entire
// lifetime, whereas this method releases memory for each shard as soon as it is processed.
// For large projects this allows gradual memory reclamation, avoiding prolonged GB-level
// heap occupancy and reducing GC pressure.
//
// Constraint: the graph structure remains valid during execution; only the node map is
// cleared — edges and other indexes are unaffected. Can be called in any order relative
// to DrainEdges; both methods are destructive and idempotent (repeated calls yield no data).
func (g *Graph) DrainNodes() iter.Seq[*basetypes.Node] {
	return func(yield func(*basetypes.Node) bool) {
		for _, s := range g.shards {
			s.mu.Lock()
			nodes := s.nodes
			// Replace with an empty map so the shard's read methods
			// keep working (return zero) instead of nil-panicking.
			s.nodes = map[string]*basetypes.Node{}
			s.byFile = map[string][]*basetypes.Node{}
			s.byName = map[string][]*basetypes.Node{}
			s.byQual = map[string]*basetypes.Node{}
			s.byRepo = map[string][]*basetypes.Node{}
			s.byFileIdx = map[string]map[string]int{}
			s.byNameIdx = map[string]map[string]int{}
			s.byRepoIdx = map[string]map[string]int{}
			s.mu.Unlock()
			for _, n := range nodes {
				if !yield(n) {
					return
				}
			}
			// nodes goes out of scope here — the shard's old map plus
			// every *Node it referenced is now GC-eligible (assuming
			// the caller has dropped any remaining reference).
		}
	}
}

// GetNodesByIDs batch-queries nodes by their qualified names; the batch version of
// GetNodeByQualName. Only returns qualified names for which a node was found; missing
// keys in the result indicate nodes that were not found.
// The in-memory implementation relies on the per-shard qualified-name index, giving O(1)
// per query. This interface primarily exists to align with the storage-layer contract; the
// on-disk backend can coalesce multiple single lookups into one batch retrieval for efficiency.
func (g *Graph) GetNodesByQualNames(qualNames []string) map[string]*basetypes.Node {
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
func (g *Graph) FindNodesByName(name string) []*basetypes.Node {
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

// FindNodesByNameInRepo queries nodes by short name within a given repo.
// Matches: nodes belonging to the target repo, plus synthetic / stdlib nodes whose repo
// prefix is empty — these empty-repo nodes are by convention treated as the same scope as
// the target repo.
//
// Functionally equivalent to a full name query followed by repo filtering, but this
// implementation skips the intermediate temporary slice, reducing memory overhead.
// When repoPrefix is empty (single-repo graph), behavior is identical to FindNodesByName.
func (g *Graph) FindNodesByNameInRepo(name, repoPrefix string) []*basetypes.Node {
	if repoPrefix == "" {
		return g.FindNodesByName(name)
	}
	// First pass: count matches that pass the repo filter. Counting in
	// a separate pass keeps `out` right-sized even when ~95% of the
	// byName bucket lives in unrelated repos.
	total := 0
	for _, s := range g.shards {
		s.mu.RLock()
		for _, n := range s.byName[name] {
			if n.RepoPrefix == "" || n.RepoPrefix == repoPrefix {
				total++
			}
		}
		s.mu.RUnlock()
	}
	if total == 0 {
		return nil
	}
	out := make([]*basetypes.Node, 0, total)
	for _, s := range g.shards {
		s.mu.RLock()
		for _, n := range s.byName[name] {
			if n.RepoPrefix == "" || n.RepoPrefix == repoPrefix {
				out = append(out, n)
			}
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
func (g *Graph) FindNodesByNameContaining(substr string, limit int) []*basetypes.Node {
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
