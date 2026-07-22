package graph_memory

import (
	"github.com/winezer0/codeindex/graph/graph_store"
)

// BulkSetCoverage memory implementation: batch-write interface for code coverage data.
// Batch-writes coverage statistics for the specified repo; identical node IDs directly overwrite existing records.
func (g *Graph) BulkSetCoverage(repoPrefix string, rows []graph_store.CoverageEnrichment) error {
	if len(rows) == 0 {
		return nil
	}
	g.coverageEnrichMu.Lock()
	defer g.coverageEnrichMu.Unlock()
	if g.coverageEnrich == nil {
		g.coverageEnrich = make(map[string]graph_store.CoverageEnrichment, len(rows))
	}
	for _, r := range rows {
		r.RepoPrefix = repoPrefix
		g.coverageEnrich[r.NodeID] = r
	}
	return nil
}

// DeleteCoverage memory implementation: batch-delete interface for code coverage data.
// Batch-deletes coverage statistics by node ID list.
func (g *Graph) DeleteCoverage(nodeIDs []string) error {
	if len(nodeIDs) == 0 {
		return nil
	}
	g.coverageEnrichMu.Lock()
	defer g.coverageEnrichMu.Unlock()
	for _, id := range nodeIDs {
		if id != "" {
			delete(g.coverageEnrich, id)
		}
	}
	return nil
}

// CoverageRows query interface for code coverage data (same logic as the activity query).
// When an empty repo prefix is given, returns coverage data for all repos; when a repo is specified,
// returns only the corresponding repo's data.
func (g *Graph) CoverageRows(repoPrefix string) []graph_store.CoverageEnrichment {
	g.coverageEnrichMu.Lock()
	defer g.coverageEnrichMu.Unlock()
	out := make([]graph_store.CoverageEnrichment, 0, len(g.coverageEnrich))
	for _, r := range g.coverageEnrich {
		if repoPrefix != "" && r.RepoPrefix != repoPrefix {
			continue
		}
		out = append(out, r)
	}
	return out
}
