package graph_memory

import (
	"fmt"

	"github.com/winezer0/codeindex/graphsidecar"
)

// BulkSetBlame in-memory implementation: batch write interface for code blame information
func (g *Graph) BulkSetBlame(scopeID string, rows []graphsidecar.Blame) error {
	g.snapshotMu.RLock()
	defer g.snapshotMu.RUnlock()
	if len(rows) == 0 {
		return nil
	}
	if scopeID == "" {
		return fmt.Errorf("blame: scope ID is required")
	}
	codeScope, err := g.requireRegisteredScope(scopeID)
	if err != nil {
		return err
	}
	g.blameEnrichMu.Lock()
	defer g.blameEnrichMu.Unlock()
	if g.blameEnrich == nil {
		g.blameEnrich = make(map[scopedNodeKey]graphsidecar.Blame, len(rows))
	}
	for _, r := range rows {
		r.ScopeID = codeScope.ScopeID
		r.RepoPrefix = codeScope.RepoPrefix
		g.blameEnrich[newScopedNodeKey(scopeID, r.NodeID)] = r
	}
	return nil
}

// DeleteBlame in-memory implementation: batch delete interface for code blame information
func (g *Graph) DeleteBlame(scopeID string, nodeIDs []string) error {
	g.snapshotMu.RLock()
	defer g.snapshotMu.RUnlock()
	if len(nodeIDs) == 0 {
		return nil
	}
	if scopeID == "" {
		return fmt.Errorf("blame: scope ID is required")
	}
	if _, err := g.requireRegisteredScope(scopeID); err != nil {
		return err
	}
	g.blameEnrichMu.Lock()
	defer g.blameEnrichMu.Unlock()
	for _, id := range nodeIDs {
		if id != "" {
			delete(g.blameEnrich, newScopedNodeKey(scopeID, id))
		}
	}
	return nil
}

// BlameRows queries code blame information; passing an empty repo prefix returns data for all repositories
func (g *Graph) BlameRows(scopeID string) []graphsidecar.Blame {
	g.blameEnrichMu.Lock()
	defer g.blameEnrichMu.Unlock()
	out := make([]graphsidecar.Blame, 0, len(g.blameEnrich))
	for _, r := range g.blameEnrich {
		if scopeID != "" && r.ScopeID != scopeID {
			continue
		}
		out = append(out, r)
	}
	return out
}
