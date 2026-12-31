package graph_sqlite

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/winezer0/codeindex/graph/graph_store"
)

const readDurableSnapshotSQL = "SELECT index_instance_id, graph_generation FROM codeindex_meta WHERE id=1"

// DurableSnapshotContext reads the committed graph identity within the current read transaction, if any.
func (s *Store) DurableSnapshotContext(ctx context.Context) (graph_store.DurableSnapshot, error) {
	if err := contextErr(ctx); err != nil {
		return graph_store.DurableSnapshot{}, err
	}
	return readDurableSnapshot(ctx, s.readQueryer(ctx))
}

// DurableSnapshotContext reads the revision visible to the pinned graph reader.
func (r *readSessionReader) DurableSnapshotContext(ctx context.Context) (graph_store.DurableSnapshot, error) {
	ctx, err := r.bind(ctx)
	if err != nil {
		return graph_store.DurableSnapshot{}, err
	}
	return r.store.DurableSnapshotContext(ctx)
}

// readDurableSnapshot reads both parts of the archive identity from one SQLite snapshot.
func readDurableSnapshot(ctx context.Context, reader readQueryer) (graph_store.DurableSnapshot, error) {
	var snapshot graph_store.DurableSnapshot
	if err := reader.QueryRowContext(ctx, readDurableSnapshotSQL).Scan(&snapshot.InstanceID, &snapshot.Generation); err != nil {
		return graph_store.DurableSnapshot{}, backendErr("read_durable_snapshot", err)
	}
	return snapshot, nil
}

// commitGraphWrite publishes a fresh durable generation in the same transaction as its graph facts.
func commitGraphWrite(ctx context.Context, tx *sql.Tx, changed bool) error {
	if changed {
		result, err := tx.ExecContext(ctx, "UPDATE codeindex_meta SET graph_generation=lower(hex(randomblob(16))) WHERE id=1")
		if err != nil {
			_ = tx.Rollback()
			return err
		}
		n, err := result.RowsAffected()
		if err != nil || n != 1 {
			_ = tx.Rollback()
			if err != nil {
				return err
			}
			return fmt.Errorf("sqlite graph generation: updated %d metadata rows, want 1", n)
		}
	}
	return tx.Commit()
}

// writeGraph runs single-operation graph mutations with the same commit semantics as batches.
// Its caller holds the store write lock.
func (s *Store) writeGraph(ctx context.Context, mutate func(*sql.Tx) (bool, error)) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	changed, err := mutate(tx)
	if err != nil {
		return err
	}
	return commitGraphWrite(ctx, tx, changed)
}

var (
	_ graph_store.DurableSnapshotReader = (*Store)(nil)
	_ graph_store.DurableSnapshotReader = (*readSessionReader)(nil)
)

// graphRowsChanged reports whether a successful statement changed any graph rows.
func graphRowsChanged(result sql.Result, err error) (bool, error) {
	if err != nil {
		return false, err
	}
	rows, err := result.RowsAffected()
	return rows > 0, err
}
