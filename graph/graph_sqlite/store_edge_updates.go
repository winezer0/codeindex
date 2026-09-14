// Package graph_sqlite implements a persistent version of the graph.Store interface backed by SQLite.
// It uses the pure-Go modernc.org/sqlite driver with zero CGO dependency, and shares
// the same conformance test suite as the in-memory store (see internal/graph/storetest).
//
// Hot-path queries are precompiled into prepared statements at Open and released together at Close.
// All write operations are serialized through a single Go-level mutex: SQLite internally serializes writes,
// and the extra lock avoids massive SQLITE_BUSY contention during concurrent multi-writer consistency tests;
// read operations under WAL mode can still execute concurrently without being blocked by the write lock.
//
// Node Meta dictionaries are uniformly serialized to JSON for storage (see meta_json.go);
// empty/nil metadata is stored as NULL, so the empty-metadata case incurs no extra row storage overhead.
//
// EdgeIdentityRevisions is maintained by an in-memory atomic counter: it aligns with the in-memory store's
// monotonic change marker and is used to detect changes in graph provenance information;
// the counter does not need to survive process restarts (the in-memory version resets on each New),
// so it is defined as valid only for the lifetime of the process.
package graph_sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
	_ "modernc.org/sqlite"
)

// Store is the SQLite-backed persistent graph store implementation, fully implementing graph_store.Store.

// returns whether a change was made.
func (s *Store) setEdgeProvenanceContext(ctx context.Context, e *basetypes.Edge, newOrigin string) (bool, error) {
	if e == nil {
		return false, contextErr(ctx)
	}
	if err := contextErr(ctx); err != nil {
		return false, err
	}
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	// Look up the stored origin -- the caller-supplied *Edge may be a
	// detached copy whose Origin already matches newOrigin even though
	// the row still has the old value.
	var storedOrigin string
	key := basetypes.EdgeKeyOf(e)
	row := s.stmtSelectEdgeOrigin.QueryRowContext(ctx, e.From, e.To, string(e.Kind), e.SourceFile, e.Line, e.SourceCol, key.ArgCount, key.Alias, key.RelationIdentity)
	if err := row.Scan(&storedOrigin); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return false, nil
		}
		return false, err
	}
	if storedOrigin == newOrigin {
		return false, nil
	}
	if _, err := s.stmtUpdateEdgeOrigin.ExecContext(ctx, newOrigin, e.From, e.To, string(e.Kind), e.SourceFile, e.Line, e.SourceCol, key.ArgCount, key.Alias, key.RelationIdentity); err != nil {
		return false, err
	}
	// Reflect the change on the caller's struct, mirroring the
	// in-memory store which mutates the in-graph *Edge in place.
	e.Origin = newOrigin
	s.edgeIdentityRevs.Add(1)
	return true, contextErr(ctx)
}

// PersistEdgeAttributes persists all stored non-key edge attributes. It updates the full row
// matched by the edge's complete logical key and ignores missing rows.
func (s *Store) persistEdgeAttributesContext(ctx context.Context, e *basetypes.Edge) error {
	if e == nil {
		return contextErr(ctx)
	}
	if err := contextErr(ctx); err != nil {
		return err
	}
	metaBlob, err := encodeMeta(e.Meta)
	if err != nil {
		return err
	}
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	var storedVias string
	key := basetypes.EdgeKeyOf(e)
	if err := s.db.QueryRowContext(ctx,
		`SELECT vias FROM edges WHERE from_id = ? AND to_id = ? AND kind = ? AND file_path = ? AND line = ? AND source_col = ? AND arg_count = ? AND alias = ? AND relation_identity = ?`,
		e.From, e.To, string(e.Kind), e.SourceFile, e.Line, e.SourceCol, key.ArgCount, key.Alias, key.RelationIdentity,
	).Scan(&storedVias); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		return err
	}
	stored, err := decodeVias(storedVias)
	if err != nil {
		return err
	}
	e.Vias = basetypes.MergeVias(stored, e.Vias)
	viasBlob, err := encodeVias(e.Vias)
	if err != nil {
		return err
	}
	var crossRepo int64
	if e.CrossRepo {
		crossRepo = 1
	}
	if _, err := s.stmtUpdateEdgeAttrs.ExecContext(ctx,
		e.TargetModuleClass, e.ResolutionState, e.TargetRelation, e.ResolutionEvidence, e.CallBoundaryKind,
		e.Origin, crossRepo, viasBlob, metaBlob,
		e.From, e.To, string(e.Kind), e.SourceFile, e.Line, e.SourceCol, key.ArgCount, key.Alias, key.RelationIdentity,
	); err != nil {
		return err
	}
	return contextErr(ctx)
}
func (s *Store) reindexEdgeByKeyContext(ctx context.Context, oldKey basetypes.EdgeKey, e *basetypes.Edge) error {
	if e == nil || oldKey == basetypes.EdgeKeyOf(e) {
		return contextErr(ctx)
	}
	if err := contextErr(ctx); err != nil {
		return err
	}
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	if _, err := s.stmtDeleteEdgeByKey.ExecContext(ctx, oldKey.From, oldKey.To, string(oldKey.Kind), oldKey.FilePath, oldKey.Line, oldKey.SourceCol, oldKey.ArgCount, oldKey.Alias, oldKey.RelationIdentity); err != nil {
		return err
	}
	if err := s.insertEdgeLocked(ctx, s.stmtInsertEdge, s.db, e); err != nil {
		return err
	}
	return contextErr(ctx)
}

// reindexChunkSize bounds the number of edge re-binds per BEGIN/COMMIT.
// Same shape as the bbolt sibling: large enough to amortise the
// per-tx overhead (BEGIN+COMMIT plus WAL fsync) but small enough that
// the WAL doesn't balloon and a crash mid-batch only loses ≤chunk
// mutations.
const reindexChunkSize = 5000

// ReindexEdges rebuilds multiple edges in one transaction.
func (s *Store) reindexEdgesContext(ctx context.Context, batch []graph_store.EdgeReindex) error {
	if len(batch) == 0 {
		return contextErr(ctx)
	}
	if err := contextErr(ctx); err != nil {
		restoreEdgeIdentities(batch)
		return err
	}
	for _, r := range batch {
		if r.Edge != nil && r.OldKey == nil {
			restoreEdgeIdentities(batch)
			return fmt.Errorf("edge reindex for %q is missing old key", r.Edge.From)
		}
	}
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		restoreEdgeIdentities(batch)
		return err
	}
	defer tx.Rollback()
	delStmt := tx.Stmt(s.stmtDeleteEdgeByKey)
	insStmt := tx.Stmt(s.stmtInsertEdge)
	for _, r := range batch {
		if r.Edge == nil || r.OldKey == nil {
			continue
		}
		oldKey := *r.OldKey
		if oldKey == basetypes.EdgeKeyOf(r.Edge) {
			continue
		}
		if _, err := delStmt.ExecContext(ctx, oldKey.From, oldKey.To, string(oldKey.Kind), oldKey.FilePath, oldKey.Line, oldKey.SourceCol, oldKey.ArgCount, oldKey.Alias, oldKey.RelationIdentity); err != nil {
			restoreEdgeIdentities(batch)
			return err
		}
	}
	for _, r := range batch {
		if r.Edge == nil || r.OldKey == nil {
			continue
		}
		oldKey := *r.OldKey
		if oldKey == basetypes.EdgeKeyOf(r.Edge) {
			continue
		}
		if err := s.insertEdgeLocked(ctx, insStmt, tx, r.Edge); err != nil {
			restoreEdgeIdentities(batch)
			return err
		}
	}
	if err := tx.Commit(); err != nil {
		restoreEdgeIdentities(batch)
		return err
	}
	return nil
}
func restoreEdgeIdentities(batch []graph_store.EdgeReindex) {
	for _, r := range batch {
		if r.Edge == nil || r.OldKey == nil {
			continue
		}
		old := *r.OldKey
		r.Edge.From = old.From
		r.Edge.To = old.To
		r.Edge.Kind = old.Kind
		r.Edge.SourceFile = old.FilePath
		r.Edge.Line = old.Line
		r.Edge.SourceCol = old.SourceCol
	}
}

// SetEdgeProvenanceBatch updates provenance for multiple edges in bulk, executing in chunked
// transactions, counting the total number of edges that actually changed and incrementing the
// global change counter.
func (s *Store) setEdgeProvenanceBatchContext(ctx context.Context, batch []graph_store.EdgeProvenanceUpdate) (int, error) {
	if len(batch) == 0 {
		return 0, contextErr(ctx)
	}
	if err := contextErr(ctx); err != nil {
		return 0, err
	}
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	totalChanged := 0
	for i := 0; i < len(batch); i += reindexChunkSize {
		end := minInt(i+reindexChunkSize, len(batch))
		chunk := batch[i:end]
		tx, err := s.db.BeginTx(ctx, nil)
		if err != nil {
			return totalChanged, err
		}
		selStmt := tx.Stmt(s.stmtSelectEdgeOrigin)
		updStmt := tx.Stmt(s.stmtUpdateEdgeOrigin)
		chunkChanged := 0
		for _, u := range chunk {
			if u.Edge == nil {
				continue
			}
			var storedOrigin string
			key := basetypes.EdgeKeyOf(u.Edge)
			row := selStmt.QueryRowContext(ctx, u.Edge.From, u.Edge.To, string(u.Edge.Kind), u.Edge.SourceFile, u.Edge.Line, u.Edge.SourceCol, key.ArgCount, key.Alias, key.RelationIdentity)
			if err := row.Scan(&storedOrigin); err != nil {
				if errors.Is(err, sql.ErrNoRows) {
					continue
				}
				_ = tx.Rollback()
				return totalChanged, err
			}
			if storedOrigin == u.NewOrigin {
				continue
			}
			if _, err := updStmt.ExecContext(ctx, u.NewOrigin, u.Edge.From, u.Edge.To, string(u.Edge.Kind), u.Edge.SourceFile, u.Edge.Line, u.Edge.SourceCol, key.ArgCount, key.Alias, key.RelationIdentity); err != nil {
				_ = tx.Rollback()
				return totalChanged, err
			}
			u.Edge.Origin = u.NewOrigin
			chunkChanged++
		}
		if err := tx.Commit(); err != nil {
			return totalChanged, err
		}
		if chunkChanged > 0 {
			s.edgeIdentityRevs.Add(int64(chunkChanged))
		}
		totalChanged += chunkChanged
	}
	return totalChanged, contextErr(ctx)
}
func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// RemoveEdge deletes all edges matching the given from, to, and kind; returns whether any
// rows were deleted.
func (s *Store) removeEdgeContext(ctx context.Context, from, to string, kind basetypes.EdgeKind) (bool, error) {
	if err := contextErr(ctx); err != nil {
		return false, err
	}
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	res, err := s.stmtRemoveEdge.ExecContext(ctx, from, to, string(kind))
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, err
	}
	return n > 0, contextErr(ctx)
}
func (s *Store) removeEdgesByKeyContext(ctx context.Context, keys []basetypes.EdgeKey) (int, error) {
	if err := contextErr(ctx); err != nil {
		return 0, err
	}
	if len(keys) == 0 {
		return 0, nil
	}
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	seen := make(map[basetypes.EdgeKey]struct{}, len(keys))
	removed := 0
	for _, key := range keys {
		if _, exists := seen[key]; exists {
			continue
		}
		seen[key] = struct{}{}
		result, err := tx.ExecContext(ctx, `DELETE FROM edges WHERE from_id = ? AND to_id = ? AND kind = ? AND file_path = ? AND line = ? AND source_col = ? AND arg_count = ? AND alias = ? AND relation_identity = ?`, key.From, key.To, string(key.Kind), key.FilePath, key.Line, key.SourceCol, key.ArgCount, key.Alias, key.RelationIdentity)
		if err != nil {
			return 0, err
		}
		count, err := result.RowsAffected()
		if err != nil {
			return 0, err
		}
		removed += int(count)
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return removed, contextErr(ctx)
}
