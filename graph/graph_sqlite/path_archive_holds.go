package graph_sqlite

import (
	"context"
	"database/sql"
	"strings"
	"time"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

const hasPathHold = `EXISTS (SELECT 1 FROM graph_path_holds h WHERE h.snapshot_id=p.snapshot_id AND h.path_id=p.path_id)`

// RetainPaths gives an owner durable access to every selected archive entry or changes nothing.
// The same owner may safely retry the operation after a process restart.
func (a *PathArchive) RetainPaths(ctx context.Context, owner string, scope graph_store.PathArchiveScope, ids []string) error {
	if err := contextErr(ctx); err != nil {
		return err
	}
	if strings.TrimSpace(owner) == "" || !scope.Valid() || len(ids) == 0 {
		return graph_store.ErrArchiveInput
	}
	unique := make(map[string]struct{}, len(ids))
	for _, id := range ids {
		if _, err := basetypes.ParseNativeID(id); err != nil {
			return graph_store.ErrArchiveInput
		}
		unique[id] = struct{}{}
	}
	return a.withWrite(ctx, func(tx *sql.Tx, now time.Time) error {
		for id := range unique {
			retained, err := tx.ExecContext(ctx, `INSERT INTO graph_path_holds(snapshot_id,path_id,owner_id)
				SELECT p.snapshot_id,p.path_id,? FROM graph_paths p
				WHERE p.snapshot_id=? AND p.source_instance_id=? AND p.graph_generation=? AND p.path_id=?
				AND (p.expires_at>? OR `+hasPathHold+`)
				ON CONFLICT(snapshot_id,path_id,owner_id) DO UPDATE SET owner_id=excluded.owner_id`,
				owner, scope.SnapshotID, scope.Graph.InstanceID, scope.Graph.Generation, id, now.Unix())
			if err != nil {
				return err
			}
			count, err := retained.RowsAffected()
			if err != nil {
				return err
			}
			if count != 1 {
				return graph_store.ErrArchivedPathMissing
			}
		}
		return nil
	})
}

// ReleasePathHolds removes an owner's dependencies and starts ordinary retention for its paths.
func (a *PathArchive) ReleasePathHolds(ctx context.Context, owner string) error {
	if err := contextErr(ctx); err != nil {
		return err
	}
	if strings.TrimSpace(owner) == "" {
		return graph_store.ErrArchiveInput
	}
	return a.withWrite(ctx, func(tx *sql.Tx, now time.Time) error {
		if _, err := tx.ExecContext(ctx, `UPDATE graph_paths SET expires_at=max(expires_at,?)
			WHERE (snapshot_id,path_id) IN (SELECT snapshot_id,path_id FROM graph_path_holds WHERE owner_id=?)`,
			now.Add(a.limits.Retention).Unix(), owner); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, "DELETE FROM graph_path_holds WHERE owner_id=?", owner)
		return err
	})
}
