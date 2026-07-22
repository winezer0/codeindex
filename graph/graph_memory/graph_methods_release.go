package graph_memory

import (
	"github.com/winezer0/codeindex/graph/graph_store"
)

// BulkSetReleases in-memory implementation: batch write interface for version release information.
// Batch-stores code version release statistics for the specified repository;
// duplicate node IDs overwrite existing records.
func (g *Graph) BulkSetReleases(repoPrefix string, rows []graph_store.ReleaseEnrichment) error {
	if len(rows) == 0 {
		return nil
	}
	g.releaseEnrichMu.Lock()
	defer g.releaseEnrichMu.Unlock()
	if g.releaseEnrich == nil {
		g.releaseEnrich = make(map[string]graph_store.ReleaseEnrichment, len(rows))
	}
	for _, r := range rows {
		r.RepoPrefix = repoPrefix
		g.releaseEnrich[r.NodeID] = r
	}
	return nil
}

// DeleteReleases in-memory implementation: batch delete interface for version release information.
// Batch-deletes corresponding code version release data based on a list of node IDs.
func (g *Graph) DeleteReleases(nodeIDs []string) error {
	if len(nodeIDs) == 0 {
		return nil
	}
	g.releaseEnrichMu.Lock()
	defer g.releaseEnrichMu.Unlock()
	for _, id := range nodeIDs {
		if id != "" {
			delete(g.releaseEnrich, id)
		}
	}
	return nil
}

// ReleaseRows queries version release information; passing an empty repo prefix returns data for all repositories
func (g *Graph) ReleaseRows(repoPrefix string) []graph_store.ReleaseEnrichment {
	g.releaseEnrichMu.Lock()
	defer g.releaseEnrichMu.Unlock()
	out := make([]graph_store.ReleaseEnrichment, 0, len(g.releaseEnrich))
	for _, r := range g.releaseEnrich {
		if repoPrefix != "" && r.RepoPrefix != repoPrefix {
			continue
		}
		out = append(out, r)
	}
	return out
}
