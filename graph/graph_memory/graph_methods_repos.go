package graph_memory

import (
	"github.com/winezer0/codeindex/graph/estimate"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/parser/basetypes"
)

// EvictRepo evicts the specified repo: deletes all nodes belonging to the repo and all
// edges associated with those nodes. Returns the total number of nodes and edges removed.
func (g *Graph) getRepositoryNodes(repository scope.RepositoryScope) []*basetypes.Node {
	var out []*basetypes.Node
	for _, s := range g.shards {
		s.mu.RLock()
		for _, node := range s.nodes {
			if node != nil && node.WorkspaceID == repository.WorkspaceID && node.RepositoryID == repository.RepositoryID {
				out = append(out, node)
			}
		}
		s.mu.RUnlock()
	}
	return out
}

func (g *Graph) evictRepo(repository scope.RepositoryScope) (nodesRemoved, edgesRemoved int) {
	nodes := g.getRepositoryNodes(repository)
	scopeIDs := g.scopeIDsForRepo(repository)
	for _, node := range nodes {
		if node != nil && node.ScopeID != "" {
			scopeIDs[node.ScopeID] = struct{}{}
		}
	}
	g.deleteImportBindingsForScopes(scopeIDs)
	g.deleteSidecarsForNodes(scopeIDs, nodes)
	g.deleteScopes(scopeIDs)
	g.lockAllWrite()
	defer g.unlockAllWrite()

	if len(nodes) == 0 {
		return 0, 0
	}
	evictedIDs := make(map[string]string, len(nodes))
	for _, n := range nodes {
		evictedIDs[n.ID] = n.RepoPrefix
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
		removeNodeFromBucket(s.byRepo, s.byRepoIdx, n.RepoPrefix, n.ID)
	}
	nodesRemoved = len(nodes)

	edgesRemoved = g.evictEdgesLocked(evictedIDs)
	return nodesRemoved, edgesRemoved
}

func (g *Graph) scopeIDsForRepo(repository scope.RepositoryScope) map[string]struct{} {
	ids := make(map[string]struct{})
	g.scopesMu.RLock()
	for id, value := range g.scopes {
		if value.WorkspaceID == repository.WorkspaceID && value.RepositoryID == repository.RepositoryID {
			ids[id] = struct{}{}
		}
	}
	g.scopesMu.RUnlock()
	return ids
}

func (g *Graph) deleteSidecarsForNodes(scopeIDs map[string]struct{}, nodes []*basetypes.Node) {
	ids := make(map[string]struct{}, len(nodes))
	for _, node := range nodes {
		if node != nil {
			ids[node.ID] = struct{}{}
		}
	}
	g.constValuesMu.Lock()
	for key, entry := range g.constValues {
		if nodeInSet(ids, key.nodeID) && hasScope(scopeIDs, key.scopeID) || hasScope(scopeIDs, entry.scopeID) {
			delete(g.constValues, key)
		}
	}
	g.constValuesMu.Unlock()

	g.churnEnrichMu.Lock()
	for key, row := range g.churnEnrich {
		if nodeInSet(ids, key.nodeID) && hasScope(scopeIDs, key.scopeID) || hasScope(scopeIDs, row.ScopeID) {
			delete(g.churnEnrich, key)
		}
	}
	g.churnEnrichMu.Unlock()
	g.coverageEnrichMu.Lock()
	for key, row := range g.coverageEnrich {
		if nodeInSet(ids, key.nodeID) && hasScope(scopeIDs, key.scopeID) || hasScope(scopeIDs, row.ScopeID) {
			delete(g.coverageEnrich, key)
		}
	}
	g.coverageEnrichMu.Unlock()
	g.releaseEnrichMu.Lock()
	for key, row := range g.releaseEnrich {
		if nodeInSet(ids, key.nodeID) && hasScope(scopeIDs, key.scopeID) || hasScope(scopeIDs, row.ScopeID) {
			delete(g.releaseEnrich, key)
		}
	}
	g.releaseEnrichMu.Unlock()
	g.blameEnrichMu.Lock()
	for key, row := range g.blameEnrich {
		if nodeInSet(ids, key.nodeID) && hasScope(scopeIDs, key.scopeID) || hasScope(scopeIDs, row.ScopeID) {
			delete(g.blameEnrich, key)
		}
	}
	g.blameEnrichMu.Unlock()
}

func hasScope(scopeIDs map[string]struct{}, scopeID string) bool {
	_, ok := scopeIDs[scopeID]
	return scopeID != "" && ok
}

func nodeInSet(ids map[string]struct{}, nodeID string) bool {
	_, ok := ids[nodeID]
	return ok
}

func (g *Graph) deleteScopes(scopeIDs map[string]struct{}) {
	userScopes := g.userConfiguredScopeIDs()
	g.scopesMu.Lock()
	defer g.scopesMu.Unlock()
	for id, value := range g.scopes {
		if _, keep := userScopes[id]; keep {
			continue
		}
		if _, ok := scopeIDs[id]; ok {
			delete(g.scopes, id)
			delete(g.scopesByTuple, scopeTuple{value.WorkspaceID, value.RepositoryID, value.ProjectID})
		}
	}
}

func (g *Graph) userConfiguredScopeIDs() map[string]struct{} {
	result := make(map[string]struct{})
	g.importBindingsMu.RLock()
	defer g.importBindingsMu.RUnlock()
	for _, bindings := range g.importBindings {
		for _, binding := range bindings {
			if binding.ResolutionSource == basetypes.ImportBindingSourceUserConfig && binding.ScopeID != "" {
				result[binding.ScopeID] = struct{}{}
			}
		}
	}
	return result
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
			byLang[n.Language]++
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
