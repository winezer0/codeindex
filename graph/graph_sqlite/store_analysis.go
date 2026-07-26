package graph_sqlite

import (
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

var _ graph_store.DeadCodeCandidator = (*Store)(nil)

func dedupeAnalysisEdgeKinds(in []basetypes.EdgeKind) []basetypes.EdgeKind {
	seen := make(map[basetypes.EdgeKind]struct{}, len(in))
	out := make([]basetypes.EdgeKind, 0, len(in))
	for _, kind := range in {
		if kind == "" {
			continue
		}
		if _, exists := seen[kind]; exists {
			continue
		}
		seen[kind] = struct{}{}
		out = append(out, kind)
	}
	return out
}

// DeadCodeCandidates 返回没有有效入边的结构化死代码候选节点。
func (s *Store) DeadCodeCandidates(
	allowedNodeKinds []basetypes.NodeKind,
	allowedInEdgeKinds map[basetypes.NodeKind][]basetypes.EdgeKind,
) []*basetypes.Node {
	if len(allowedNodeKinds) == 0 {
		return nil
	}
	var out []*basetypes.Node
	for _, nodeKind := range allowedNodeKinds {
		allowed := dedupeAnalysisEdgeKinds(allowedInEdgeKinds[nodeKind])
		query := `SELECT ` + lookupNodeCols + ` FROM nodes n
WHERE n.kind = ?
  AND NOT EXISTS (SELECT 1 FROM edges e WHERE e.to_id = n.id)
ORDER BY n.id`
		args := []any{string(nodeKind)}
		if len(allowed) > 0 {
			query = `SELECT ` + lookupNodeCols + ` FROM nodes n
WHERE n.kind = ?
  AND NOT EXISTS (SELECT 1 FROM edges e WHERE e.to_id = n.id AND e.kind IN (` + inPlaceholders(len(allowed)) + `))
ORDER BY n.id`
			for _, edgeKind := range allowed {
				args = append(args, string(edgeKind))
			}
		}
		for _, node := range s.queryNodesSQL(query, args...) {
			if node != nil {
				out = append(out, node)
			}
		}
	}
	return out
}
