package graph_sqlite

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

var _ graph_store.ContextQueryReader = (*Store)(nil)
var _ graph_store.ContextReader = (*Store)(nil)
var _ graph_store.ContextReadSessionProvider = (*Store)(nil)
var _ graph_store.ImportBindingReader = (*Store)(nil)
var _ graph_store.ContextProjectionSnapshotReader = (*Store)(nil)

// GetNodeContext reads one node with a context-aware SQLite query.
func (s *Store) GetNodeContext(ctx context.Context, id string) (*basetypes.Node, error) {
	if err := contextErr(ctx); err != nil {
		return nil, err
	}
	node, err := scanNode(s.readStmt(ctx, s.stmtGetNode).QueryRowContext(ctx, id))
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, backendErr("get_node", err)
	}
	return node, nil
}

// GetNodesByIDsContext reads a node batch with context-aware SQLite queries.
func (s *Store) GetNodesByIDsContext(ctx context.Context, ids []string) (map[string]*basetypes.Node, error) {
	if err := contextErr(ctx); err != nil {
		return nil, err
	}
	uniq := uniqueIDs(ids)
	if len(uniq) == 0 {
		return nil, nil
	}
	out := make(map[string]*basetypes.Node, len(uniq))
	for start := 0; start < len(uniq); start += lookupChunkSize {
		end := start + lookupChunkSize
		if end > len(uniq) {
			end = len(uniq)
		}
		rows, err := s.queryNodesContext(ctx, uniq[start:end])
		if err != nil {
			return nil, err
		}
		for _, node := range rows {
			if node != nil {
				out[node.ID] = node
			}
		}
	}
	return out, nil
}

// GetOutEdgesContext reads outgoing edges with a context-aware SQLite query.
func (s *Store) GetOutEdgesContext(ctx context.Context, nodeID string) ([]*basetypes.Edge, error) {
	return s.queryEdgesContext(ctx, s.stmtOutEdges, nodeID)
}

// GetInEdgesContext reads incoming edges with a context-aware SQLite query.
func (s *Store) GetInEdgesContext(ctx context.Context, nodeID string) ([]*basetypes.Edge, error) {
	return s.queryEdgesContext(ctx, s.stmtInEdges, nodeID)
}

func (s *Store) GetOutEdgesByNodeIDsContext(ctx context.Context, ids []string) (map[string][]*basetypes.Edge, error) {
	if err := contextErr(ctx); err != nil {
		return nil, err
	}
	return s.queryEdgesByNodeIDsContext(ctx, ids, "from_id", func(edge *basetypes.Edge) string { return edge.From })
}

func (s *Store) GetInEdgesByNodeIDsContext(ctx context.Context, ids []string) (map[string][]*basetypes.Edge, error) {
	if err := contextErr(ctx); err != nil {
		return nil, err
	}
	return s.queryEdgesByNodeIDsContext(ctx, ids, "to_id", func(edge *basetypes.Edge) string { return edge.To })
}

// ProjectionInputsContext reads all nodes and edges in one SQLite read
// transaction. Dispatch projection must not combine two independently timed
// statements: a concurrent writer could otherwise produce a mixed graph.
func (s *Store) ProjectionInputsContext(ctx context.Context) ([]*basetypes.Node, []*basetypes.Edge, error) {
	if err := contextErr(ctx); err != nil {
		return nil, nil, err
	}
	if tx := readTxFromContext(ctx); tx != nil {
		nodes, err := queryNodesRowsContext(ctx, tx, `SELECT `+lookupNodeCols+` FROM nodes`)
		if err != nil {
			return nil, nil, err
		}
		edges, err := queryEdgesRowsContext(ctx, tx, `SELECT `+lookupEdgeCols+` FROM edges`)
		return nodes, edges, err
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, nil, backendErr("projection_begin", err)
	}
	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback()
		}
	}()
	nodes, err := queryNodesRowsContext(ctx, tx, `SELECT `+lookupNodeCols+` FROM nodes`)
	if err != nil {
		return nil, nil, err
	}
	edges, err := queryEdgesRowsContext(ctx, tx, `SELECT `+lookupEdgeCols+` FROM edges`)
	if err != nil {
		return nil, nil, err
	}
	if err := contextErr(ctx); err != nil {
		return nil, nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, nil, backendErr("projection_commit", err)
	}
	committed = true
	return nodes, edges, nil
}

// AllNodesContext scans all nodes with a context-aware SQLite query.
func (s *Store) AllNodesContext(ctx context.Context) ([]*basetypes.Node, error) {
	if err := contextErr(ctx); err != nil {
		return nil, err
	}
	rows, err := s.readStmt(ctx, s.stmtAllNodes).QueryContext(ctx)
	if err != nil {
		return nil, backendErr("all_nodes", err)
	}
	defer func() { _ = rows.Close() }()
	var out []*basetypes.Node
	for rows.Next() {
		node, scanErr := scanNode(rows)
		if scanErr != nil {
			return nil, backendErr("all_nodes_scan", scanErr)
		}
		out = append(out, node)
		if err := contextErr(ctx); err != nil {
			return nil, err
		}
	}
	if err := rows.Err(); err != nil {
		return nil, backendErr("all_nodes_rows", err)
	}
	return out, contextErr(ctx)
}

// AllEdgesContext scans all edges with a context-aware SQLite query.
func (s *Store) AllEdgesContext(ctx context.Context) ([]*basetypes.Edge, error) {
	if err := contextErr(ctx); err != nil {
		return nil, err
	}
	rows, err := s.readStmt(ctx, s.stmtAllEdges).QueryContext(ctx)
	if err != nil {
		return nil, backendErr("all_edges", err)
	}
	defer func() { _ = rows.Close() }()
	var out []*basetypes.Edge
	for rows.Next() {
		edge, scanErr := scanEdge(rows)
		if scanErr != nil {
			return nil, backendErr("all_edges_scan", scanErr)
		}
		out = append(out, edge)
		if err := contextErr(ctx); err != nil {
			return nil, err
		}
	}
	if err := rows.Err(); err != nil {
		return nil, backendErr("all_edges_rows", err)
	}
	return out, contextErr(ctx)
}

// StatsContext returns aggregate statistics using context-aware SQLite
// statements. Unlike Stats, backend errors are returned to the caller.
func (s *Store) StatsContext(ctx context.Context) (graph_store.GraphStats, error) {
	stats := graph_store.GraphStats{ByKind: map[string]int{}, ByLanguage: map[string]int{}}
	if err := contextErr(ctx); err != nil {
		return stats, err
	}
	if err := s.readStmt(ctx, s.stmtNodeCount).QueryRowContext(ctx).Scan(&stats.TotalNodes); err != nil {
		return stats, backendErr("stats_node_count", err)
	}
	if err := s.readStmt(ctx, s.stmtEdgeCount).QueryRowContext(ctx).Scan(&stats.TotalEdges); err != nil {
		return stats, backendErr("stats_edge_count", err)
	}
	if err := scanStatsContext(ctx, s.readStmt(ctx, s.stmtStatsByKind), func(kind string, count int) { stats.ByKind[kind] = count }); err != nil {
		return stats, backendErr("stats_by_kind", err)
	}
	if err := scanStatsContext(ctx, s.readStmt(ctx, s.stmtStatsByLanguage), func(language string, count int) {
		if language != "" {
			stats.ByLanguage[language] = count
		}
	}); err != nil {
		return stats, backendErr("stats_by_language", err)
	}
	return stats, contextErr(ctx)
}

// RepoStatsContext returns per-repository statistics using context-aware
// SQLite statements. Unlike RepoStats, backend errors are returned.
func (s *Store) RepoStatsContext(ctx context.Context) (map[string]graph_store.GraphStats, error) {
	out := map[string]graph_store.GraphStats{}
	if err := contextErr(ctx); err != nil {
		return out, err
	}
	rows, err := s.readStmt(ctx, s.stmtRepoStatsNodes).QueryContext(ctx)
	if err != nil {
		return out, backendErr("repo_stats_nodes", err)
	}
	for rows.Next() {
		var repo, kind, language string
		var count int
		if err := rows.Scan(&repo, &kind, &language, &count); err != nil {
			_ = rows.Close()
			return out, backendErr("repo_stats_nodes_scan", err)
		}
		stats := out[repo]
		if stats.ByKind == nil {
			stats.ByKind = map[string]int{}
			stats.ByLanguage = map[string]int{}
		}
		stats.TotalNodes += count
		stats.ByKind[kind] += count
		stats.ByLanguage[language] += count
		out[repo] = stats
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return out, backendErr("repo_stats_nodes_rows", err)
	}
	_ = rows.Close()
	rows, err = s.readStmt(ctx, s.stmtRepoStatsEdges).QueryContext(ctx)
	if err != nil {
		return out, backendErr("repo_stats_edges", err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var repo string
		var count int
		if err := rows.Scan(&repo, &count); err != nil {
			return out, backendErr("repo_stats_edges_scan", err)
		}
		stats := out[repo]
		if stats.ByKind == nil {
			stats.ByKind = map[string]int{}
			stats.ByLanguage = map[string]int{}
		}
		stats.TotalEdges = count
		out[repo] = stats
	}
	if err := rows.Err(); err != nil {
		return out, backendErr("repo_stats_edges_rows", err)
	}
	return out, contextErr(ctx)
}

func (s *Store) GetNodeByQualNameContext(ctx context.Context, name string) (*basetypes.Node, error) {
	if err := contextErr(ctx); err != nil {
		return nil, err
	}
	rows, err := queryNodesRowsContext(ctx, s.readQueryer(ctx), `SELECT `+lookupNodeCols+` FROM nodes WHERE qual_name = ? LIMIT 1`, name)
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	return rows[0], nil
}

func (s *Store) GetNodesByQualNamesContext(ctx context.Context, names []string) (map[string]*basetypes.Node, error) {
	uniq := dedupeNonEmpty(names)
	if len(uniq) == 0 {
		return nil, contextErr(ctx)
	}
	out := make(map[string]*basetypes.Node, len(uniq))
	for start := 0; start < len(uniq); start += lookupChunkSize {
		end := minInt(start+lookupChunkSize, len(uniq))
		query := `SELECT ` + lookupNodeCols + ` FROM nodes WHERE qual_name IN (` + inPlaceholders(end-start) + `)`
		rows, err := queryNodesRowsContext(ctx, s.readQueryer(ctx), query, toAnyArgs(uniq[start:end])...)
		if err != nil {
			return nil, err
		}
		for _, node := range rows {
			if node != nil {
				if _, exists := out[node.QualName]; !exists {
					out[node.QualName] = node
				}
			}
		}
	}
	return out, contextErr(ctx)
}

func (s *Store) FindNodesByNameContext(ctx context.Context, name string) ([]*basetypes.Node, error) {
	return queryNodesRowsContext(ctx, s.readQueryer(ctx), `SELECT `+lookupNodeCols+` FROM nodes WHERE name = ?`, name)
}

func (s *Store) FindNodesByNameInRepoContext(ctx context.Context, name, repo string) ([]*basetypes.Node, error) {
	return queryNodesRowsContext(ctx, s.readQueryer(ctx), `SELECT `+lookupNodeCols+` FROM nodes WHERE name = ? AND repo_prefix = ?`, name, repo)
}

func (s *Store) FindNodesByNameContainingContext(ctx context.Context, name string, limit int) ([]*basetypes.Node, error) {
	if name == "" {
		return nil, nil
	}
	query := `SELECT ` + lookupNodeCols + ` FROM nodes WHERE LOWER(name) LIKE ? ESCAPE '\' ORDER BY id`
	args := []any{strings.ToLower("%" + escapeLikePattern(name) + "%")}
	if limit > 0 {
		query += ` LIMIT ?`
		args = append(args, limit)
	}
	return queryNodesRowsContext(ctx, s.readQueryer(ctx), query, args...)
}

func (s *Store) FindNodesByNamesContext(ctx context.Context, names []string) (map[string][]*basetypes.Node, error) {
	uniq := dedupeNonEmpty(names)
	if len(uniq) == 0 {
		return nil, contextErr(ctx)
	}
	out := make(map[string][]*basetypes.Node, len(uniq))
	for start := 0; start < len(uniq); start += lookupChunkSize {
		end := minInt(start+lookupChunkSize, len(uniq))
		query := `SELECT ` + lookupNodeCols + ` FROM nodes WHERE name IN (` + inPlaceholders(end-start) + `)`
		rows, err := queryNodesRowsContext(ctx, s.readQueryer(ctx), query, toAnyArgs(uniq[start:end])...)
		if err != nil {
			return nil, err
		}
		for _, node := range rows {
			if node != nil {
				out[node.Name] = append(out[node.Name], node)
			}
		}
	}
	return out, contextErr(ctx)
}

func (s *Store) GetFileNodesContext(ctx context.Context, path string) ([]*basetypes.Node, error) {
	return queryNodesRowsContext(ctx, s.readQueryer(ctx), `SELECT `+lookupNodeCols+` FROM nodes WHERE file_path = ?`, path)
}

func (s *Store) GetRepoNodesContext(ctx context.Context, repo string) ([]*basetypes.Node, error) {
	return queryNodesRowsContext(ctx, s.readQueryer(ctx), `SELECT `+lookupNodeCols+` FROM nodes WHERE repo_prefix = ?`, repo)
}

func (s *Store) RepoPrefixesContext(ctx context.Context) ([]string, error) {
	rows, err := s.readQueryer(ctx).QueryContext(ctx, `SELECT DISTINCT repo_prefix FROM nodes WHERE repo_prefix <> '' ORDER BY repo_prefix`)
	if err != nil {
		return nil, backendErr("repo_prefixes", err)
	}
	defer func() { _ = rows.Close() }()
	var out []string
	for rows.Next() {
		var value string
		if err := rows.Scan(&value); err != nil {
			return nil, backendErr("repo_prefixes_scan", err)
		}
		out = append(out, value)
	}
	return out, backendErr("repo_prefixes_rows", rows.Err())
}

func (s *Store) GetRepoEdgesContext(ctx context.Context, repo string) ([]*basetypes.Edge, error) {
	query := `SELECT ` + lookupEdgeCols + ` FROM edges WHERE from_id IN (SELECT id FROM nodes WHERE repo_prefix = ?)`
	return queryEdgesRowsContext(ctx, s.readQueryer(ctx), query, repo)
}

func (s *Store) NodesByKindContext(ctx context.Context, kind basetypes.NodeKind) ([]*basetypes.Node, error) {
	return queryNodesRowsContext(ctx, s.readQueryer(ctx), `SELECT `+lookupNodeCols+` FROM nodes WHERE kind = ?`, string(kind))
}

func (s *Store) EdgesByKindContext(ctx context.Context, kind basetypes.EdgeKind) ([]*basetypes.Edge, error) {
	return queryEdgesRowsContext(ctx, s.readQueryer(ctx), `SELECT `+lookupEdgeCols+` FROM edges WHERE kind = ?`, string(kind))
}

func (s *Store) EdgesWithUnresolvedTargetContext(ctx context.Context) ([]*basetypes.Edge, error) {
	return queryEdgesRowsContext(ctx, s.readQueryer(ctx), `SELECT `+lookupEdgeCols+` FROM edges WHERE (to_id >= 'UNRS::' AND to_id < 'UNRS:;') OR to_id LIKE '%::UNRS::%'`)
}

func (s *Store) NodeCountContext(ctx context.Context) (int, error) {
	var count int
	err := s.readQueryer(ctx).QueryRowContext(ctx, `SELECT COUNT(*) FROM nodes`).Scan(&count)
	return count, backendErr("node_count", err)
}

func (s *Store) EdgeCountContext(ctx context.Context) (int, error) {
	var count int
	err := s.readQueryer(ctx).QueryRowContext(ctx, `SELECT COUNT(*) FROM edges`).Scan(&count)
	return count, backendErr("edge_count", err)
}

func (s *Store) EdgeIdentityRevisionsContext(ctx context.Context) (int, error) {
	if err := contextErr(ctx); err != nil {
		return 0, err
	}
	return int(s.edgeIdentityRevs.Load()), nil
}

// ProjectionRevisionContext returns the process-lifetime graph mutation revision.
func (s *Store) ProjectionRevisionContext(ctx context.Context) (uint64, error) {
	if err := contextErr(ctx); err != nil {
		return 0, err
	}
	return s.projectionRev.Load(), contextErr(ctx)
}

func (s *Store) VerifyEdgeIdentitiesContext(ctx context.Context) error {
	if err := contextErr(ctx); err != nil {
		return err
	}
	// SQLite stores each edge exactly once, so there is no additional
	// adjacency identity traversal to perform.
	return nil
}

func scanStatsContext(ctx context.Context, stmt *sql.Stmt, add func(string, int)) error {
	rows, err := stmt.QueryContext(ctx)
	if err != nil {
		return backendErr("stats_query", err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var key string
		var count int
		if err := rows.Scan(&key, &count); err != nil {
			return backendErr("stats_scan", err)
		}
		add(key, count)
	}
	return backendErr("stats_rows", rows.Err())
}

func (s *Store) queryNodesContext(ctx context.Context, ids []string) ([]*basetypes.Node, error) {
	args := stringArgs(ids)
	query := `SELECT ` + lookupNodeCols + ` FROM nodes WHERE id IN (` + placeholders(len(args)) + `)`
	return queryNodesRowsContext(ctx, s.readQueryer(ctx), query, args...)
}

func queryNodesRowsContext(ctx context.Context, queryer interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}, query string, args ...any) ([]*basetypes.Node, error) {
	rows, err := queryer.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, backendErr("query_nodes", err)
	}
	defer func() { _ = rows.Close() }()
	var out []*basetypes.Node
	for rows.Next() {
		node, scanErr := scanNode(rows)
		if scanErr != nil {
			return nil, backendErr("query_nodes_scan", scanErr)
		}
		out = append(out, node)
	}
	if err := rows.Err(); err != nil {
		return nil, backendErr("query_nodes_rows", err)
	}
	return out, nil
}

func queryEdgesRowsContext(ctx context.Context, queryer interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}, query string, args ...any) ([]*basetypes.Edge, error) {
	rows, err := queryer.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, backendErr("query_edges", err)
	}
	defer func() { _ = rows.Close() }()
	var out []*basetypes.Edge
	for rows.Next() {
		edge, scanErr := scanEdge(rows)
		if scanErr != nil {
			return nil, backendErr("query_edges_scan", scanErr)
		}
		out = append(out, edge)
	}
	if err := rows.Err(); err != nil {
		return nil, backendErr("query_edges_rows", err)
	}
	return out, nil
}

func (s *Store) queryEdgesByNodeIDsContext(ctx context.Context, ids []string, column string, key func(*basetypes.Edge) string) (map[string][]*basetypes.Edge, error) {
	uniq := uniqueIDs(ids)
	if len(uniq) == 0 {
		return nil, nil
	}
	out := make(map[string][]*basetypes.Edge, len(uniq))
	for _, id := range uniq {
		out[id] = nil
	}
	for start := 0; start < len(uniq); start += lookupChunkSize {
		end := start + lookupChunkSize
		if end > len(uniq) {
			end = len(uniq)
		}
		chunk := uniq[start:end]
		query := `SELECT ` + lookupEdgeCols + ` FROM edges WHERE ` + column + ` IN (` + strings.Repeat("?,", len(chunk)-1) + `?)`
		edges, err := queryEdgesRowsContext(ctx, s.readQueryer(ctx), query, stringArgs(chunk)...)
		if err != nil {
			return nil, err
		}
		for _, edge := range edges {
			if edge != nil {
				out[key(edge)] = append(out[key(edge)], edge)
			}
		}
	}
	return out, contextErr(ctx)
}

func (s *Store) queryEdgesContext(ctx context.Context, stmt *sql.Stmt, id string) ([]*basetypes.Edge, error) {
	rows, err := s.readStmt(ctx, stmt).QueryContext(ctx, id)
	if err != nil {
		return nil, backendErr("query_edges", err)
	}
	defer func() { _ = rows.Close() }()
	var out []*basetypes.Edge
	for rows.Next() {
		edge, scanErr := scanEdge(rows)
		if scanErr != nil {
			return nil, backendErr("query_edges_scan", scanErr)
		}
		out = append(out, edge)
	}
	if err := rows.Err(); err != nil {
		return nil, backendErr("query_edges_rows", err)
	}
	return out, nil
}

func uniqueIDs(ids []string) []string {
	seen := make(map[string]struct{}, len(ids))
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		if id == "" {
			continue
		}
		if _, exists := seen[id]; exists {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	return out
}

func stringArgs(values []string) []any {
	out := make([]any, len(values))
	for i, value := range values {
		out[i] = value
	}
	return out
}

func placeholders(count int) string {
	if count == 0 {
		return ""
	}
	out := "?"
	for i := 1; i < count; i++ {
		out += ",?"
	}
	return out
}

func contextErr(ctx context.Context) error {
	if ctx == nil {
		return graph_store.ErrNilContext
	}
	return ctx.Err()
}

func backendErr(op string, err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) || errors.Is(err, graph_store.ErrNilContext) || errors.Is(err, graph_store.ErrBackendUnavailable) {
		return err
	}
	return graph_store.WrapBackendError("sqlite", op, err)
}
