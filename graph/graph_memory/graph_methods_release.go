package graph_memory

import (
	"fmt"

	"github.com/winezer0/codeindex/graphsidecar"
)

// BulkSetReleases in-memory implementation: batch write interface for version release information.
// Batch-stores code version release statistics for the specified repository;
// duplicate node IDs overwrite existing records.
func (g *Graph) BulkSetReleases(scopeID string, rows []graphsidecar.Release) error {
	g.snapshotMu.RLock()
	defer g.snapshotMu.RUnlock()
	if len(rows) == 0 {
		return nil
	}
	if scopeID == "" {
		return fmt.Errorf("release: scope ID is required")
	}
	codeScope, err := g.requireRegisteredScope(scopeID)
	if err != nil {
		return err
	}
	g.releaseEnrichMu.Lock()
	defer g.releaseEnrichMu.Unlock()
	if g.releaseEnrich == nil {
		g.releaseEnrich = make(map[scopedNodeKey]graphsidecar.Release, len(rows))
	}
	for _, r := range rows {
		r.ScopeID = codeScope.ScopeID
		r.RepoPrefix = codeScope.RepoPrefix
		g.releaseEnrich[newScopedNodeKey(scopeID, r.NodeID)] = r
	}
	return nil
}

// DeleteReleases in-memory implementation: batch delete interface for version release information.
// Batch-deletes corresponding code version release data based on a list of node IDs.
func (g *Graph) DeleteReleases(scopeID string, nodeIDs []string) error {
	g.snapshotMu.RLock()
	defer g.snapshotMu.RUnlock()
	if len(nodeIDs) == 0 {
		return nil
	}
	if scopeID == "" {
		return fmt.Errorf("release: scope ID is required")
	}
	if _, err := g.requireRegisteredScope(scopeID); err != nil {
		return err
	}
	g.releaseEnrichMu.Lock()
	defer g.releaseEnrichMu.Unlock()
	for _, id := range nodeIDs {
		if id != "" {
			delete(g.releaseEnrich, newScopedNodeKey(scopeID, id))
		}
	}
	return nil
}

// ReleaseRows queries version release information; passing an empty repo prefix returns data for all repositories
func (g *Graph) ReleaseRows(scopeID string) []graphsidecar.Release {
	g.releaseEnrichMu.Lock()
	defer g.releaseEnrichMu.Unlock()
	out := make([]graphsidecar.Release, 0, len(g.releaseEnrich))
	for _, r := range g.releaseEnrich {
		if scopeID != "" && r.ScopeID != scopeID {
			continue
		}
		out = append(out, r)
	}
	return out
}
