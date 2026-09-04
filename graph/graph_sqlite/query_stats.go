package graph_sqlite

import (
	"context"
	"database/sql"

	"github.com/winezer0/codeindex/graph/graph_store"
)

// StatsQueryContext returns exact aggregate statistics for the selected node scope.
func (s *Store) StatsQueryContext(ctx context.Context, query graph_store.NodeQuery) (graph_store.GraphStats, error) {
	stats := graph_store.GraphStats{ByKind: map[string]int{}, ByLanguage: map[string]int{}}
	if err := contextErr(ctx); err != nil {
		return stats, err
	}
	where, args := buildNodeFilter(query)
	queryer := s.readQueryer(ctx)
	if err := queryer.QueryRowContext(ctx, "SELECT COUNT(*) FROM nodes WHERE "+where, args...).Scan(&stats.TotalNodes); err != nil {
		return stats, backendErr("stats_query_node_count", err)
	}
	if err := scanGroupedStats(ctx, queryer, "kind", where, args, stats.ByKind); err != nil {
		return stats, backendErr("stats_query_by_kind", err)
	}
	if err := scanGroupedStats(ctx, queryer, "language", where, args, stats.ByLanguage); err != nil {
		return stats, backendErr("stats_query_by_language", err)
	}
	edgeSQL := `WITH scoped_nodes AS (SELECT id FROM nodes WHERE ` + where + `)
		SELECT COUNT(*) FROM edges e
		JOIN scoped_nodes from_node ON from_node.id = e.from_id
		JOIN scoped_nodes to_node ON to_node.id = e.to_id`
	if err := queryer.QueryRowContext(ctx, edgeSQL, args...).Scan(&stats.TotalEdges); err != nil {
		return stats, backendErr("stats_query_edge_count", err)
	}
	return stats, contextErr(ctx)
}

// scanGroupedStats scans one grouped node column into the supplied counts map.
func scanGroupedStats(ctx context.Context, queryer interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}, column, where string, args []any, out map[string]int) error {
	rows, err := queryer.QueryContext(ctx, "SELECT "+column+", COUNT(*) FROM nodes WHERE "+where+" GROUP BY "+column, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var value string
		var count int
		if err := rows.Scan(&value, &count); err != nil {
			return err
		}
		out[value] = count
	}
	return rows.Err()
}
