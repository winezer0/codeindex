package graph_memory

import (
	"fmt"

	"github.com/winezer0/codeindex/graphsidecar"
)

// BulkSetChurn is the in-memory implementation of the code-churn batch-write interface.
// Churn data is a plain value type; storing the reference directly is sufficient — no
// deep copy is needed.
func (g *Graph) BulkSetChurn(scopeID string, rows []graphsidecar.Churn) error {
	g.snapshotMu.RLock()
	defer g.snapshotMu.RUnlock()
	// No data to write; return immediately
	if len(rows) == 0 {
		return nil
	}
	if scopeID == "" {
		return fmt.Errorf("churn: scope ID is required")
	}
	codeScope, err := g.requireRegisteredScope(scopeID)
	if err != nil {
		return err
	}

	// Acquire the dedicated mutex for concurrency safety
	g.churnEnrichMu.Lock()
	defer g.churnEnrichMu.Unlock()

	// Lazily initialize the storage map, pre-sizing for performance
	if g.churnEnrich == nil {
		g.churnEnrich = make(map[scopedNodeKey]graphsidecar.Churn, len(rows))
	}

	// Iterate and write data, binding the repo identifier uniformly; duplicate nodes
	// overwrite old values automatically
	for _, r := range rows {
		r.ScopeID = codeScope.ScopeID
		r.RepoPrefix = codeScope.RepoPrefix
		g.churnEnrich[newScopedNodeKey(scopeID, r.NodeID)] = r
	}
	return nil
}

// DeleteChurn is the in-memory implementation of the code-churn delete interface.
// Batch-deletes churn statistics by node ID list.
func (g *Graph) DeleteChurn(scopeID string, nodeIDs []string) error {
	g.snapshotMu.RLock()
	defer g.snapshotMu.RUnlock()
	if len(nodeIDs) == 0 {
		return nil
	}
	if scopeID == "" {
		return fmt.Errorf("churn: scope ID is required")
	}
	if _, err := g.requireRegisteredScope(scopeID); err != nil {
		return err
	}
	g.churnEnrichMu.Lock()
	defer g.churnEnrichMu.Unlock()
	for _, id := range nodeIDs {
		if id != "" {
			delete(g.churnEnrich, newScopedNodeKey(scopeID, id))
		}
	}
	return nil
}

// ChurnRows is the in-memory implementation of the code-churn query interface.
// Queries churn data by repo prefix; an empty repo identifier returns data for all repos.
func (g *Graph) ChurnRows(scopeID string) []graphsidecar.Churn {
	g.churnEnrichMu.Lock()
	defer g.churnEnrichMu.Unlock()
	out := make([]graphsidecar.Churn, 0, len(g.churnEnrich))
	for _, r := range g.churnEnrich {
		if scopeID != "" && r.ScopeID != scopeID {
			continue
		}
		out = append(out, r)
	}
	return out
}
