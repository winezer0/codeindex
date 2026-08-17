package graph_memory

import (
	"github.com/winezer0/codeindex/graphsidecar"
)

// BulkSetBlame in-memory implementation: batch write interface for code blame information
func (g *Graph) BulkSetBlame(repoPrefix string, rows []graphsidecar.Blame) error {
	if len(rows) == 0 {
		return nil
	}
	g.blameEnrichMu.Lock()
	defer g.blameEnrichMu.Unlock()
	if g.blameEnrich == nil {
		g.blameEnrich = make(map[string]graphsidecar.Blame, len(rows))
	}
	for _, r := range rows {
		r.RepoPrefix = repoPrefix
		g.blameEnrich[r.NodeID] = r
	}
	return nil
}

// DeleteBlame in-memory implementation: batch delete interface for code blame information
func (g *Graph) DeleteBlame(nodeIDs []string) error {
	if len(nodeIDs) == 0 {
		return nil
	}
	g.blameEnrichMu.Lock()
	defer g.blameEnrichMu.Unlock()
	for _, id := range nodeIDs {
		if id != "" {
			delete(g.blameEnrich, id)
		}
	}
	return nil
}

// BlameRows queries code blame information; passing an empty repo prefix returns data for all repositories
func (g *Graph) BlameRows(repoPrefix string) []graphsidecar.Blame {
	g.blameEnrichMu.Lock()
	defer g.blameEnrichMu.Unlock()
	out := make([]graphsidecar.Blame, 0, len(g.blameEnrich))
	for _, r := range g.blameEnrich {
		if repoPrefix != "" && r.RepoPrefix != repoPrefix {
			continue
		}
		out = append(out, r)
	}
	return out
}
