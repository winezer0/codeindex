package graph_sqlite

import (
	"context"
	"database/sql"
	"slices"

	"github.com/winezer0/codeindex/graph/graph_store"
)

var (
	_ graph_store.NodeOrdinalReader = (*Store)(nil)
	_ graph_store.NodeOrdinalReader = (*readSessionReader)(nil)
)

// finishShadowNodeOrdinals discards any retained ordinals whose nodes were removed.
func finishShadowNodeOrdinals(ctx context.Context, tx *sql.Tx) error {
	updated, err := tx.ExecContext(ctx, `UPDATE codeindex_meta SET retain_node_ordinals=0 WHERE id=1 AND retain_node_ordinals=1`)
	if err != nil {
		return err
	}
	count, err := updated.RowsAffected()
	if err != nil || count == 0 {
		return err
	}
	_, err = tx.ExecContext(ctx, `DELETE FROM node_ordinals
		WHERE NOT EXISTS (SELECT 1 FROM nodes WHERE nodes.id=node_ordinals.node_id)`)
	return err
}

// NodeOrdinalsContext looks up node ordinals in one read transaction.
func (s *Store) NodeOrdinalsContext(ctx context.Context, ids []string) (scope graph_store.NodeOrdinalScope, result []int64, err error) {
	err = s.WithContextReadSession(ctx, func(reader graph_store.ContextReader) error {
		scope, result, err = reader.(*readSessionReader).NodeOrdinalsContext(ctx, ids)
		return err
	})
	if err != nil {
		return graph_store.NodeOrdinalScope{}, nil, err
	}
	return
}

// NodeIDsByOrdinalContext looks up canonical IDs in one read transaction.
func (s *Store) NodeIDsByOrdinalContext(ctx context.Context, ordinals []int64) (scope graph_store.NodeOrdinalScope, result []string, err error) {
	err = s.WithContextReadSession(ctx, func(reader graph_store.ContextReader) error {
		scope, result, err = reader.(*readSessionReader).NodeIDsByOrdinalContext(ctx, ordinals)
		return err
	})
	if err != nil {
		return graph_store.NodeOrdinalScope{}, nil, err
	}
	return
}

// NodeOrdinalsContext returns ordinal values in the input order.
func (r *readSessionReader) NodeOrdinalsContext(ctx context.Context, ids []string) (graph_store.NodeOrdinalScope, []int64, error) {
	return readOrdinalRows[string, int64](ctx, r, ids, `SELECT node_id, ordinal FROM node_ordinals WHERE node_id IN `)
}

// NodeIDsByOrdinalContext returns canonical IDs in the input order.
func (r *readSessionReader) NodeIDsByOrdinalContext(ctx context.Context, ordinals []int64) (graph_store.NodeOrdinalScope, []string, error) {
	return readOrdinalRows[int64, string](ctx, r, ordinals, `SELECT ordinal, node_id FROM node_ordinals WHERE ordinal IN `)
}

// readOrdinalRows reads the namespace and all lookup rows within the frozen lease.
func readOrdinalRows[K comparable, V any](ctx context.Context, r *readSessionReader, keys []K, query string) (graph_store.NodeOrdinalScope, []V, error) {
	snapshot, err := r.SnapshotIdentityContext(ctx)
	if err != nil {
		return graph_store.NodeOrdinalScope{}, nil, err
	}
	scope := graph_store.NodeOrdinalScope{Snapshot: snapshot}
	if err := r.tx.QueryRowContext(ctx, `SELECT index_instance_id FROM codeindex_meta WHERE id=1`).Scan(&scope.Namespace); err != nil {
		return graph_store.NodeOrdinalScope{}, nil, backendErr("node_ordinal_namespace", err)
	}
	hits := make(map[K]V, len(keys))
	for chunk := range slices.Chunk(keys, lookupChunkSize) {
		if err := readOrdinalChunk(ctx, r.tx, query, chunk, hits); err != nil {
			return graph_store.NodeOrdinalScope{}, nil, backendErr("node_ordinal_lookup", err)
		}
	}
	result := make([]V, len(keys))
	for i, key := range keys {
		result[i] = hits[key]
	}
	return scope, result, contextErr(ctx)
}

// readOrdinalChunk accumulates one bounded, parameterized lookup.
func readOrdinalChunk[K comparable, V any](ctx context.Context, tx *sql.Tx, query string, keys []K, hits map[K]V) error {
	args := make([]any, len(keys))
	for i, key := range keys {
		args[i] = key
	}
	rows, err := tx.QueryContext(ctx, query+"("+inPlaceholders(len(args))+")", args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var key K
		var value V
		if err := rows.Scan(&key, &value); err != nil {
			return err
		}
		hits[key] = value
	}
	return rows.Err()
}
