package graph_memory

import (
	"context"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/parser/basetypes"
)

var _ graph_store.ValueFlowDiagnosticDetailCompactor = (*Graph)(nil)

// CompactValueFlowDiagnosticDetailsContext removes verbose Value Flow
// provenance for one repository while preserving compact gap codes. It runs
// after resolver passes, which may still need the detailed identity to
// discharge a gap proven resolved by derived facts.
func (g *Graph) CompactValueFlowDiagnosticDetailsContext(ctx context.Context, repository scope.RepositoryScope) (int, error) {
	if err := contextErr(ctx); err != nil {
		return 0, err
	}
	if err := scope.ValidateRepositoryScope(repository); err != nil {
		return 0, err
	}

	// Exclude graph readers and writers while replacing node values. Existing
	// readers that already hold a node pointer continue to see an immutable
	// pre-compaction node rather than racing with a metadata-map mutation.
	g.snapshotMu.Lock()
	defer g.snapshotMu.Unlock()

	changed := 0
	for _, shard := range g.shards {
		if err := contextErr(ctx); err != nil {
			if changed > 0 {
				g.edgeMutGen.Add(1)
			}
			return changed, err
		}
		shard.mu.Lock()
		var shardErr error
		for _, node := range shard.nodes {
			if err := contextErr(ctx); err != nil {
				shardErr = err
				break
			}
			if node == nil || node.WorkspaceID != repository.WorkspaceID || node.RepoPrefix != repository.RepoPrefix {
				continue
			}
			if _, exists := node.Meta[basetypes.MetaValueFlowDiagnostics]; !exists {
				continue
			}
			replacement := graph_store.CloneNode(node)
			delete(replacement.Meta, basetypes.MetaValueFlowDiagnostics)
			if len(replacement.Meta) == 0 {
				replacement.Meta = nil
			}
			g.addNodeLocked(shard, replacement)
			changed++
		}
		shard.mu.Unlock()
		if shardErr != nil {
			if changed > 0 {
				g.edgeMutGen.Add(1)
			}
			return changed, shardErr
		}
	}
	if changed > 0 {
		g.edgeMutGen.Add(1)
	}
	return changed, contextErr(ctx)
}
