package graph_sqlite

import (
	"context"
	"database/sql"
	"sync/atomic"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/parser/basetypes"
)

type readTxContextKey struct{}
type readQueryer interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

func readTxFromContext(ctx context.Context) *sql.Tx {
	if ctx == nil {
		return nil
	}
	tx, _ := ctx.Value(readTxContextKey{}).(*sql.Tx)
	return tx
}
func (s *Store) readQueryer(ctx context.Context) readQueryer {
	if tx := readTxFromContext(ctx); tx != nil {
		return tx
	}
	return s.db
}
func (s *Store) readStmt(ctx context.Context, stmt *sql.Stmt) *sql.Stmt {
	if tx := readTxFromContext(ctx); tx != nil {
		return tx.StmtContext(ctx, stmt)
	}
	return stmt
}

// WithContextReadSession executes a callback against one SQLite read snapshot.
func (s *Store) WithContextReadSession(ctx context.Context, fn func(graph_store.ContextReader) error) error {
	if err := contextErr(ctx); err != nil {
		return err
	}
	if fn == nil {
		return graph_store.ErrContextReaderUnavailable
	}
	s.writeMu.Lock()
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		s.writeMu.Unlock()
		return backendErr("read_session_begin", err)
	}
	var established int
	err = tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM sqlite_master`).Scan(&established)
	reader := &readSessionReader{store: s, tx: tx, revision: s.projectionRev.Load()}
	s.writeMu.Unlock()
	if err != nil {
		_ = tx.Rollback()
		return err
	}
	committed := false
	defer func() {
		reader.close()
		if !committed {
			_ = tx.Rollback()
		}
	}()
	if err := fn(reader); err != nil {
		return err
	}
	if err := contextErr(ctx); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return backendErr("read_session_commit", err)
	}
	committed = true
	return nil
}

type readSessionReader struct {
	store    *Store
	tx       *sql.Tx
	revision uint64
	closed   atomic.Bool
}

var _ graph_store.ContextFileSubGraphReader = (*readSessionReader)(nil)

func (r *readSessionReader) bind(ctx context.Context) (context.Context, error) {
	if r.closed.Load() {
		return nil, graph_store.ErrContextReadSessionClosed
	}
	if err := contextErr(ctx); err != nil {
		return nil, err
	}
	return context.WithValue(ctx, readTxContextKey{}, r.tx), nil
}
func (r *readSessionReader) close() { r.closed.Store(true) }

// GetFileSubGraphContext reads a file subgraph from the bound transaction.
func (r *readSessionReader) GetFileSubGraphContext(ctx context.Context, filePath string) ([]*basetypes.Node, []*basetypes.Edge, error) {
	ctx, err := r.bind(ctx)
	if err != nil {
		return nil, nil, err
	}
	return r.store.GetFileSubGraphContext(ctx, filePath)
}
func (r *readSessionReader) GetNodeContext(ctx context.Context, id string) (*basetypes.Node, error) {
	ctx, err := r.bind(ctx)
	if err != nil {
		return nil, err
	}
	return r.store.GetNodeContext(ctx, id)
}
func (r *readSessionReader) GetNodesByIDsContext(ctx context.Context, ids []string) (map[string]*basetypes.Node, error) {
	ctx, err := r.bind(ctx)
	if err != nil {
		return nil, err
	}
	return r.store.GetNodesByIDsContext(ctx, ids)
}
func (r *readSessionReader) GetNodesByIDsWithoutValueFlowDiagnosticsContext(ctx context.Context, ids []string) (map[string]*basetypes.Node, error) {
	ctx, err := r.bind(ctx)
	if err != nil {
		return nil, err
	}
	return r.store.GetNodesByIDsWithoutValueFlowDiagnosticsContext(ctx, ids)
}
func (r *readSessionReader) GetOutEdgesContext(ctx context.Context, id string) ([]*basetypes.Edge, error) {
	ctx, err := r.bind(ctx)
	if err != nil {
		return nil, err
	}
	return r.store.GetOutEdgesContext(ctx, id)
}
func (r *readSessionReader) GetInEdgesContext(ctx context.Context, id string) ([]*basetypes.Edge, error) {
	ctx, err := r.bind(ctx)
	if err != nil {
		return nil, err
	}
	return r.store.GetInEdgesContext(ctx, id)
}
func (r *readSessionReader) GetOutEdgesByNodeIDsContext(ctx context.Context, ids []string) (map[string][]*basetypes.Edge, error) {
	ctx, err := r.bind(ctx)
	if err != nil {
		return nil, err
	}
	return r.store.GetOutEdgesByNodeIDsContext(ctx, ids)
}
func (r *readSessionReader) GetInEdgesByNodeIDsContext(ctx context.Context, ids []string) (map[string][]*basetypes.Edge, error) {
	ctx, err := r.bind(ctx)
	if err != nil {
		return nil, err
	}
	return r.store.GetInEdgesByNodeIDsContext(ctx, ids)
}
func (r *readSessionReader) AllNodesContext(ctx context.Context) ([]*basetypes.Node, error) {
	ctx, err := r.bind(ctx)
	if err != nil {
		return nil, err
	}
	return r.store.AllNodesContext(ctx)
}
func (r *readSessionReader) AllNodesWithoutValueFlowDiagnosticsContext(ctx context.Context) ([]*basetypes.Node, error) {
	ctx, err := r.bind(ctx)
	if err != nil {
		return nil, err
	}
	return r.store.AllNodesWithoutValueFlowDiagnosticsContext(ctx)
}
func (r *readSessionReader) NodesByKindWithoutValueFlowDiagnosticsContext(ctx context.Context, kind basetypes.NodeKind) ([]*basetypes.Node, error) {
	ctx, err := r.bind(ctx)
	if err != nil {
		return nil, err
	}
	return r.store.NodesByKindWithoutValueFlowDiagnosticsContext(ctx, kind)
}
func (r *readSessionReader) AllEdgesContext(ctx context.Context) ([]*basetypes.Edge, error) {
	ctx, err := r.bind(ctx)
	if err != nil {
		return nil, err
	}
	return r.store.AllEdgesContext(ctx)
}
func (r *readSessionReader) ListProjectScopesContext(ctx context.Context) ([]graph_store.ProjectScope, error) {
	ctx, err := r.bind(ctx)
	if err != nil {
		return nil, err
	}
	return r.store.ListProjectScopesContext(ctx)
}
func (r *readSessionReader) StatsContext(ctx context.Context) (graph_store.GraphStats, error) {
	ctx, err := r.bind(ctx)
	if err != nil {
		return graph_store.GraphStats{}, err
	}
	return r.store.StatsContext(ctx)
}

// StatsQueryContext returns filtered aggregate statistics within this snapshot.
func (r *readSessionReader) StatsQueryContext(ctx context.Context, query graph_store.NodeQuery) (graph_store.GraphStats, error) {
	ctx, err := r.bind(ctx)
	if err != nil {
		return graph_store.GraphStats{}, err
	}
	return r.store.StatsQueryContext(ctx, query)
}

// EdgeQualityStatsQueryContext returns exact persisted-edge quality counts within this snapshot.
func (r *readSessionReader) EdgeQualityStatsQueryContext(ctx context.Context, query graph_store.EdgeQuery) (graph_store.EdgeQualityStats, error) {
	ctx, err := r.bind(ctx)
	if err != nil {
		return graph_store.EdgeQualityStats{}, err
	}
	return r.store.EdgeQualityStatsQueryContext(ctx, query)
}

var _ graph_store.ContextStatsQueryReader = (*readSessionReader)(nil)
var _ graph_store.ContextEdgeQualityStatsReader = (*readSessionReader)(nil)

// GetRepoIndexStateContext reads repository freshness within this snapshot.
func (r *readSessionReader) GetRepoIndexStateContext(ctx context.Context, scopeID string) (graph_store.RepoIndexState, bool, error) {
	ctx, err := r.bind(ctx)
	if err != nil {
		return graph_store.RepoIndexState{}, false, err
	}
	return r.store.GetRepoIndexStateContext(ctx, scopeID)
}

var _ graph_store.RepoIndexStateReader = (*readSessionReader)(nil)

func (r *readSessionReader) RepoStatsContext(ctx context.Context) (map[string]graph_store.GraphStats, error) {
	ctx, err := r.bind(ctx)
	if err != nil {
		return nil, err
	}
	return r.store.RepoStatsContext(ctx)
}
func (r *readSessionReader) GetNodeByQualNameContext(ctx context.Context, name string) (*basetypes.Node, error) {
	ctx, err := r.bind(ctx)
	if err != nil {
		return nil, err
	}
	return r.store.GetNodeByQualNameContext(ctx, name)
}
func (r *readSessionReader) GetNodesByQualNamesContext(ctx context.Context, names []string) (map[string]*basetypes.Node, error) {
	ctx, err := r.bind(ctx)
	if err != nil {
		return nil, err
	}
	return r.store.GetNodesByQualNamesContext(ctx, names)
}
func (r *readSessionReader) FindNodesByNameContext(ctx context.Context, name string) ([]*basetypes.Node, error) {
	ctx, err := r.bind(ctx)
	if err != nil {
		return nil, err
	}
	return r.store.FindNodesByNameContext(ctx, name)
}
func (r *readSessionReader) QueryNodesContext(ctx context.Context, query graph_store.NodeQuery) ([]*basetypes.Node, error) {
	ctx, err := r.bind(ctx)
	if err != nil {
		return nil, err
	}
	return r.store.QueryNodesContext(ctx, query)
}

func (r *readSessionReader) QueryNodesWithoutValueFlowDiagnosticsContext(ctx context.Context, query graph_store.NodeQuery) ([]*basetypes.Node, error) {
	ctx, err := r.bind(ctx)
	if err != nil {
		return nil, err
	}
	return r.store.QueryNodesWithoutValueFlowDiagnosticsContext(ctx, query)
}

var _ graph_store.ContextNodeQueryReader = (*readSessionReader)(nil)
var _ graph_store.ContextNodeValueFlowProjectionReader = (*readSessionReader)(nil)

// QueryEdgesContext executes a structured edge query within this read snapshot.
func (r *readSessionReader) QueryEdgesContext(ctx context.Context, query graph_store.EdgeQuery) ([]*basetypes.Edge, error) {
	ctx, err := r.bind(ctx)
	if err != nil {
		return nil, err
	}
	return r.store.QueryEdgesContext(ctx, query)
}

var _ graph_store.ContextEdgeQueryReader = (*readSessionReader)(nil)
var _ graph_store.ContextStructuredQueryReader = (*readSessionReader)(nil)

// FindImportBindingInScopeContext reads one binding from this read snapshot.
func (r *readSessionReader) FindImportBindingInScopeContext(ctx context.Context, codeScope scope.CodeScope, filePath, localName string) (graph_store.ImportBinding, bool, error) {
	ctx, err := r.bind(ctx)
	if err != nil {
		return graph_store.ImportBinding{}, false, err
	}
	return r.store.FindImportBindingInScopeContext(ctx, codeScope, filePath, localName)
}

// ListImportBindingsInScopeContext reads bindings from this read snapshot.
func (r *readSessionReader) ListImportBindingsInScopeContext(ctx context.Context, codeScope scope.CodeScope, filePath string) ([]graph_store.ImportBinding, error) {
	ctx, err := r.bind(ctx)
	if err != nil {
		return nil, err
	}
	return r.store.ListImportBindingsInScopeContext(ctx, codeScope, filePath)
}

// ListAllImportBindingsInScopeContext reads every binding from this read snapshot.
func (r *readSessionReader) ListAllImportBindingsInScopeContext(ctx context.Context, codeScope scope.CodeScope) ([]graph_store.ImportBinding, error) {
	ctx, err := r.bind(ctx)
	if err != nil {
		return nil, err
	}
	return r.store.ListAllImportBindingsInScopeContext(ctx, codeScope)
}

// ListImportBindingsPageInScopeContext reads a filtered import page from this snapshot.
func (r *readSessionReader) ListImportBindingsPageInScopeContext(ctx context.Context, codeScope scope.CodeScope, query graph_store.ImportBindingPageQuery) (graph_store.ImportBindingPage, error) {
	ctx, err := r.bind(ctx)
	if err != nil {
		return graph_store.ImportBindingPage{}, err
	}
	return r.store.ListImportBindingsPageInScopeContext(ctx, codeScope, query)
}
func (r *readSessionReader) FindNodesByNameContainingContext(ctx context.Context, name string, limit int) ([]*basetypes.Node, error) {
	ctx, err := r.bind(ctx)
	if err != nil {
		return nil, err
	}
	return r.store.FindNodesByNameContainingContext(ctx, name, limit)
}
func (r *readSessionReader) FindNodesByNamesContext(ctx context.Context, names []string) (map[string][]*basetypes.Node, error) {
	ctx, err := r.bind(ctx)
	if err != nil {
		return nil, err
	}
	return r.store.FindNodesByNamesContext(ctx, names)
}
func (r *readSessionReader) GetFileNodesContext(ctx context.Context, path string) ([]*basetypes.Node, error) {
	ctx, err := r.bind(ctx)
	if err != nil {
		return nil, err
	}
	return r.store.GetFileNodesContext(ctx, path)
}
func (r *readSessionReader) NodesByKindContext(ctx context.Context, kind basetypes.NodeKind) ([]*basetypes.Node, error) {
	ctx, err := r.bind(ctx)
	if err != nil {
		return nil, err
	}
	return r.store.NodesByKindContext(ctx, kind)
}
func (r *readSessionReader) EdgesByKindContext(ctx context.Context, kind basetypes.EdgeKind) ([]*basetypes.Edge, error) {
	ctx, err := r.bind(ctx)
	if err != nil {
		return nil, err
	}
	return r.store.EdgesByKindContext(ctx, kind)
}
func (r *readSessionReader) EdgesWithUnresolvedTargetContext(ctx context.Context) ([]*basetypes.Edge, error) {
	ctx, err := r.bind(ctx)
	if err != nil {
		return nil, err
	}
	return r.store.EdgesWithUnresolvedTargetContext(ctx)
}
func (r *readSessionReader) NodeCountContext(ctx context.Context) (int, error) {
	ctx, err := r.bind(ctx)
	if err != nil {
		return 0, err
	}
	return r.store.NodeCountContext(ctx)
}
func (r *readSessionReader) EdgeCountContext(ctx context.Context) (int, error) {
	ctx, err := r.bind(ctx)
	if err != nil {
		return 0, err
	}
	return r.store.EdgeCountContext(ctx)
}
func (r *readSessionReader) EdgeIdentityRevisionsContext(ctx context.Context) (int, error) {
	ctx, err := r.bind(ctx)
	if err != nil {
		return 0, err
	}
	return r.store.EdgeIdentityRevisionsContext(ctx)
}
func (r *readSessionReader) ProjectionRevisionContext(ctx context.Context) (uint64, error) {
	if _, err := r.bind(ctx); err != nil {
		return 0, err
	}
	return r.revision, nil
}

// SnapshotIdentityContext preserves backend ownership and the transaction's frozen revision.
func (r *readSessionReader) SnapshotIdentityContext(ctx context.Context) (string, error) {
	if _, err := r.bind(ctx); err != nil {
		return "", err
	}
	return graph_store.NamespacedSnapshotIdentity(ctx, r, r.store.snapshotNamespace)
}

// SnapshotIdentityContext identifies this open backend and its local revision.
func (s *Store) SnapshotIdentityContext(ctx context.Context) (string, error) {
	return graph_store.NamespacedSnapshotIdentity(ctx, s, s.snapshotNamespace)
}
func (r *readSessionReader) ValidateAnalysisContractContext(ctx context.Context) error {
	ctx, err := r.bind(ctx)
	if err != nil {
		return err
	}
	return r.store.ValidateAnalysisContractContext(ctx)
}
func (r *readSessionReader) VerifyEdgeIdentitiesContext(ctx context.Context) error {
	ctx, err := r.bind(ctx)
	if err != nil {
		return err
	}
	return r.store.VerifyEdgeIdentitiesContext(ctx)
}
func (r *readSessionReader) ProjectionInputsContext(ctx context.Context) ([]*basetypes.Node, []*basetypes.Edge, error) {
	ctx, err := r.bind(ctx)
	if err != nil {
		return nil, nil, err
	}
	return r.store.ProjectionInputsContext(ctx)
}
func (r *readSessionReader) MethodDispatchInputsContext(ctx context.Context) ([]*basetypes.Node, []*basetypes.Edge, error) {
	ctx, err := r.bind(ctx)
	if err != nil {
		return nil, nil, err
	}
	return r.store.MethodDispatchInputsContext(ctx)
}
func (r *readSessionReader) CandidateEdgesByTargetIDsContext(ctx context.Context, targetIDs []string) ([]*basetypes.Edge, error) {
	ctx, err := r.bind(ctx)
	if err != nil {
		return nil, err
	}
	return r.store.CandidateEdgesByTargetIDsContext(ctx, targetIDs)
}

var _ graph_store.ContextReader = (*readSessionReader)(nil)
var _ graph_store.ContextProjectionSnapshotReader = (*readSessionReader)(nil)
var _ graph_store.ContextMethodDispatchReader = (*readSessionReader)(nil)
var _ graph_store.ContextCandidateEdgeReader = (*readSessionReader)(nil)
var _ graph_store.ContextAnalysisContractValidator = (*readSessionReader)(nil)
var _ graph_store.ScopedImportBindingReader = (*readSessionReader)(nil)
var _ graph_store.ScopedImportBindingSnapshotReader = (*readSessionReader)(nil)
