package graph_memory

import (
	"context"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// RemoveNodesByIDContext atomically removes the requested nodes and every edge touching them.
func (g *Graph) RemoveNodesByIDContext(ctx context.Context, ids []string) (int, int, error) {
	if err := mutationContext(ctx); err != nil {
		return 0, 0, err
	}
	if len(ids) == 0 {
		return 0, 0, nil
	}
	requested := make(map[string]struct{}, len(ids))
	for _, id := range ids {
		if id != "" {
			requested[id] = struct{}{}
		}
	}
	g.lockAllWrite()
	defer g.unlockAllWrite()
	nodes := make([]*basetypes.Node, 0, len(requested))
	evicted := make(map[string]string, len(requested))
	for id := range requested {
		shard := g.shardFor(id)
		node := shard.nodes[id]
		if node == nil {
			continue
		}
		nodes = append(nodes, node)
		evicted[id] = node.RepoPrefix
	}
	if len(nodes) == 0 {
		return 0, 0, mutationContext(ctx)
	}
	edgesRemoved := g.evictEdgesLocked(evicted)
	for _, node := range nodes {
		shard := g.shardFor(node.ID)
		shard.repoNodeRemove(node)
		delete(shard.nodes, node.ID)
		g.nodeOrdinals.Remove(node.ID)
		if node.QualName != "" {
			if current := shard.byQual[node.QualName]; current != nil && current.ID == node.ID {
				delete(shard.byQual, node.QualName)
			}
		}
		removeNodeFromBucket(shard.byName, shard.byNameIdx, node.Name, node.ID)
		removeNodeFromBucket(shard.byFile, shard.byFileIdx, node.FilePath, node.ID)
		if node.RepoPrefix != "" {
			removeNodeFromBucket(shard.byRepo, shard.byRepoIdx, node.RepoPrefix, node.ID)
		}
	}
	g.deleteSidecarsForNodes(nil, nodes)
	g.edgeMutGen.Add(1)
	return len(nodes), edgesRemoved, mutationContext(ctx)
}

var _ graph_store.MutationWriter = (*Graph)(nil)
