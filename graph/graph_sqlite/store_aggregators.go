package graph_sqlite

import (
	"context"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

var _ graph_store.ContextNodeFanAggregator = (*Store)(nil)

func fanEdgeKindArgs(kinds []basetypes.EdgeKind) []any {
	seen := make(map[basetypes.EdgeKind]struct{}, len(kinds))
	args := make([]any, 0, len(kinds))
	for _, kind := range kinds {
		if kind == "" {
			continue
		}
		if _, exists := seen[kind]; exists {
			continue
		}
		seen[kind] = struct{}{}
		args = append(args, string(kind))
	}
	return args
}

// NodeFanCounts 批量返回指定节点在目标边集合中的 fan-in 与 fan-out。
func (s *Store) NodeFanCountsContext(
	ctx context.Context,
	ids []string,
	fanInKinds []basetypes.EdgeKind,
	fanOutKinds []basetypes.EdgeKind,
) ([]graph_store.NodeFanRow, error) {
	if err := contextErr(ctx); err != nil {
		return nil, err
	}
	uniq := dedupeNonEmpty(ids)
	if len(uniq) == 0 {
		return nil, nil
	}
	inArgs := fanEdgeKindArgs(fanInKinds)
	outArgs := fanEdgeKindArgs(fanOutKinds)
	out := make([]graph_store.NodeFanRow, 0, len(uniq))
	for start := 0; start < len(uniq); start += lookupChunkSize {
		end := minInt(start+lookupChunkSize, len(uniq))
		chunk := uniq[start:end]
		fanInExpr, fanOutExpr := "0", "0"
		if len(inArgs) > 0 {
			fanInExpr = `(SELECT COUNT(*) FROM edges e WHERE e.to_id = n.id AND e.kind IN (` +
				inPlaceholders(len(inArgs)) + `))`
		}
		if len(outArgs) > 0 {
			fanOutExpr = `(SELECT COUNT(*) FROM edges e WHERE e.from_id = n.id AND e.kind IN (` +
				inPlaceholders(len(outArgs)) + `))`
		}
		query := `SELECT n.id, ` + fanInExpr + `, ` + fanOutExpr + `
FROM nodes n WHERE n.id IN (` + inPlaceholders(len(chunk)) + `)`
		args := append([]any(nil), inArgs...)
		args = append(args, outArgs...)
		args = append(args, toAnyArgs(chunk)...)
		rows, err := s.db.QueryContext(ctx, query, args...)
		if err != nil {
			return nil, backendErr("node_fan_counts", err)
		}
		for rows.Next() {
			var row graph_store.NodeFanRow
			if err := rows.Scan(&row.NodeID, &row.FanIn, &row.FanOut); err != nil {
				_ = rows.Close()
				return nil, backendErr("node_fan_counts_scan", err)
			}
			out = append(out, row)
		}
		if err := rows.Err(); err != nil {
			_ = rows.Close()
			return nil, backendErr("node_fan_counts_rows", err)
		}
		_ = rows.Close()
	}
	return out, contextErr(ctx)
}
