package graph_sqlite

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

const (
	archiveCleanupBatch = 512
	archiveBusyTimeout  = "_pragma=busy_timeout(5000)"
)

// PathArchiveLimits defines the global result budget for one index file.
type PathArchiveLimits struct {
	MaxPaths        int64
	MaxPayloadBytes int64
	Retention       time.Duration
}

// DefaultPathArchiveLimits provides bounded storage for selected path bodies.
func DefaultPathArchiveLimits() PathArchiveLimits {
	return PathArchiveLimits{MaxPaths: 32768, MaxPayloadBytes: 32 << 20, Retention: 15 * time.Minute}
}

// PathArchive addresses the original published index file. Connections are operation-scoped.
// The publisher coordinates index replacement with archive operations.
type PathArchive struct {
	filePath          string
	readDSN, writeDSN string
	limits            PathArchiveLimits
	now               func() time.Time
}

// NewPathArchive addresses an existing SQLite file without opening a graph writer or creating a file.
func NewPathArchive(path string, limits PathArchiveLimits) (*PathArchive, error) {
	if path == "" || path == ":memory:" || limits.MaxPaths <= 0 || limits.MaxPayloadBytes <= 0 || limits.Retention < time.Second {
		return nil, graph_store.ErrArchiveInput
	}
	path, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	return &PathArchive{
		filePath: path, readDSN: indexFileURI(path, "mode=ro&"+archiveBusyTimeout),
		writeDSN: indexFileURI(path, "mode=rw&_txlock=immediate&"+archiveBusyTimeout), limits: limits, now: time.Now,
	}, nil
}

// indexFileURI preserves special path characters and SQLite's explicit file mode.
func indexFileURI(absolutePath, options string) string {
	slashPath := filepath.ToSlash(absolutePath)
	if slashPath[0] != '/' {
		slashPath = "/" + slashPath
	}
	u := url.URL{Scheme: "file", Path: slashPath, RawQuery: options}
	return u.String()
}

// Publish saves a batch under the current graph revision. Equal compares complete
// domain identities when serializers produce different bytes for the same path.
func (a *PathArchive) Publish(ctx context.Context, scope graph_store.PathArchiveScope, paths []graph_store.ArchivedPath, equal func([]byte, []byte) (bool, error)) error {
	return a.publish(ctx, "", scope, paths, equal)
}

// PublishRetained commits path contents and the owning task's dependencies together.
func (a *PathArchive) PublishRetained(ctx context.Context, owner string, scope graph_store.PathArchiveScope, paths []graph_store.ArchivedPath, equal func([]byte, []byte) (bool, error)) error {
	if strings.TrimSpace(owner) == "" {
		return graph_store.ErrArchiveInput
	}
	return a.publish(ctx, owner, scope, paths, equal)
}

func (a *PathArchive) publish(ctx context.Context, owner string, scope graph_store.PathArchiveScope, paths []graph_store.ArchivedPath, equal func([]byte, []byte) (bool, error)) error {
	if err := contextErr(ctx); err != nil {
		return err
	}
	if !scope.Valid() || equal == nil {
		return graph_store.ErrArchiveInput
	}
	if len(paths) == 0 {
		return nil
	}
	for _, path := range paths {
		if _, err := basetypes.ParseNativeID(path.ID); err != nil || len(path.Data) == 0 {
			return graph_store.ErrArchiveInput
		}
		if int64(len(path.Data)) > a.limits.MaxPayloadBytes {
			return graph_store.ErrArchiveCapacity
		}
	}
	return a.withWrite(ctx, func(tx *sql.Tx, now time.Time) error {
		actual, err := readDurableSnapshot(ctx, tx)
		if err != nil {
			return err
		}
		if actual != scope.Graph {
			return graph_store.ErrArchiveRevision
		}
		if _, err := cleanExpiredPaths(ctx, tx, now.Unix()); err != nil {
			return err
		}
		var entries, payloadBytes int64
		if err := tx.QueryRowContext(ctx, "SELECT entries, payload_bytes FROM graph_path_usage WHERE id=1").Scan(&entries, &payloadBytes); err != nil {
			return err
		}
		expires := now.Add(a.limits.Retention).Unix()
		for _, path := range paths {
			added, err := putArchivedPath(ctx, tx, archivePut{Scope: scope, Path: path, Now: now.Unix(), Expires: expires, Equal: equal})
			if err != nil {
				return err
			}
			if added {
				if entries >= a.limits.MaxPaths || int64(len(path.Data)) > a.limits.MaxPayloadBytes-payloadBytes {
					return graph_store.ErrArchiveCapacity
				}
				entries++
				payloadBytes += int64(len(path.Data))
			}
			if owner != "" {
				if _, err := tx.ExecContext(ctx, `INSERT INTO graph_path_holds(snapshot_id,path_id,owner_id)
					VALUES(?,?,?) ON CONFLICT(snapshot_id,path_id,owner_id) DO NOTHING`, scope.SnapshotID, path.ID, owner); err != nil {
					return err
				}
			}
		}
		return nil
	})
}

// withWrite performs a bounded archive-only transaction without changing the graph generation.
func (a *PathArchive) withWrite(ctx context.Context, mutate func(*sql.Tx, time.Time) error) error {
	return WithIndexFileGuard(ctx, a.filePath, func() error {
		return a.writeLocked(ctx, mutate)
	})
}

// writeLocked updates only archive rows while its caller holds the index file guard.
func (a *PathArchive) writeLocked(ctx context.Context, mutate func(*sql.Tx, time.Time) error) (err error) {
	db, err := sql.Open("sqlite", a.writeDSN)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, db.Close()) }()
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := mutate(tx, a.now()); err != nil {
		return err
	}
	return tx.Commit()
}

type archivePut struct {
	Scope        graph_store.PathArchiveScope
	Path         graph_store.ArchivedPath
	Now, Expires int64
	Equal        func([]byte, []byte) (bool, error)
}

// putArchivedPath inserts one path or preserves an existing verified copy.
func putArchivedPath(ctx context.Context, tx *sql.Tx, input archivePut) (bool, error) {
	insert, err := tx.ExecContext(ctx, `INSERT INTO graph_paths(snapshot_id,source_instance_id,graph_generation,path_id,path_data,created_at,expires_at)
		VALUES(?,?,?,?,?,?,?) ON CONFLICT(snapshot_id,path_id) DO NOTHING`,
		input.Scope.SnapshotID, input.Scope.Graph.InstanceID, input.Scope.Graph.Generation, input.Path.ID, input.Path.Data, input.Now, input.Expires)
	if err != nil {
		return false, err
	}
	count, err := insert.RowsAffected()
	if err != nil || count == 1 {
		return count == 1, err
	}
	var existing []byte
	var instance, generation string
	err = tx.QueryRowContext(ctx, "SELECT source_instance_id, graph_generation, path_data FROM graph_paths WHERE snapshot_id=? AND path_id=?", input.Scope.SnapshotID, input.Path.ID).Scan(&instance, &generation, &existing)
	if err != nil {
		return false, err
	}
	if instance != input.Scope.Graph.InstanceID || generation != input.Scope.Graph.Generation {
		return false, graph_store.ErrArchiveRevision
	}
	if !bytes.Equal(existing, input.Path.Data) {
		equal, err := input.Equal(existing, input.Path.Data)
		if err != nil {
			return false, err
		}
		if !equal {
			return false, fmt.Errorf("%w: %s", graph_store.ErrArchiveCollision, input.Path.ID)
		}
	}
	_, err = tx.ExecContext(ctx, "UPDATE graph_paths SET expires_at=max(expires_at,?) WHERE snapshot_id=? AND path_id=?",
		input.Expires, input.Scope.SnapshotID, input.Path.ID)
	return false, err
}

// Prune removes one batch of expired records from the expected index instance.
func (a *PathArchive) Prune(ctx context.Context, instanceID string) (int64, error) {
	if err := contextErr(ctx); err != nil {
		return 0, err
	}
	if instanceID == "" {
		return 0, graph_store.ErrArchiveInput
	}
	var removed int64
	err := a.withWrite(ctx, func(tx *sql.Tx, now time.Time) error {
		actual, err := readDurableSnapshot(ctx, tx)
		if err != nil {
			return err
		}
		if actual.InstanceID != instanceID {
			return graph_store.ErrArchiveRevision
		}
		removed, err = cleanExpiredPaths(ctx, tx, now.Unix())
		return err
	})
	if err != nil {
		return 0, err
	}
	return removed, nil
}

// cleanExpiredPaths deletes at most one bounded batch of expired records.
func cleanExpiredPaths(ctx context.Context, tx *sql.Tx, now int64) (int64, error) {
	result, err := tx.ExecContext(ctx, `DELETE FROM graph_paths WHERE (snapshot_id,path_id) IN
		(SELECT p.snapshot_id,p.path_id FROM graph_paths p WHERE p.expires_at<=? AND NOT `+hasPathHold+
		` ORDER BY p.expires_at LIMIT ?)`, now, archiveCleanupBatch)
	if err != nil {
		return 0, err
	}
	return result.RowsAffected()
}

// Read reads paths in input order from their original snapshot, including after a later graph generation.
func (a *PathArchive) Read(ctx context.Context, scope graph_store.PathArchiveScope, ids []string) (results []graph_store.ArchivedPathLookup, err error) {
	if err := contextErr(ctx); err != nil {
		return nil, err
	}
	if !scope.Valid() {
		return nil, graph_store.ErrArchiveInput
	}
	results = make([]graph_store.ArchivedPathLookup, len(ids))
	positions := make(map[string][]int, len(ids))
	unique := make([]string, 0, len(ids))
	for i, id := range ids {
		results[i].ID = id
		if _, err := basetypes.ParseNativeID(id); err != nil {
			results[i].Err = graph_store.ErrArchiveInput
			continue
		}
		if _, known := positions[id]; !known {
			unique = append(unique, id)
		}
		positions[id] = append(positions[id], i)
		results[i].Err = graph_store.ErrArchivedPathMissing
	}
	if len(unique) == 0 {
		return results, nil
	}
	db, err := sql.Open("sqlite", a.readDSN)
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, db.Close()) }()
	tx, err := db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	actual, err := readDurableSnapshot(ctx, tx)
	if err != nil {
		return nil, err
	}
	if actual.InstanceID != scope.Graph.InstanceID {
		var migrated bool
		err := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM graph_paths WHERE source_instance_id=?)", scope.Graph.InstanceID).Scan(&migrated)
		if err != nil {
			return nil, err
		}
		if !migrated {
			return nil, graph_store.ErrArchiveRevision
		}
	}
	now := a.now().Unix()
	const queryBatch = 250
	for chunk := range slices.Chunk(unique, queryBatch) {
		values, err := archivedPathBatch(ctx, tx, scope, now, chunk)
		if err != nil {
			return nil, err
		}
		for _, path := range values {
			for _, index := range positions[path.ID] {
				results[index] = graph_store.ArchivedPathLookup{ArchivedPath: path}
			}
		}
	}
	return results, nil
}

// archivedPathBatch returns present and unexpired paths from one read snapshot.
func archivedPathBatch(ctx context.Context, tx *sql.Tx, scope graph_store.PathArchiveScope, now int64, ids []string) ([]graph_store.ArchivedPath, error) {
	args := make([]any, 0, 4+len(ids))
	args = append(args, scope.SnapshotID, scope.Graph.InstanceID, scope.Graph.Generation, now)
	for _, id := range ids {
		args = append(args, id)
	}
	rows, err := tx.QueryContext(ctx, "SELECT p.path_id,p.path_data FROM graph_paths p WHERE p.snapshot_id=? AND p.source_instance_id=? AND p.graph_generation=? AND (p.expires_at>? OR "+hasPathHold+") AND p.path_id IN ("+
		strings.Repeat("?,", len(ids)-1)+"?)", args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]graph_store.ArchivedPath, 0, len(ids))
	for rows.Next() {
		var path graph_store.ArchivedPath
		if err := rows.Scan(&path.ID, &path.Data); err != nil {
			return nil, err
		}
		out = append(out, path)
	}
	return out, rows.Err()
}
