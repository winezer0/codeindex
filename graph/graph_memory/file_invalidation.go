package graph_memory

import (
	"context"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/parser/basetypes"
)

var _ graph_store.FileInvalidationWriter = (*Graph)(nil)

// InvalidateFilesContext atomically removes generated data for several files
// and preserves user-configured import bindings in the same scope.
func (g *Graph) InvalidateFilesContext(ctx context.Context, codeScope scope.CodeScope, files []string) (int, int, error) {
	if err := mutationContext(ctx); err != nil {
		return 0, 0, err
	}
	if err := scope.ValidateCodeScope(codeScope); err != nil {
		return 0, 0, err
	}
	if _, err := g.requireRegisteredScope(codeScope.ScopeID); err != nil {
		return 0, 0, err
	}
	paths, err := canonicalInvalidationPaths(files)
	if err != nil {
		return 0, 0, err
	}
	if len(paths) == 0 {
		return 0, 0, nil
	}
	g.lockAllWrite()
	nodes := make([]*basetypes.Node, 0)
	for _, shard := range g.shards {
		for _, path := range paths {
			for _, node := range shard.byFile[path] {
				if node != nil && node.ScopeID == codeScope.ScopeID && node.ProjectID == codeScope.ProjectID {
					nodes = append(nodes, node)
				}
			}
		}
	}
	evictedIDs := make(map[string]string, len(nodes))
	for _, node := range nodes {
		evictedIDs[node.ID] = node.RepoPrefix
		shard := g.shardFor(node.ID)
		shard.repoNodeRemove(node)
		delete(shard.nodes, node.ID)
		g.nodeOrdinals.Remove(node.ID)
		if current := shard.byQual[node.QualName]; node.QualName != "" && current != nil && current.ID == node.ID {
			delete(shard.byQual, node.QualName)
		}
		removeNodeFromBucket(shard.byName, shard.byNameIdx, node.Name, node.ID)
		removeNodeFromBucket(shard.byFile, shard.byFileIdx, node.FilePath, node.ID)
		if node.RepoPrefix != "" {
			removeNodeFromBucket(shard.byRepo, shard.byRepoIdx, node.RepoPrefix, node.ID)
		}
	}
	edgesRemoved := g.evictEdgesLocked(evictedIDs)
	g.deleteSidecarsForNodes(nil, nodes)
	g.unlockAllWrite()
	bindingsRemoved := g.deleteGeneratedImportBindings(codeScope.ScopeID, paths)
	if (len(nodes) > 0 || bindingsRemoved > 0) && edgesRemoved == 0 {
		g.edgeMutGen.Add(1)
	}
	return len(nodes), edgesRemoved, mutationContext(ctx)
}
func canonicalInvalidationPaths(files []string) ([]string, error) {
	seen := make(map[string]struct{}, len(files))
	paths := make([]string, 0, len(files))
	for _, file := range files {
		if file == "" {
			continue
		}
		path, err := scope.NormalizeRepositoryPath(file)
		if err != nil {
			return nil, err
		}
		if _, ok := seen[path]; ok {
			continue
		}
		seen[path] = struct{}{}
		paths = append(paths, path)
	}
	return paths, nil
}
func (g *Graph) deleteGeneratedImportBindings(scopeID string, files []string) int {
	removed := 0
	g.importBindingsMu.Lock()
	defer g.importBindingsMu.Unlock()
	for _, file := range files {
		key := scopedImportBindingFileKey(scopeID, file)
		bindings := g.importBindings[key]
		kept := bindings[:0]
		for _, binding := range bindings {
			if binding.ResolutionSource == basetypes.ImportBindingSourceUserConfig {
				kept = append(kept, binding)
				continue
			}
			removed++
		}
		if len(kept) == 0 {
			delete(g.importBindings, key)
		} else {
			g.importBindings[key] = kept
		}
	}
	return removed
}
