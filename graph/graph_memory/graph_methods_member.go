package graph_memory

import (
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// MemberMethodsByType batch-queries member methods grouped by type (in-memory reference implementation).
// Iterates over EdgeMemberOf edges, filters method-type nodes from the associated node table,
// and extracts the four fields required by the resolver; the in-memory logic is fully consistent
// with the parser's original traversal logic. Once wrapped as an independent interface, disk-backed
// implementations can merge the related queries into a single query to optimize I/O.
//
// Returns nil when the graph is empty. Automatically deduplicates by method ID, so even if the same
// membership edge is written multiple times, each method appears only once in the result.
func (g *Graph) MemberMethodsByType() map[string][]graph_store.MemberMethodInfo {
	out := map[string][]graph_store.MemberMethodInfo{}
	seen := map[string]map[string]struct{}{}
	for e := range g.EdgesByKind(basetypes.EdgeMemberOf) {
		if e == nil {
			continue
		}
		m := g.GetNode(e.From)
		if m == nil || m.Kind != basetypes.KindMethod {
			continue
		}
		typeID := e.To
		dedup := seen[typeID]
		if dedup == nil {
			dedup = make(map[string]struct{})
			seen[typeID] = dedup
		}
		if _, ok := dedup[m.ID]; ok {
			continue
		}
		dedup[m.ID] = struct{}{}
		out[typeID] = append(out[typeID], graph_store.MemberMethodInfo{
			MethodID:   m.ID,
			Name:       m.Name,
			FilePath:   m.FilePath,
			StartLine:  m.StartLine,
			RepoPrefix: m.PkgName,
		})
	}
	if len(out) == 0 {
		return nil
	}
	return out
}
