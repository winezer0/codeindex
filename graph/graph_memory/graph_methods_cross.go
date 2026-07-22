package graph_memory

import (
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// CommunityCrossingsByKind (in-memory): counts cross-community edge crossings grouped by kind.
// Scans all edges with a type filter, determines in code whether the two endpoints belong
// to different communities, and tallies the cross-community connections. Matches the
// original hotspot-analysis scan logic; the on-disk backend can push filtering and
// aggregation down into the storage layer. Returns nil when the edge-kind list or the
// node-community map is empty, or when there are no valid cross-community connections,
// unifying front-end and back-end behavior.
func (g *Graph) CommunityCrossingsByKind(kinds []basetypes.EdgeKind, nodeToComm map[string]string) map[string]int {
	if len(kinds) == 0 || len(nodeToComm) == 0 {
		return nil
	}
	set := make(map[basetypes.EdgeKind]struct{}, len(kinds))
	for _, k := range kinds {
		if k == "" {
			continue
		}
		set[k] = struct{}{}
	}
	if len(set) == 0 {
		return nil
	}
	out := make(map[string]int)
	for _, e := range g.AllEdges() {
		if e == nil {
			continue
		}
		if _, ok := set[e.Kind]; !ok {
			continue
		}
		from := nodeToComm[e.From]
		to := nodeToComm[e.To]
		if from == "" || to == "" || from == to {
			continue
		}
		out[e.From]++
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// CrossRepoEdgeCounts (in-memory): counts cross-repo edges.
// Iterates the four cross-repo edge kinds and tallies by (edge kind, source repo, target repo).
// The in-memory side uses a full-scan grouping; the on-disk backend can merge this into a
// single aggregate query for performance. Returns nil when the graph has no cross-repo
// edges, avoiding an empty-slice allocation and unifying front-end and back-end behavior.
func (g *Graph) CrossRepoEdgeCounts() []graph_store.CrossRepoEdgeRow {
	// Define the composite grouping key: edge kind, source repo, target repo
	type key struct {
		kind     basetypes.EdgeKind
		fromRepo string
		toRepo   string
	}
	counts := map[key]int{}
	for _, k := range []basetypes.EdgeKind{
		basetypes.EdgeCrossRepoCalls,
		basetypes.EdgeCrossRepoImplements,
		basetypes.EdgeCrossRepoExtends,
	} {
		for e := range g.EdgesByKind(k) {
			if e == nil {
				continue
			}
			from := g.GetNode(e.From)
			to := g.GetNode(e.To)
			if from == nil || to == nil {
				continue
			}
			counts[key{kind: e.Kind, fromRepo: from.RepoPrefix, toRepo: to.RepoPrefix}]++
		}
	}
	if len(counts) == 0 {
		return nil
	}
	out := make([]graph_store.CrossRepoEdgeRow, 0, len(counts))
	for k, c := range counts {
		out = append(out, graph_store.CrossRepoEdgeRow{
			Kind: k.kind, FromRepo: k.fromRepo, ToRepo: k.toRepo, Count: c,
		})
	}
	return out
}

// CrossRepoCandidates queries cross-repo association edges (in-memory reference).
// Scans all edges, filters by the specified edge kinds, and selects associations where
// the two endpoints belong to different repos. Returns each qualifying edge along with
// the repo prefixes of its endpoints.
//
// Convention: an empty edge-kind list returns empty immediately, matching on-disk backend
// behavior. In a single-repo graph, or when nodes have no repo prefix, the filtering
// rules suppress all results.
func (g *Graph) CrossRepoCandidates(baseKinds []basetypes.EdgeKind) []graph_store.CrossRepoCandidateRow {
	if len(baseKinds) == 0 {
		return nil
	}
	kset := make(map[basetypes.EdgeKind]struct{}, len(baseKinds))
	for _, k := range baseKinds {
		if k == "" {
			continue
		}
		kset[k] = struct{}{}
	}
	if len(kset) == 0 {
		return nil
	}
	var out []graph_store.CrossRepoCandidateRow
	for _, e := range g.AllEdges() {
		if e == nil {
			continue
		}
		if _, ok := kset[e.Kind]; !ok {
			continue
		}
		from := g.GetNode(e.From)
		to := g.GetNode(e.To)
		if from == nil || to == nil {
			continue
		}
		if from.RepoPrefix == "" || to.RepoPrefix == "" {
			continue
		}
		if from.RepoPrefix == to.RepoPrefix {
			continue
		}
		out = append(out, graph_store.CrossRepoCandidateRow{
			Edge:     e,
			FromRepo: from.RepoPrefix,
			ToRepo:   to.RepoPrefix,
		})
	}
	return out
}
