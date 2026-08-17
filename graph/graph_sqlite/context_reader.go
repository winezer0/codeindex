package graph_sqlite

import (
	"context"
	"database/sql"
	"errors"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

var _ graph_store.ContextReader = (*Store)(nil)

// GetNodeContext reads one node with a context-aware SQLite query.
func (s *Store) GetNodeContext(ctx context.Context, id string) (*basetypes.Node, error) {
	if err := contextErr(ctx); err != nil {
		return nil, err
	}
	node, err := scanNode(s.stmtGetNode.QueryRowContext(ctx, id))
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, err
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
	out := make(map[string][]*basetypes.Edge, len(ids))
	for _, id := range ids {
		edges, err := s.GetOutEdgesContext(ctx, id)
		if err != nil {
			return nil, err
		}
		out[id] = edges
	}
	return out, nil
}

func (s *Store) GetInEdgesByNodeIDsContext(ctx context.Context, ids []string) (map[string][]*basetypes.Edge, error) {
	if err := contextErr(ctx); err != nil {
		return nil, err
	}
	out := make(map[string][]*basetypes.Edge, len(ids))
	for _, id := range ids {
		edges, err := s.GetInEdgesContext(ctx, id)
		if err != nil {
			return nil, err
		}
		out[id] = edges
	}
	return out, nil
}

func (s *Store) queryNodesContext(ctx context.Context, ids []string) ([]*basetypes.Node, error) {
	args := stringArgs(ids)
	query := `SELECT ` + lookupNodeCols + ` FROM nodes WHERE id IN (` + placeholders(len(args)) + `)`
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []*basetypes.Node
	for rows.Next() {
		node, scanErr := scanNode(rows)
		if scanErr != nil {
			return nil, scanErr
		}
		out = append(out, node)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

func (s *Store) queryEdgesContext(ctx context.Context, stmt *sql.Stmt, id string) ([]*basetypes.Edge, error) {
	rows, err := stmt.QueryContext(ctx, id)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []*basetypes.Edge
	for rows.Next() {
		edge, scanErr := scanEdge(rows)
		if scanErr != nil {
			return nil, scanErr
		}
		out = append(out, edge)
	}
	if err := rows.Err(); err != nil {
		return nil, err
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
		return nil
	}
	return ctx.Err()
}
