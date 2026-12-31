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

// insertNodeLocked encodes a node and upserts its scoped diagnostic reference.
// The caller must hold the write lock and keep the writer's transaction open.
func (s *Store) insertNodeLocked(ctx context.Context, writer *nodeWriteStatements, n *basetypes.Node) error {
	basetypes.NormalizeNodeLocation(n)
	if err := graph_store.NormalizePersistedAccessScopes(n); err != nil {
		return err
	}
	sig, vis, doc, blobMeta := extractPromotedMeta(n.Meta)
	metaBlob, diagnosticDigest, err := writer.encodeMeta(ctx, n.ScopeID, n.ID, blobMeta)
	if err != nil {
		return err
	}
	var argCount any
	if n.ArgCount != nil {
		argCount = n.ArgCount.String()
	}
	boundaryBlob, err := encodeAccessScopes(n.AccessScopes)
	if err != nil {
		return err
	}
	native := graph_store.IsScopedNativeNode(n)
	result, err := writer.node.ExecContext(ctx,
		n.ID, string(n.Kind), n.Name, n.QualName, n.FilePath,
		n.StartLine, n.StartCol, n.EndLine, n.EndCol, n.Language,
		n.ModuleClass, n.ResolutionState, n.DeclarationOrigin, n.CallBoundaryKind,
		n.RepoPrefix, n.PkgName, n.UnitID, n.UnitKind, n.WorkspaceID, n.ProjectID, n.ScopeID, n.TypeName, n.Ecosys, n.Version, n.SystemLayer, argCount,
		sig, vis, doc, metaBlob, boundaryBlob, string(n.AccessScopeState), diagnosticDigest, native,
	)
	if err != nil || !native {
		return err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected != 1 {
		return fmt.Errorf("%w: %q", graph_store.ErrNativeNodeCollision, n.ID)
	}
	return nil
}

// insertNodesLocked shares bounded diagnostic bindings within one transaction batch.
func (s *Store) insertNodesLocked(ctx context.Context, tx *sql.Tx, stmt *sql.Stmt, nodes []*basetypes.Node) (err error) {
	if len(nodes) == 0 {
		return nil
	}
	writer, err := prepareNodeWriteStatements(ctx, tx, stmt)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, writer.Close()) }()
	for _, node := range nodes {
		if node == nil || node.ID == "" {
			continue
		}
		if err := s.insertNodeLocked(ctx, writer, node); err != nil {
			return err
		}
	}
	return nil
}

// AddEdge inserts a single edge, idempotent on the logical key (from,to,kind,file_path,line) —
// repeated calls do not create duplicate rows. Transient edges to proxy nodes are skipped;
// duplicate Vias are resolved by the same deterministic policy used by the in-memory graph.
func (s *Store) addEdgeContext(ctx context.Context, e *basetypes.Edge) error {
	if e == nil {
		return contextErr(ctx)
	}
	if err := contextErr(ctx); err != nil {
		return err
	}
	e.NormalizeEdge()
	basetypes.NormalizeEdgeLocation(e)
	return s.writeGraph(ctx, func(tx *sql.Tx) (bool, error) {
		return true, s.insertEdgeLocked(ctx, tx.StmtContext(ctx, s.stmtInsertEdge), tx, e)
	})
}

type edgeQueryer interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

// insertEdgeLocked is the low-level edge-insert logic. It merges the incoming
// Vias with the row already stored under the write transaction before encoding
// the canonical sorted JSON array.
func (s *Store) insertEdgeLocked(ctx context.Context, stmt *sql.Stmt, queryer edgeQueryer, e *basetypes.Edge) error {
	e.NormalizeEdge()
	basetypes.NormalizeEdgeLocation(e)
	var crossRepo int64
	if e.CrossRepo {
		crossRepo = 1
	}
	var argCount any
	if e.ArgCount != nil {
		argCount = e.ArgCount.String()
	} else {
		argCount = ""
	}
	var storedVias string
	var storedMeta []byte
	key := basetypes.EdgeKeyOf(e)
	var err error
	var hash uint64
	membership := false
	if tx, ok := queryer.(*sql.Tx); ok && tx == s.shadowTx && len(s.shadowEdges.bits) != 0 {
		membership = true
		hash = s.shadowEdges.hash(key)
	}
	if !membership || s.shadowEdges.maybe(hash) {
		err = queryer.QueryRowContext(ctx,
			`SELECT vias, meta FROM edges WHERE from_id = ? AND to_id = ? AND kind = ? AND file_path = ? AND line = ? AND source_col = ? AND arg_count = ? AND alias = ? AND relation_identity = ?`,
			e.From, e.To, string(e.Kind), e.SourceFile, e.Line, e.SourceCol, key.ArgCount, key.Alias, key.RelationIdentity,
		).Scan(&storedVias, &storedMeta)
		if errors.Is(err, sql.ErrNoRows) {
			err = nil
		} else if err != nil {
			return err
		}
	} else if err = contextErr(ctx); err != nil {
		return err
	}
	if storedVias != "" {
		oldVias, decodeErr := decodeVias(storedVias)
		if decodeErr != nil {
			return decodeErr
		}
		e.Vias = basetypes.MergeVias(oldVias, e.Vias)
	} else {
		e.Vias = basetypes.NormalizeVias(e.Vias)
	}
	if len(storedMeta) != 0 {
		oldMeta, decodeErr := decodeMeta(storedMeta)
		if decodeErr != nil {
			return decodeErr
		}
		basetypes.MergeDuplicateEdge(e, &basetypes.Edge{Meta: oldMeta})
	}
	metaBlob, err := encodeMeta(e.Meta)
	if err != nil {
		return err
	}
	targetBlob, err := encodeUnresolvedTarget(e)
	if err != nil {
		return err
	}
	viasBlob, err := encodeVias(e.Vias)
	if err != nil {
		return err
	}
	err = stmt.QueryRowContext(ctx,
		e.From, e.To, string(e.Kind),
		e.TargetModuleClass, e.ResolutionState, e.TargetRelation, e.ResolutionEvidence, e.CallBoundaryKind,
		e.SourceFile, e.Line, e.SourceCol,
		e.Origin,
		crossRepo, viasBlob, e.Alias, argCount, metaBlob, targetBlob, key.RelationIdentity,
	).Scan(&storedVias)
	if err == nil {
		e.Vias, err = decodeVias(storedVias)
	}
	if err == nil && membership {
		storedKey := basetypes.EdgeKey{From: e.From, To: e.To, Kind: e.Kind, FilePath: e.SourceFile, Line: e.Line, SourceCol: e.SourceCol, ArgCount: key.ArgCount, Alias: e.Alias, RelationIdentity: key.RelationIdentity}
		s.shadowEdges.add(s.shadowEdges.hash(storedKey))
	}
	return err
}

// AddBatch transactionally inserts nodes and edges in bulk, yielding 10–100× index-write
// performance over per-row commits. A single transaction batches all inserts, filters out
// proxy nodes / transient proxy edges, and commits once at the end.
func (s *Store) addBatchContext(ctx context.Context, nodes []*basetypes.Node, edges []*basetypes.Edge) error {
	if len(nodes) == 0 && len(edges) == 0 {
		return contextErr(ctx)
	}
	if err := contextErr(ctx); err != nil {
		return err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	commit := false
	defer func() {
		if !commit {
			_ = tx.Rollback()
		}
	}()
	scoped, err := s.registerNodeScopesTxContext(ctx, tx, nodes)
	if err != nil {
		return err
	}
	insertNode := tx.Stmt(s.stmtInsertNode)
	defer func() { _ = insertNode.Close() }()
	insertEdge := tx.Stmt(s.stmtInsertEdge)
	defer func() { _ = insertEdge.Close() }()
	if err := s.insertNodesLocked(ctx, tx, insertNode, nodes); err != nil {
		return err
	}
	for _, e := range edges {
		if e == nil {
			continue
		}
		if err := s.insertEdgeLocked(ctx, insertEdge, tx, e); err != nil {
			return err
		}
	}
	if err := commitGraphWrite(ctx, tx, true); err != nil {
		return err
	}
	commit = true
	if scoped {
		s.scopedMode.Store(true)
	} else if persistedBatchHasFacts(nodes, edges) {
		s.unscopedMode.Store(true)
	}
	return contextErr(ctx)
}

// persistedBatchHasFacts reports whether a batch contains a persistent node or edge.
func persistedBatchHasFacts(nodes []*basetypes.Node, edges []*basetypes.Edge) bool {
	for _, node := range nodes {
		if node != nil && node.ID != "" {
			return true
		}
	}
	for _, edge := range edges {
		if edge != nil {
			return true
		}
	}
	return false
}

// SetEdgeProvenance updates the edge's provenance origin field and increments the change
// counter when the origin actually changes. Looks up the stored origin first to avoid a
// mistaken update based on an in-memory copy; runs the UPDATE under the write lock and
