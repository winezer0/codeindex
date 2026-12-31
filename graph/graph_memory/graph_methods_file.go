package graph_memory

import "github.com/winezer0/parser/basetypes"

// GetFileNodes 返回指定文件中定义的全部节点。
func (g *Graph) getFileNodes(filePath string) []*basetypes.Node {
	g.snapshotMu.RLock()
	defer g.snapshotMu.RUnlock()
	var out []*basetypes.Node
	for _, shard := range g.shards {
		shard.mu.RLock()
		out = append(out, shard.byFile[filePath]...)
		shard.mu.RUnlock()
	}
	return out
}

// EvictFile 删除指定文件的节点及相关边。
func (g *Graph) evictFile(filePath string) (nodesRemoved, edgesRemoved int) {
	g.lockAllWrite()
	defer g.unlockAllWrite()
	var nodes []*basetypes.Node
	for _, shard := range g.shards {
		nodes = append(nodes, shard.byFile[filePath]...)
	}
	if len(nodes) == 0 {
		return 0, 0
	}
	evictedIDs := make(map[string]string, len(nodes))
	for _, node := range nodes {
		evictedIDs[node.ID] = node.RepoPrefix
	}
	for _, node := range nodes {
		shard := g.shardFor(node.ID)
		shard.repoNodeRemove(node)
		delete(shard.nodes, node.ID)
		g.nodeOrdinals.Remove(node.ID)
		if current := shard.byQual[node.QualName]; node.QualName != "" && current != nil && current.ID == node.ID {
			delete(shard.byQual, node.QualName)
		}
		removeNodeFromBucket(shard.byName, shard.byNameIdx, node.Name, node.ID)
		removeNodeFromBucket(shard.byFile, shard.byFileIdx, filePath, node.ID)
		if node.RepoPrefix != "" {
			removeNodeFromBucket(shard.byRepo, shard.byRepoIdx, node.RepoPrefix, node.ID)
		}
	}
	g.deleteSidecarsForNodes(nil, nodes)
	return len(nodes), g.evictEdgesLocked(evictedIDs)
}
