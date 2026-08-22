package graph_memory

import (
	"fmt"

	"github.com/winezer0/codeindex/graphsidecar"
)

// BulkSetCoverage memory implementation: batch-write interface for code coverage data.
// Batch-writes coverage statistics for the specified repo; identical node IDs directly overwrite existing records.
func (g *Graph) BulkSetCoverage(scopeID string, rows []graphsidecar.Coverage) error {
	g.snapshotMu.RLock()
	defer g.snapshotMu.RUnlock()
	if len(rows) == 0 {
		return nil
	}
	if scopeID == "" {
		return fmt.Errorf("coverage: scope ID is required")
	}
	codeScope, err := g.requireRegisteredScope(scopeID)
	if err != nil {
		return err
	}
	g.coverageEnrichMu.Lock()
	defer g.coverageEnrichMu.Unlock()
	if g.coverageEnrich == nil {
		g.coverageEnrich = make(map[scopedNodeKey]graphsidecar.Coverage, len(rows))
	}
	for _, r := range rows {
		r.ScopeID = codeScope.ScopeID
		r.RepoPrefix = codeScope.RepoPrefix
		g.coverageEnrich[newScopedNodeKey(scopeID, r.NodeID)] = r
	}
	return nil
}

// DeleteCoverage memory implementation: batch-delete interface for code coverage data.
// Batch-deletes coverage statistics by node ID list.
func (g *Graph) DeleteCoverage(scopeID string, nodeIDs []string) error {
	g.snapshotMu.RLock()
	defer g.snapshotMu.RUnlock()
	if len(nodeIDs) == 0 {
		return nil
	}
	if scopeID == "" {
		return fmt.Errorf("coverage: scope ID is required")
	}
	if _, err := g.requireRegisteredScope(scopeID); err != nil {
		return err
	}
	g.coverageEnrichMu.Lock()
	defer g.coverageEnrichMu.Unlock()
	for _, id := range nodeIDs {
		if id != "" {
			delete(g.coverageEnrich, newScopedNodeKey(scopeID, id))
		}
	}
	return nil
}

// CoverageRows query interface for code coverage data (same logic as the activity query).
// When an empty repo prefix is given, returns coverage data for all repos; when a repo is specified,
// returns only the corresponding repo's data.
func (g *Graph) CoverageRows(scopeID string) []graphsidecar.Coverage {
	g.coverageEnrichMu.Lock()
	defer g.coverageEnrichMu.Unlock()
	out := make([]graphsidecar.Coverage, 0, len(g.coverageEnrich))
	for _, r := range g.coverageEnrich {
		if scopeID != "" && r.ScopeID != scopeID {
			continue
		}
		out = append(out, r)
	}
	return out
}
