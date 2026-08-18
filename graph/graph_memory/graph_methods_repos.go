package graph_memory

import (
	"github.com/winezer0/codeindex/graph/estimate"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// GetRepoNodes returns all nodes under the specified repo prefix.
// Each shard maintains a repo-grouped node slice; this method aggregates data across all
// shards and returns it.
func (g *Graph) getRepoNodes(repoPrefix string) []*basetypes.Node {
	var out []*basetypes.Node
	for _, s := range g.shards {
		s.mu.RLock()
		if src := s.byRepo[repoPrefix]; len(src) > 0 {
			out = append(out, src...)
		}
		s.mu.RUnlock()
	}
	return out
}

// GetRepoEdges returns all edges whose source node belongs to the specified repo.
// In-memory implementation of the storage-layer interface: directly iterates the repo-grouped
// nodes within each shard and concatenates their out-edges. Avoids per-node edge-fetch slice
// copies; performance matches the original scan logic. An empty repo prefix returns nil;
// callers should use AllEdges for the full edge set.
func (g *Graph) getRepoEdges(repoPrefix string) []*basetypes.Edge {
	if repoPrefix == "" {
		return nil
	}
	var out []*basetypes.Edge
	for _, s := range g.shards {
		s.mu.RLock()
		for _, n := range s.byRepo[repoPrefix] {
			if src := s.outEdges[n.ID]; len(src) > 0 {
				out = append(out, src...)
			}
		}
		s.mu.RUnlock()
	}
	return out
}

// EvictRepo evicts the specified repo: deletes all nodes belonging to the repo and all
// edges associated with those nodes. Returns the total number of nodes and edges removed.
func (g *Graph) evictRepo(repoPrefix string) (nodesRemoved, edgesRemoved int) {
	g.deleteImportBindingsForRepo(repoPrefix)
	g.lockAllWrite()
	defer g.unlockAllWrite()

	var nodes []*basetypes.Node
	for _, s := range g.shards {
		nodes = append(nodes, s.byRepo[repoPrefix]...)
	}
	if len(nodes) == 0 {
		return 0, 0
	}
	evictedIDs := make(map[string]string, len(nodes))
	for _, n := range nodes {
		evictedIDs[n.ID] = repoPrefix
	}

	for _, n := range nodes {
		s := g.shardFor(n.ID)
		s.repoNodeRemove(n)
		delete(s.nodes, n.ID)
		if n.QualName != "" {
			if cur, ok := s.byQual[n.QualName]; ok && cur.ID == n.ID {
				delete(s.byQual, n.QualName)
			}
		}
		removeNodeFromBucket(s.byName, s.byNameIdx, n.Name, n.ID)
		removeNodeFromBucket(s.byFile, s.byFileIdx, n.FilePath, n.ID)
		removeNodeFromBucket(s.byRepo, s.byRepoIdx, repoPrefix, n.ID)
	}
	nodesRemoved = len(nodes)

	edgesRemoved = g.evictEdgesLocked(evictedIDs)
	return nodesRemoved, edgesRemoved
}

// RepoStats aggregates node and edge metrics by repo, returning per-repo statistics.
func (g *Graph) repoStats() map[string]graph_store.GraphStats {
	g.lockAllRead()
	defer g.unlockAllRead()

	// Aggregate byRepo across shards first.
	repoNodes := make(map[string][]*basetypes.Node)
	for _, s := range g.shards {
		for prefix, nodes := range s.byRepo {
			repoNodes[prefix] = append(repoNodes[prefix], nodes...)
		}
	}

	stats := make(map[string]graph_store.GraphStats, len(repoNodes))
	repoByKind := make(map[string]map[string]int)
	repoByLang := make(map[string]map[string]int)
	repoNodeCount := make(map[string]int)
	for prefix, nodes := range repoNodes {
		repoNodeCount[prefix] = len(nodes)
		byKind := make(map[string]int)
		byLang := make(map[string]int)
		for _, n := range nodes {
			byKind[string(n.Kind)]++
			if n.Language != "" {
				byLang[n.Language]++
			}
		}
		repoByKind[prefix] = byKind
		repoByLang[prefix] = byLang
	}

	// Count edges per repo by the From node's repo. Need to look up the
	// From node in whichever shard owns it.
	repoEdgeCount := make(map[string]int)
	for _, s := range g.shards {
		for _, edges := range s.outEdges {
			for _, e := range edges {
				fromShard := g.shardFor(e.From)
				if fromNode, ok := fromShard.nodes[e.From]; ok && fromNode.RepoPrefix != "" {
					repoEdgeCount[fromNode.RepoPrefix]++
				}
			}
		}
	}

	for prefix := range repoNodes {
		stats[prefix] = graph_store.GraphStats{
			TotalNodes: repoNodeCount[prefix],
			TotalEdges: repoEdgeCount[prefix],
			ByKind:     repoByKind[prefix],
			ByLanguage: repoByLang[prefix],
		}
	}

	return stats
}

// RepoMemoryEstimate estimates the memory footprint of the specified repo.
// Sums the live per-shard counters (maintained in real time by node/edge insertions,
// deletions, and file/repo evictions). Time complexity is O(number of shards), replacing
// the previous high-cost full-node-and-edge scan. Background: the daemon status query
// calls this interface once per repo; in a graph with 488 repos and 1.9 million edges,
// the old full-scan implementation was the single most contended write-lock bottleneck
// during service warmup.
func (g *Graph) RepoMemoryEstimate(repoPrefix string) estimate.RepoMemoryEstimate {
	g.lockAllRead()
	defer g.unlockAllRead()

	var est estimate.RepoMemoryEstimate
	for _, s := range g.shards {
		est.NodeBytes += s.repoNodeBytes[repoPrefix]
		est.NodeCount += s.repoNodeCount[repoPrefix]
		est.EdgeBytes += s.repoEdgeBytes[repoPrefix]
		est.EdgeCount += s.repoEdgeCount[repoPrefix]
	}
	return est
}

// AllRepoMemoryEstimates batch-retrieves memory footprint estimates for all repos.
// Scans all shards in a single pass with one read-lock round. When business logic needs
// to query multiple repos in a loop (e.g., daemon status inspection), prefer this batch
// interface over calling the single-repo query repeatedly.
func (g *Graph) AllRepoMemoryEstimates() map[string]estimate.RepoMemoryEstimate {
	g.lockAllRead()
	defer g.unlockAllRead()

	out := make(map[string]estimate.RepoMemoryEstimate)
	for _, s := range g.shards {
		for prefix, bytes := range s.repoNodeBytes {
			est := out[prefix]
			est.NodeBytes += bytes
			est.NodeCount += s.repoNodeCount[prefix]
			out[prefix] = est
		}
		for prefix, bytes := range s.repoEdgeBytes {
			est := out[prefix]
			est.EdgeBytes += bytes
			est.EdgeCount += s.repoEdgeCount[prefix]
			out[prefix] = est
		}
	}
	return out
}

// RepoPrefixes returns a list of all unique repo prefixes in the graph.
func (g *Graph) repoPrefixes() []string {
	seen := make(map[string]struct{})
	for _, s := range g.shards {
		s.mu.RLock()
		for prefix := range s.byRepo {
			seen[prefix] = struct{}{}
		}
		s.mu.RUnlock()
	}
	prefixes := make([]string, 0, len(seen))
	for prefix := range seen {
		prefixes = append(prefixes, prefix)
	}
	return prefixes
}
