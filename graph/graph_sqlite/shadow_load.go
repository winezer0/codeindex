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
	"cmp"
	"context"
	"fmt"
	"slices"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/parser/basetypes"
	_ "modernc.org/sqlite"
)

// Store is the SQLite-backed persistent graph store implementation, fully implementing graph_store.Store.

// long parameter lists.
const lookupChunkSize = 5000

const (
	shadowRepositoryCountsOperation = "shadow_metadata_count_repo_facts"
	shadowRepositoryCountsSQL       = `SELECT COUNT(*), COALESCE(SUM(
 (SELECT COUNT(*) FROM edges e WHERE e.from_id = n.id)), 0)
FROM nodes n WHERE n.workspace_id = ? AND n.repo_prefix = ?`
)

// BeginShadowLoadContext starts one full-database shadow transaction.
func (s *Store) BeginShadowLoadContext(ctx context.Context) (err error) {
	if err := contextErr(ctx); err != nil {
		return err
	}
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	defer s.rollbackPrivateShadowBegin(&err)
	if s.shadowTx != nil {
		return nil
	}
	s.shadowErr = nil
	s.shadowScoped = false
	s.shadowUnscoped = false
	s.shadowEndpoints.reset()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		err = backendErr("shadow_begin", err)
		s.shadowErr = err
		return err
	}
	s.shadowTx = tx
	if err := s.preparePrivateShadowIndexesContext(ctx); err != nil {
		s.shadowErr = err
		return err
	}
	s.shadowInsertNode = tx.Stmt(s.stmtInsertNode)
	s.shadowInsertEdge = tx.Stmt(s.stmtInsertEdge)
	return nil
}

// BeginShadowLoadForRepo starts an atomic repository replacement. Existing
// generated rows remain visible to readers until FinishShadowLoad commits;
// AbortShadowLoad restores them unchanged.
func (s *Store) BeginShadowLoadForRepoContext(ctx context.Context, repository scope.RepositoryScope) (err error) {
	if err := contextErr(ctx); err != nil {
		return err
	}
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	defer s.rollbackPrivateShadowBegin(&err)
	if s.shadowTx != nil {
		return nil
	}
	s.shadowErr = nil
	s.shadowScoped = false
	s.shadowUnscoped = false
	s.shadowEndpoints.reset()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		err = backendErr("shadow_repo_begin", err)
		s.shadowErr = err
		return err
	}
	s.shadowTx = tx
	s.shadowInsertNode = tx.Stmt(s.stmtInsertNode)
	s.shadowInsertEdge = tx.Stmt(s.stmtInsertEdge)
	if err := scope.ValidateRepositoryScope(repository); err != nil {
		s.shadowErr = err
		return err
	}
	if err := s.preparePrivateShadowIndexesContext(ctx); err != nil {
		s.shadowErr = err
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE codeindex_meta SET retain_node_ordinals=1 WHERE id=1`); err != nil {
		s.shadowErr = backendErr("shadow_retain_node_ordinals", err)
		return s.shadowErr
	}
	if _, _, err := clearRepoDataTxContext(ctx, tx, repository); err != nil {
		err = backendErr("shadow_repo_clear", err)
		s.shadowErr = err
		return err
	}
	return nil
}

// AddShadowBatchContext stages one validated node and edge batch.
func (s *Store) AddShadowBatchContext(ctx context.Context, nodes []*basetypes.Node, edges []*basetypes.Edge) error {
	if err := contextErr(ctx); err != nil {
		return err
	}
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	if s.shadowErr != nil {
		return s.shadowErr
	}
	if s.shadowTx == nil {
		return fmt.Errorf("shadow load transaction is not open")
	}
	insertNode := s.shadowInsertNode
	insertEdge := s.shadowInsertEdge
	if insertNode == nil || insertEdge == nil {
		return fmt.Errorf("shadow load statements are not prepared")
	}
	if err := s.validateNodesForWrite(nodes); err != nil {
		s.shadowErr = err
		return err
	}
	scopedBatch, err := s.registerNodeScopesTxContext(ctx, s.shadowTx, nodes)
	if err != nil {
		s.shadowErr = backendErr("shadow_register_node_scope", err)
		return s.shadowErr
	}
	hasFacts := persistedBatchHasFacts(nodes, edges)
	effectiveScoped := s.scopedMode.Load() || s.shadowScoped || scopedBatch
	if effectiveScoped && batchHasUnscopedNodes(nodes) {
		err := fmt.Errorf("node scope ID is required once scoped graph writes begin")
		s.shadowErr = err
		return err
	}
	if hasFacts && !effectiveScoped {
		s.shadowUnscoped = true
	}
	if effectiveScoped && s.shadowUnscoped {
		err := fmt.Errorf("node scope ID is required once scoped graph writes begin")
		s.shadowErr = err
		return err
	}
	if effectiveScoped {
		if err := graph_store.ValidateScopedPersistedEdges(edges); err != nil {
			s.shadowErr = err
			return err
		}
		shadowCtx := context.WithValue(ctx, readTxContextKey{}, s.shadowTx)
		if err := s.validateShadowEdgeEndpointsContext(shadowCtx, nodes, edges); err != nil {
			s.shadowErr = err
			return err
		}
	} else if err := graph_store.ValidatePersistedEdges(edges); err != nil {
		s.shadowErr = err
		return err
	}
	// Ordered primary-key inserts reduce page churn for large WITHOUT ROWID
	// node payloads. Preserve duplicate-ID replacement order and caller ownership.
	orderedNodes := slices.Clone(nodes)
	slices.SortStableFunc(orderedNodes, compareShadowNodeIDs)
	if err := s.insertNodesLocked(ctx, s.shadowTx, insertNode, orderedNodes); err != nil {
		err = backendErr("shadow_add_node", err)
		s.shadowErr = err
		return err
	}
	if scopedBatch {
		s.shadowScoped = true
	}
	// Group endpoint keys to reduce random B-tree page access. Stable endpoint
	// ties preserve duplicate merge order, and cloning retains caller ownership.
	if err := s.prepareShadowEdgeMembership(ctx, len(edges)); err != nil {
		s.shadowErr = err
		return err
	}
	orderedEdges := slices.Clone(edges)
	slices.SortStableFunc(orderedEdges, compareShadowEdgeEndpoints)
	for _, edge := range orderedEdges {
		if edge == nil {
			continue
		}
		if err := s.insertEdgeLocked(ctx, insertEdge, s.shadowTx, edge); err != nil {
			err = backendErr("shadow_add_edge", err)
			s.shadowErr = err
			return err
		}
	}
	// The shadow transaction is serialized by writeMu and remains the same
	// SQLite snapshot across batches. Cache only IDs from a successfully staged
	// batch; later edge batches can then validate references without repeatedly
	// seeking the same node rows in SQLite.
	if effectiveScoped {
		for _, node := range nodes {
			if node != nil && node.ID != "" {
				s.shadowEndpoints.add(node.ID)
			}
		}
	}
	return nil
}

// compareShadowEdgeEndpoints groups the leading columns of the unique edge index.
func compareShadowEdgeEndpoints(left, right *basetypes.Edge) int {
	if left == nil {
		if right == nil {
			return 0
		}
		return -1
	}
	if right == nil {
		return 1
	}
	if order := cmp.Compare(left.From, right.From); order != 0 {
		return order
	}
	return cmp.Compare(left.To, right.To)
}

// compareShadowNodeIDs orders nodes by SQLite's binary primary key ordering.
func compareShadowNodeIDs(left, right *basetypes.Node) int {
	if left == nil {
		if right == nil {
			return 0
		}
		return -1
	}
	if right == nil {
		return 1
	}
	return cmp.Compare(left.ID, right.ID)
}

// batchHasUnscopedNodes reports whether a node batch contains an unscoped persistent node.
func batchHasUnscopedNodes(nodes []*basetypes.Node) bool {
	for _, node := range nodes {
		if node != nil && node.ID != "" && node.ScopeID == "" {
			return true
		}
	}
	return false
}

// AddShadowImportBindings stages generated import bindings in the active
// scoped shadow transaction. User-configured rows are never overwritten.
func (s *Store) AddShadowImportBindingsContext(ctx context.Context, bindings []graph_store.ImportBinding) error {
	if err := contextErr(ctx); err != nil {
		return err
	}
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	if s.shadowErr != nil {
		return s.shadowErr
	}
	if s.shadowTx == nil {
		return fmt.Errorf("shadow load transaction is not open")
	}
	if len(bindings) > 0 {
		if err := s.ensureScopedModeTransitionContext(ctx, s.shadowTx); err != nil {
			s.shadowErr = backendErr("shadow_import_mode", err)
			return s.shadowErr
		}
		if s.shadowUnscoped {
			err := fmt.Errorf("cannot mix scoped import bindings with unscoped shadow facts")
			s.shadowErr = err
			return err
		}
	}
	if err := registerImportBindingScopesTxContext(ctx, s.shadowTx, bindings); err != nil {
		err = backendErr("shadow_register_import_scopes", err)
		s.shadowErr = err
		return err
	}
	if len(bindings) > 0 {
		s.shadowScoped = true
	}
	if err := insertImportBindings(s.shadowTx, bindings, true); err != nil {
		err = backendErr("shadow_add_import_bindings", err)
		s.shadowErr = err
		return err
	}
	return nil
}

// AddShadowMetadataContext stages file mtimes and repository freshness state in the
// active replacement transaction. Empty mtimes are authoritative for a full
// repository snapshot and therefore clear the previous ledger.
func (s *Store) AddShadowMetadataContext(ctx context.Context, mtimes map[string]int64, state graph_store.RepoIndexState) error {
	if err := contextErr(ctx); err != nil {
		return err
	}
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	if s.shadowErr != nil {
		return s.shadowErr
	}
	if s.shadowTx == nil {
		return fmt.Errorf("shadow load transaction is not open")
	}
	if state.ScopeID == "" {
		err := fmt.Errorf("shadow metadata: scope ID is required")
		s.shadowErr = err
		return err
	}
	codeScope := scope.CodeScope{WorkspaceID: state.WorkspaceID, RepoPrefix: state.RepoPrefix, ProjectID: state.ProjectID, ScopeID: state.ScopeID}
	if err := scope.ValidateCodeScope(codeScope); err != nil {
		s.shadowErr = err
		return err
	}
	if err := s.ensureScopedModeTransitionContext(ctx, s.shadowTx); err != nil {
		err = backendErr("shadow_metadata_mode", err)
		s.shadowErr = err
		return err
	}
	if s.shadowUnscoped {
		err := fmt.Errorf("cannot mix scoped metadata with unscoped shadow facts")
		s.shadowErr = err
		return err
	}
	if err := registerScopeContextWithExecutor(ctx, s.shadowTx, codeScope); err != nil {
		err = backendErr("shadow_metadata_register_scope", err)
		s.shadowErr = err
		return err
	}
	s.shadowScoped = true
	if _, err := s.shadowTx.Exec(`DELETE FROM file_mtimes WHERE scope_id = ?`, state.ScopeID); err != nil {
		err = backendErr("shadow_metadata_delete_mtimes", err)
		s.shadowErr = err
		return err
	}
	if err := insertMtimesTx(s.shadowTx, codeScope, mtimes); err != nil {
		err = backendErr("shadow_metadata_insert_mtimes", err)
		s.shadowErr = err
		return err
	}
	var nodeCount, edgeCount int
	if state.RepoPrefix == "" {
		if err := s.shadowTx.QueryRowContext(ctx, `SELECT COUNT(*) FROM nodes`).Scan(&nodeCount); err != nil {
			err = backendErr("shadow_metadata_count_nodes", err)
			s.shadowErr = err
			return err
		}
		if err := s.shadowTx.QueryRowContext(ctx, `SELECT COUNT(*) FROM edges`).Scan(&edgeCount); err != nil {
			err = backendErr("shadow_metadata_count_edges", err)
			s.shadowErr = err
			return err
		}
	} else {
		// Count each matching node once, including nodes without outgoing edges.
		// The correlated count preserves source-owned edge semantics without a second node scan.
		if err := s.shadowTx.QueryRowContext(ctx, shadowRepositoryCountsSQL, state.WorkspaceID, state.RepoPrefix).Scan(&nodeCount, &edgeCount); err != nil {
			err = backendErr(shadowRepositoryCountsOperation, err)
			s.shadowErr = err
			return err
		}
	}
	state.NodeCount = nodeCount
	state.EdgeCount = edgeCount
	if err := setRepoIndexStateTxContext(ctx, s.shadowTx, state); err != nil {
		err = backendErr("shadow_metadata_set_state", err)
		s.shadowErr = err
		return err
	}
	return nil
}

// AbortShadowLoad rolls back a failed shadow transfer.
func (s *Store) AbortShadowLoadContext(ctx context.Context) error {
	if err := contextErr(ctx); err != nil {
		return err
	}
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	if s.shadowTx != nil {
		_ = s.shadowTx.Rollback()
	}
	s.resetShadowState()
	return nil
}

// resetShadowState releases transaction resources and clears all pending state.
func (s *Store) resetShadowState() {
	s.closeShadowStatements()
	s.shadowTx = nil
	s.shadowErr = nil
	s.shadowScoped = false
	s.shadowUnscoped = false
	s.shadowEndpoints.reset()
	s.shadowEdgeIndexesDeferred = false
	s.shadowEdges = shadowEdgeMembership{}
}

// FinishShadowLoad commits all shadow batches as one SQLite transaction.
func (s *Store) FinishShadowLoadContext(ctx context.Context) error {
	if err := contextErr(ctx); err != nil {
		return err
	}
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	if s.shadowTx == nil {
		err := s.shadowErr
		s.resetShadowState()
		return err
	}
	if s.shadowErr == nil {
		s.shadowErr = s.restorePrivateShadowIndexesContext(ctx)
	}
	if s.shadowErr != nil {
		err := s.shadowErr
		_ = s.shadowTx.Rollback()
		s.resetShadowState()
		return err
	}
	err := finishShadowNodeOrdinals(ctx, s.shadowTx)
	if err != nil {
		_ = s.shadowTx.Rollback()
		s.resetShadowState()
		return backendErr("shadow_finish_node_ordinals", err)
	}
	err = commitGraphWrite(ctx, s.shadowTx, true)
	if err == nil {
		s.privateNewStaging = false
		if s.shadowScoped {
			s.scopedMode.Store(true)
		} else if s.shadowUnscoped {
			s.unscopedMode.Store(true)
		}
		s.projectionRev.Add(1)
	}
	s.resetShadowState()
	return backendErr("shadow_commit", err)
}

// closeShadowStatements releases transaction-bound prepared statements after a shadow load.
func (s *Store) closeShadowStatements() {
	if s.shadowInsertNode != nil {
		_ = s.shadowInsertNode.Close()
		s.shadowInsertNode = nil
	}
	if s.shadowInsertEdge != nil {
		_ = s.shadowInsertEdge.Close()
		s.shadowInsertEdge = nil
	}
}

// -- ShadowLoadCapable implementation ------------------------------------
// Compile-time static assertion: *Store implements graph_store.ShadowLoadCapable.
// Shadow-load batches keep the indexer's bounded memory policy while committing node and edge
// batches together. Resolver bulk-modification APIs remain independent of this transfer path.
var _ graph_store.ShadowLoadCapable = (*Store)(nil)
var _ graph_store.ScopedShadowLoadCapable = (*Store)(nil)
var _ graph_store.ScopedShadowBatchWriter = (*Store)(nil)
var _ graph_store.ScopedShadowMetadataWriter = (*Store)(nil)
