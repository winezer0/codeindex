package graph_memory

import (
	"github.com/winezer0/codeindex/graph/graph_store"
)

// BulkSetChurn is the in-memory implementation of the code-churn batch-write interface.
// Churn data is a plain value type; storing the reference directly is sufficient — no
// deep copy is needed.
func (g *Graph) BulkSetChurn(repoPrefix string, rows []graph_store.ChurnEnrichment) error {
	// No data to write; return immediately
	if len(rows) == 0 {
		return nil
	}

	// Acquire the dedicated mutex for concurrency safety
	g.churnEnrichMu.Lock()
	defer g.churnEnrichMu.Unlock()

	// Lazily initialize the storage map, pre-sizing for performance
	if g.churnEnrich == nil {
		g.churnEnrich = make(map[string]graph_store.ChurnEnrichment, len(rows))
	}

	// Iterate and write data, binding the repo identifier uniformly; duplicate nodes
	// overwrite old values automatically
	for _, r := range rows {
		r.RepoPrefix = repoPrefix
		g.churnEnrich[r.NodeID] = r
	}
	return nil
}

// DeleteChurn is the in-memory implementation of the code-churn delete interface.
// Batch-deletes churn statistics by node ID list.
func (g *Graph) DeleteChurn(nodeIDs []string) error {
	if len(nodeIDs) == 0 {
		return nil
	}
	g.churnEnrichMu.Lock()
	defer g.churnEnrichMu.Unlock()
	for _, id := range nodeIDs {
		if id != "" {
			delete(g.churnEnrich, id)
		}
	}
	return nil
}

// ChurnRows is the in-memory implementation of the code-churn query interface.
// Queries churn data by repo prefix; an empty repo identifier returns data for all repos.
func (g *Graph) ChurnRows(repoPrefix string) []graph_store.ChurnEnrichment {
	g.churnEnrichMu.Lock()
	defer g.churnEnrichMu.Unlock()
	out := make([]graph_store.ChurnEnrichment, 0, len(g.churnEnrich))
	for _, r := range g.churnEnrich {
		if repoPrefix != "" && r.RepoPrefix != repoPrefix {
			continue
		}
		out = append(out, r)
	}
	return out
}
