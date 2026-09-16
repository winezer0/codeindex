package graph_sqlite

import (
	"context"
	"database/sql"
	"strings"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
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

// EdgeQualityStatsQueryContext returns exact aggregate persisted-edge quality counts.
func (s *Store) EdgeQualityStatsQueryContext(ctx context.Context, query graph_store.EdgeQuery) (graph_store.EdgeQualityStats, error) {
	result := graph_store.EdgeQualityStats{}
	if err := contextErr(ctx); err != nil {
		return result, err
	}
	where, filterArgs := buildEdgeFilter(query)
	unresolvedPattern := basetypes.UnresolvedNodePrefix + "%"
	scopedUnresolvedPattern := "%::" + basetypes.UnresolvedNodePrefix + "%"
	callFlowKinds := basetypes.FlowKinds(basetypes.FlowCall)
	callFlowPlaceholders := strings.TrimRight(strings.Repeat("?,", len(callFlowKinds)), ",")
	querySQL := `WITH quality_edges AS (
		SELECT e.id, e.kind,
			CASE
				WHEN e.resolution_state IN (?, ?) THEN 0
				WHEN e.resolution_state IN (?, ?, ?) THEN 1
				WHEN e.to_id LIKE ? ESCAPE '\' OR e.to_id LIKE ? ESCAPE '\' THEN 1
				ELSE 0
			END AS unresolved,
			CASE WHEN e.kind IN (` + callFlowPlaceholders + `) THEN 1 ELSE 0 END AS call_flow,
			CASE WHEN COALESCE(json_extract(e.meta, '$.callable_fallback'), 0) = 1 THEN 1 ELSE 0 END AS callable_fallback,
			CASE WHEN (e.resolution_evidence & ?) != 0 THEN 1 ELSE 0 END AS exact_catalog,
			CASE WHEN COALESCE(json_extract(e.meta, '$.candidate_count'), 0) > 0
				OR EXISTS (SELECT 1 FROM edge_candidate_targets c WHERE c.edge_id = e.id)
			THEN 1 ELSE 0 END AS has_candidates,
			CASE WHEN EXISTS (
				SELECT 1 FROM json_each(e.meta, '$.candidate_evidence') candidate,
					json_each(candidate.value, '$.supports') support
				WHERE COALESCE(json_extract(support.value, '$.match_type'), '') != ?
			) OR (COALESCE(json_extract(e.meta, '$.candidate_count'), 0) > 0
				AND NOT EXISTS (SELECT 1 FROM json_each(e.meta, '$.candidate_evidence')))
				OR COALESCE(json_extract(e.meta, '$.candidate_truncated'), 0) = 1
				OR (json_type(e.meta, '$.candidate_evidence') IS NOT NULL
					AND json_type(e.meta, '$.candidate_evidence') != 'array')
			THEN 1 ELSE 0 END AS has_selection_candidates,
			e.to_id, e.origin
		FROM edges e JOIN nodes f ON f.id=e.from_id LEFT JOIN nodes t ON t.id=e.to_id
		WHERE ` + where + `)
	SELECT COUNT(*),
		COALESCE(SUM(CASE WHEN unresolved=0 THEN 1 ELSE 0 END), 0),
		COALESCE(SUM(unresolved), 0),
		COALESCE(SUM(CASE WHEN unresolved=1 AND has_candidates=1 THEN 1 ELSE 0 END), 0),
		COALESCE(SUM(CASE WHEN unresolved=0 AND has_candidates=1 THEN 1 ELSE 0 END), 0),
		COALESCE(SUM(CASE WHEN unresolved=0 AND has_selection_candidates=1 THEN 1 ELSE 0 END), 0),
		COALESCE(SUM(CASE WHEN unresolved=0 AND has_candidates=1 AND has_selection_candidates=0 THEN 1 ELSE 0 END), 0),
		COALESCE(SUM(CASE WHEN unresolved=0 AND origin=? THEN 1 ELSE 0 END), 0),
		COUNT(DISTINCT CASE WHEN unresolved=1 THEN to_id END),
		COALESCE(SUM(call_flow), 0),
		COALESCE(SUM(CASE WHEN call_flow=1 AND unresolved=0 THEN 1 ELSE 0 END), 0),
		COALESCE(SUM(CASE WHEN call_flow=1 AND unresolved=1 THEN 1 ELSE 0 END), 0),
		COALESCE(SUM(CASE WHEN unresolved=0 AND callable_fallback=0 AND exact_catalog=1 THEN 1 ELSE 0 END), 0),
		COALESCE(SUM(CASE WHEN unresolved=0 AND callable_fallback=1 THEN 1 ELSE 0 END), 0)
	FROM quality_edges`
	args := []any{
		basetypes.ResolutionResolved, basetypes.ResolutionExternal,
		basetypes.ResolutionUnresolved, basetypes.ResolutionAmbiguous, basetypes.ResolutionMissing,
		unresolvedPattern, scopedUnresolvedPattern,
	}
	for _, kind := range callFlowKinds {
		args = append(args, kind)
	}
	args = append(args, basetypes.EvidenceSystemCatalog)
	args = append(args, basetypes.CandidateMatchDynamicDispatch)
	args = append(args, filterArgs...)
	args = append(args, basetypes.OriginSpeculative)
	err := s.readQueryer(ctx).QueryRowContext(ctx, querySQL, args...).Scan(
		&result.TotalEdgeCount, &result.ResolvedEdgeCount, &result.UnresolvedEdgeCount,
		&result.CandidateEvidenceEdgeCount, &result.ResolvedCandidateEvidenceCount,
		&result.SelectionCandidateResidueCount, &result.AuditCandidateEvidenceCount,
		&result.SpeculativeResolvedEdgeCount, &result.VirtualUnresolvedTargetCount,
		&result.CallEdgeCount, &result.ResolvedCallEdgeCount, &result.UnresolvedCallEdgeCount,
		&result.ExactCatalogResolvedCount, &result.CallableFallbackResolvedCount,
	)
	if err != nil {
		return result, backendErr("edge_quality_stats_query", err)
	}
	return result, contextErr(ctx)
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
