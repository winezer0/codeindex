package graph_sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/analysiscontract"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/parser/basetypes"
)

// TestNewPrivateOpenRefusesExistingArtifacts protects databases and unrelated sidecars.
func TestNewPrivateOpenRefusesExistingArtifacts(t *testing.T) {
	for _, suffix := range []string{"", "-wal", "-shm", "-journal"} {
		t.Run("existing"+suffix, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "private.sqlite")
			marker := []byte("preexisting data must remain unchanged")
			require.NoError(t, os.WriteFile(path+suffix, marker, 0600))
			s, err := OpenNewPrivateWithOptions(path, OpenOptions{})
			require.Error(t, err)
			require.Nil(t, s)
			got, readErr := os.ReadFile(path + suffix)
			require.NoError(t, readErr)
			require.Equal(t, marker, got)
			if suffix != "" {
				_, statErr := os.Stat(path)
				require.ErrorIs(t, statErr, os.ErrNotExist)
			}
		})
	}
	for _, path := range []string{"", ":memory:", "file::memory:?cache=shared", "file:" + filepath.Join(t.TempDir(), "uri.sqlite"), filepath.Join(t.TempDir(), "query.sqlite") + "?mode=memory"} {
		t.Run(path, func(t *testing.T) {
			s, err := OpenNewPrivateWithOptions(path, OpenOptions{})
			require.Error(t, err)
			require.Nil(t, s)
		})
	}
	path := filepath.Join(t.TempDir(), "empty.sqlite")
	require.NoError(t, os.WriteFile(path, nil, 0600))
	s, err := OpenNewPrivateWithOptions(path, OpenOptions{})
	require.Error(t, err)
	require.Nil(t, s)
	got, err := os.ReadFile(path)
	require.NoError(t, err)
	require.Empty(t, got)
}

// TestNewPrivateShadowRebuildMatchesNormal checks prepared statements and complete small graph facts.
func TestNewPrivateShadowRebuildMatchesNormal(t *testing.T) {
	for _, repository := range []bool{false, true} {
		t.Run(fmt.Sprintf("repository=%t", repository), func(t *testing.T) {
			s, path := h24PrivateStore(t)
			facts := h24ShadowFacts()
			before := h24Schema(t, s.db)
			out, err := s.GetOutEdgesContext(t.Context(), facts.nodes[0].ID)
			require.NoError(t, err)
			require.Empty(t, out)
			require.NotNil(t, s.stmtInsertNode)
			require.NotNil(t, s.stmtInsertEdge)
			h24Begin(t, s, repository)
			require.Equal(t, h24WithoutEdgeIndexes(before), h24Schema(t, s.shadowTx))
			h24WriteShadowFacts(t, s, facts)
			require.NoError(t, s.FinishShadowLoadContext(t.Context()))
			require.Nil(t, s.shadowTx)
			require.False(t, s.shadowEdgeIndexesDeferred)
			require.False(t, s.privateNewStaging)
			require.Equal(t, before, h24Schema(t, s.db))
			normal, err := Open(filepath.Join(t.TempDir(), "normal.sqlite"))
			require.NoError(t, err)
			t.Cleanup(func() { require.NoError(t, normal.Close()) })
			h24Begin(t, normal, repository)
			h24WriteShadowFacts(t, normal, h24ShadowFacts())
			require.NoError(t, normal.FinishShadowLoadContext(t.Context()))
			want := h24Snapshot(t, normal)
			require.Len(t, want.nodes, 3)
			require.Len(t, want.edges, 1)
			require.Equal(t, []string{"ast", "lsp"}, want.edges[0].Vias)
			require.Equal(t, basetypes.OriginASTResolved, want.edges[0].Origin)
			require.Len(t, want.fts, 3)
			require.Len(t, want.diagnostics, 1)
			require.Len(t, want.candidates, 1)
			require.Len(t, want.sidecars, 1)
			require.Equal(t, want, h24Snapshot(t, s))
			out, err = s.GetOutEdgesContext(t.Context(), facts.nodes[0].ID)
			require.NoError(t, err)
			require.Equal(t, want.edges, out)
			require.NoError(t, s.BeginShadowLoadContext(t.Context()))
			require.Equal(t, before, h24Schema(t, s.shadowTx))
			require.NoError(t, s.AbortShadowLoadContext(context.Background()))
			require.NoError(t, s.Close())
			reopened, err := OpenReadOnlyValidated(path)
			require.NoError(t, err)
			t.Cleanup(func() { require.NoError(t, reopened.Close()) })
			require.Equal(t, before, h24Schema(t, reopened.db))
			require.Equal(t, want, h24Snapshot(t, reopened))
		})
	}
}

// TestNewPrivateAbortRestoresSchemaAndAllowsRetry checks transactional data and DDL rollback.
func TestNewPrivateAbortRestoresSchemaAndAllowsRetry(t *testing.T) {
	s, _ := h24PrivateStore(t)
	before := h24Schema(t, s.db)
	require.NoError(t, s.BeginShadowLoadContext(t.Context()))
	h24WriteShadowFacts(t, s, h24ShadowFacts())
	require.NoError(t, s.AbortShadowLoadContext(context.Background()))
	require.Nil(t, s.shadowTx)
	require.False(t, s.shadowEdgeIndexesDeferred)
	require.True(t, s.privateNewStaging)
	require.Equal(t, before, h24Schema(t, s.db))
	h24RequireEmpty(t, s)
	require.NoError(t, s.BeginShadowLoadContext(t.Context()))
	require.Equal(t, h24WithoutEdgeIndexes(before), h24Schema(t, s.shadowTx))
	h24WriteShadowFacts(t, s, h24ShadowFacts())
	require.NoError(t, s.FinishShadowLoadContext(t.Context()))
	require.Equal(t, before, h24Schema(t, s.db))
	require.Len(t, h24Snapshot(t, s).edges, 1)
	for index, original := range h24ShadowFacts().nodes {
		node, err := s.GetNodeContext(t.Context(), original.ID)
		require.NoError(t, err)
		require.Equal(t, diagnosticMetaOracle(t, original.Meta), node.Meta)
		node.Meta = nil
		require.NoError(t, s.AddNodeContext(t.Context(), node))
		if index < 2 {
			diagnosticRequireSetCount(t, s, 1)
		}
	}
	diagnosticRequireSetCount(t, s, 0)
}

// TestNewPrivateBeginFailureRollsBackWithoutCallerAbort covers failure before Drain installs its guard.
func TestNewPrivateBeginFailureRollsBackWithoutCallerAbort(t *testing.T) {
	for _, repository := range []bool{false, true} {
		t.Run(fmt.Sprintf("repository=%t", repository), func(t *testing.T) {
			s, _ := h24PrivateStore(t)
			_, err := s.db.ExecContext(t.Context(), `DROP INDEX edges_by_kind`)
			require.NoError(t, err)
			before := h24Schema(t, s.db)
			if repository {
				err = s.BeginShadowLoadForRepoContext(t.Context(), scope.RepositoryScope{WorkspaceID: "workspace", RepoPrefix: "h24"})
			} else {
				err = s.BeginShadowLoadContext(t.Context())
			}
			require.Error(t, err)
			require.Nil(t, s.shadowTx)
			require.False(t, s.shadowEdgeIndexesDeferred)
			require.Equal(t, before, h24Schema(t, s.db))
			_, err = s.db.ExecContext(t.Context(), secondaryEdgeIndexesSQL)
			require.NoError(t, err)
			h24Begin(t, s, repository)
			require.NotContains(t, h24Schema(t, s.shadowTx), "index/edges_by_kind")
			require.NoError(t, s.AbortShadowLoadContext(context.Background()))
		})
	}
}

// TestNewPrivateRebuildFailureNeverPublishes rolls back rows, sidecars and recreated indexes together.
func TestNewPrivateRebuildFailureNeverPublishes(t *testing.T) {
	s, _ := h24PrivateStore(t)
	before := h24Schema(t, s.db)
	require.NoError(t, s.BeginShadowLoadContext(t.Context()))
	h24WriteShadowFacts(t, s, h24ShadowFacts())
	_, err := s.shadowTx.ExecContext(t.Context(), `CREATE TABLE edges_by_kind (collision TEXT)`)
	require.NoError(t, err)
	require.Error(t, s.FinishShadowLoadContext(t.Context()))
	require.Nil(t, s.shadowTx)
	require.False(t, s.shadowEdgeIndexesDeferred)
	require.Equal(t, before, h24Schema(t, s.db))
	h24RequireEmpty(t, s)
	require.NoError(t, s.FinishShadowLoadContext(t.Context()))
	require.NoError(t, s.BeginShadowLoadContext(t.Context()))
	h24WriteShadowFacts(t, s, h24ShadowFacts())
	require.NoError(t, s.FinishShadowLoadContext(t.Context()))
	require.Len(t, h24Snapshot(t, s).edges, 1)
}

// TestNewPrivateCancellationRetainsCompleteSchema covers preflight and transaction cancellation.
func TestNewPrivateCancellationRetainsCompleteSchema(t *testing.T) {
	s, _ := h24PrivateStore(t)
	before := h24Schema(t, s.db)
	canceled, cancel := context.WithCancel(context.Background())
	cancel()
	require.ErrorIs(t, s.BeginShadowLoadContext(canceled), context.Canceled)
	require.Nil(t, s.shadowTx)
	require.Equal(t, before, h24Schema(t, s.db))
	require.Error(t, s.BeginShadowLoadForRepoContext(t.Context(), scope.RepositoryScope{}))
	require.Nil(t, s.shadowTx)
	require.Equal(t, before, h24Schema(t, s.db))
	ctx, cancelTransaction := context.WithCancel(context.Background())
	require.NoError(t, s.BeginShadowLoadContext(ctx))
	h24WriteShadowFacts(t, s, h24ShadowFacts())
	cancelTransaction()
	require.ErrorIs(t, s.FinishShadowLoadContext(ctx), context.Canceled)
	require.NoError(t, s.AbortShadowLoadContext(context.Background()))
	require.Equal(t, before, h24Schema(t, s.db))
	h24RequireEmpty(t, s)
	require.NoError(t, s.BeginShadowLoadContext(t.Context()))
	require.Equal(t, h24WithoutEdgeIndexes(before), h24Schema(t, s.shadowTx))
	require.NoError(t, s.AbortShadowLoadContext(context.Background()))
}

// TestNewPrivateDirectAndOrdinaryPathsKeepIndexes excludes existing facts and normal opens from deferral.
func TestNewPrivateDirectAndOrdinaryPathsKeepIndexes(t *testing.T) {
	for _, private := range []bool{false, true} {
		t.Run(fmt.Sprintf("private=%t", private), func(t *testing.T) {
			var s *Store
			if private {
				s, _ = h24PrivateStore(t)
			} else {
				var err error
				s, err = Open(filepath.Join(t.TempDir(), "ordinary.sqlite"))
				require.NoError(t, err)
				t.Cleanup(func() { require.NoError(t, s.Close()) })
			}
			before := h24Schema(t, s.db)
			a, b := testEvictScope("h24"), testEvictScope("other")
			nodes := []*basetypes.Node{diagnosticScopedNode(a, "first", "first.go"), diagnosticScopedNode(b, "other", "other.go")}
			require.NoError(t, s.AddBatchContext(t.Context(), nodes, nil))
			require.Equal(t, before, h24Schema(t, s.db))
			require.NoError(t, s.BeginShadowLoadForRepoContext(t.Context(), scope.RepositoryScope{WorkspaceID: a.WorkspaceID, RepoPrefix: a.RepoPrefix}))
			require.Equal(t, before, h24Schema(t, s.shadowTx))
			var otherID string
			require.NoError(t, s.shadowTx.QueryRowContext(t.Context(), `SELECT id FROM nodes WHERE repo_prefix = ?`, b.RepoPrefix).Scan(&otherID))
			require.Equal(t, nodes[1].ID, otherID)
			require.NoError(t, s.AbortShadowLoadContext(context.Background()))
			removed, edgesRemoved, err := s.RemoveNodesByIDContext(t.Context(), []string{nodes[0].ID, nodes[1].ID})
			require.NoError(t, err)
			require.Equal(t, 2, removed)
			require.Zero(t, edgesRemoved)
			require.NoError(t, s.BeginShadowLoadContext(t.Context()))
			require.Equal(t, before, h24Schema(t, s.shadowTx), "observed existing facts permanently disable deferral")
			require.NoError(t, s.AbortShadowLoadContext(context.Background()))
		})
	}
}

// TestNewPrivateEmptyCloseRemainsNormallyReadable covers generation that never enters shadow loading.
func TestNewPrivateEmptyCloseRemainsNormallyReadable(t *testing.T) {
	s, path := h24PrivateStore(t)
	require.NoError(t, s.SetRepoIndexStateContext(t.Context(), h24IndexState()))
	before := h24Schema(t, s.db)
	require.NoError(t, s.FinishShadowLoadContext(t.Context()))
	require.NoError(t, s.Close())
	reopened, err := OpenReadOnlyValidated(path)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, reopened.Close()) })
	require.Equal(t, before, h24Schema(t, reopened.db))
	h24RequireEmpty(t, reopened, 1)
}

// TestNewPrivateActiveCloseRollsBack checks Close cannot leave a deferred schema or pending writer.
func TestNewPrivateActiveCloseRollsBack(t *testing.T) {
	s, path := h24PrivateStore(t)
	require.NoError(t, s.SetRepoIndexStateContext(t.Context(), h24IndexState()))
	before := h24Schema(t, s.db)
	require.NoError(t, s.BeginShadowLoadContext(t.Context()))
	h24WriteShadowFacts(t, s, h24ShadowFacts())
	require.NoError(t, s.Close())
	readOnly, err := OpenReadOnlyValidated(path)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, readOnly.Close()) })
	require.Equal(t, before, h24Schema(t, readOnly.db))
	h24RequireEmpty(t, readOnly, 1)
	require.NoError(t, readOnly.Close())
	reopened, err := Open(path)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, reopened.Close()) })
	require.NoError(t, reopened.BeginShadowLoadContext(t.Context()))
	require.NoError(t, reopened.AbortShadowLoadContext(context.Background()))
}

// h24PrivateStore opens only an absent path inside a test-owned private directory.
func h24PrivateStore(t *testing.T) (*Store, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "private.sqlite")
	s, err := OpenNewPrivateWithOptions(path, OpenOptions{MaxOpenConnections: 2, PageCacheBytes: 1 << 20})
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, s.Close()) })
	require.True(t, s.privateNewStaging)
	return s, path
}

// h24Begin exercises the full-database and repository-replacement transaction entry points.
func h24Begin(t *testing.T, s *Store, repository bool) {
	t.Helper()
	if repository {
		require.NoError(t, s.BeginShadowLoadForRepoContext(t.Context(), scope.RepositoryScope{WorkspaceID: "workspace", RepoPrefix: "h24"}))
		return
	}
	require.NoError(t, s.BeginShadowLoadContext(t.Context()))
}

type h24Facts struct {
	nodes    []*basetypes.Node
	edges    []*basetypes.Edge
	sidecars graph_store.SidecarSnapshot
}

// h24ShadowFacts reuses canonical inline fixtures while retaining duplicate diagnostic evidence.
func h24ShadowFacts() h24Facts {
	codeScope := testEvictScope("h24")
	caller := diagnosticScopedNode(codeScope, "Caller", "main.go")
	target := diagnosticScopedNode(codeScope, "Target", "main.go")
	constant := canonicalSQLiteTestNode(&basetypes.Node{Kind: basetypes.KindConstant, Name: "Answer", FilePath: "main.go", Language: basetypes.LanguageGo,
		ScopeID: codeScope.ScopeID, WorkspaceID: codeScope.WorkspaceID, RepoPrefix: codeScope.RepoPrefix, ProjectID: codeScope.ProjectID})
	for _, node := range []*basetypes.Node{caller, target, constant} {
		node.StartLine, node.StartCol = 1, 1
		node.InitNodeID()
		node.Meta = map[string]any{basetypes.MetaValueFlowDiagnostics: diagnosticSetFixture("complete ordered evidence")}
	}
	edges := []*basetypes.Edge{
		{From: caller.ID, To: target.ID, Kind: basetypes.EdgeCalls, SourceFile: "main.go", Line: 7, SourceCol: 3, Origin: basetypes.OriginASTInferred, Vias: []string{"ast"}, Meta: candidateMeta(target.ID)},
		{From: caller.ID, To: target.ID, Kind: basetypes.EdgeCalls, SourceFile: "main.go", Line: 7, SourceCol: 3, Origin: basetypes.OriginASTResolved, Vias: []string{"lsp"}, Meta: candidateMeta(target.ID)},
	}
	return h24Facts{nodes: []*basetypes.Node{caller, target, constant}, edges: edges, sidecars: graph_store.SidecarSnapshot{ConstantValues: []graph_store.ConstantValueRow{{
		ScopeID: codeScope.ScopeID, WorkspaceID: codeScope.WorkspaceID, RepoPrefix: codeScope.RepoPrefix, NodeID: constant.ID, FilePath: "main.go", Value: "42",
	}}}}
}

// h24WriteShadowFacts exercises duplicate upserts, shared diagnostics and transactional sidecars.
func h24WriteShadowFacts(t *testing.T, s *Store, facts h24Facts) {
	t.Helper()
	require.NoError(t, s.AddShadowBatchContext(t.Context(), facts.nodes, facts.edges[:1]))
	require.NoError(t, s.AddShadowBatchContext(t.Context(), nil, facts.edges[1:]))
	require.NoError(t, s.AddShadowSidecarsContext(t.Context(), facts.sidecars))
	require.NoError(t, s.AddShadowMetadataContext(t.Context(), nil, h24IndexState()))
}

// h24IndexState gives read-only reopen fixtures the same current contract as a real full index.
func h24IndexState() graph_store.RepoIndexState {
	codeScope := testEvictScope("h24")
	return graph_store.RepoIndexState{ScopeID: codeScope.ScopeID, WorkspaceID: codeScope.WorkspaceID,
		RepoPrefix: codeScope.RepoPrefix, ProjectID: codeScope.ProjectID, IndexedAt: 1,
		AnalysisContractSnapshot: analysiscontract.ContractSnapshot()}
}

type h24Queryer interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}

// h24Schema compares all original schema objects, including constraints, triggers and FTS internals.
func h24Schema(t *testing.T, q h24Queryer) map[string]string {
	t.Helper()
	rows, err := q.QueryContext(t.Context(), `SELECT type, name, COALESCE(sql, '') FROM sqlite_master ORDER BY type, name`)
	require.NoError(t, err)
	defer func() { require.NoError(t, rows.Close()) }()
	result := make(map[string]string)
	for rows.Next() {
		var kind, name, ddl string
		require.NoError(t, rows.Scan(&kind, &name, &ddl))
		result[kind+"/"+name] = ddl
	}
	require.NoError(t, rows.Err())
	return result
}

// h24WithoutEdgeIndexes removes exactly the three permitted auxiliary indexes from the oracle.
func h24WithoutEdgeIndexes(source map[string]string) map[string]string {
	result := make(map[string]string, len(source))
	for name, ddl := range source {
		if name != "index/edges_by_from" && name != "index/edges_by_to" && name != "index/edges_by_kind" {
			result[name] = ddl
		}
	}
	return result
}

type h24State struct {
	nodes       []*basetypes.Node
	edges       []*basetypes.Edge
	fts         [][]any
	diagnostics [][]any
	candidates  [][]any
	sidecars    [][]any
	scopes      [][]any
	indexes     [][]any
}

// h24Snapshot preserves complete logical facts and independent trigger-owned projections.
func h24Snapshot(t *testing.T, s *Store) h24State {
	t.Helper()
	nodes, err := graph_store.ReadAllNodesStrict(t.Context(), s)
	require.NoError(t, err)
	sort.Slice(nodes, func(i, j int) bool { return nodes[i].ID < nodes[j].ID })
	edges, err := graph_store.ReadAllEdgesStrict(t.Context(), s)
	require.NoError(t, err)
	require.NoError(t, s.ValidateScopeIntegrityContext(t.Context()))
	var check string
	require.NoError(t, s.db.QueryRowContext(t.Context(), `PRAGMA quick_check`).Scan(&check))
	require.Equal(t, "ok", check)
	require.Empty(t, h24Rows(t, s, `PRAGMA foreign_key_check`))
	h24RequireIndexPlans(t, s)
	return h24State{nodes: nodes, edges: edges,
		fts:         h24Rows(t, s, `SELECT node_id,repo_prefix,kind,language,name,qual_name,file_path,doc FROM node_search_fts ORDER BY node_id`),
		diagnostics: h24Rows(t, s, `SELECT scope_id,digest,payload FROM node_diagnostic_sets ORDER BY scope_id,digest`),
		candidates:  h24Rows(t, s, `SELECT e.from_id,e.to_id,e.kind,e.file_path,e.line,c.target_id,c.candidate_ordinal FROM edge_candidate_targets c JOIN edges e ON e.id=c.edge_id ORDER BY c.target_id,c.candidate_ordinal`),
		sidecars:    h24Rows(t, s, `SELECT * FROM constant_values ORDER BY node_id`),
		scopes:      h24Rows(t, s, `SELECT * FROM code_scopes ORDER BY scope_id`),
		indexes:     h24Rows(t, s, `SELECT name,"unique",origin,partial FROM pragma_index_list('edges') ORDER BY name`)}
}

// h24Rows captures every selected column without applying lossy JSON normalization.
func h24Rows(t *testing.T, s *Store, query string, args ...any) [][]any {
	t.Helper()
	rows, err := s.db.QueryContext(t.Context(), query, args...)
	require.NoError(t, err)
	defer func() { require.NoError(t, rows.Close()) }()
	columns, err := rows.Columns()
	require.NoError(t, err)
	var result [][]any
	for rows.Next() {
		values, targets := make([]any, len(columns)), make([]any, len(columns))
		for i := range values {
			targets[i] = &values[i]
		}
		require.NoError(t, rows.Scan(targets...))
		for i, value := range values {
			if bytes, ok := value.([]byte); ok {
				values[i] = append([]byte(nil), bytes...)
			}
		}
		result = append(result, values)
	}
	require.NoError(t, rows.Err())
	return result
}

// h24RequireIndexPlans permits any valid indexed lookup, including the logical UNIQUE index.
func h24RequireIndexPlans(t *testing.T, s *Store) {
	t.Helper()
	for _, predicate := range []string{"from_id = ?", "to_id = ?", "kind = ?"} {
		rows := h24Rows(t, s, "EXPLAIN QUERY PLAN SELECT id FROM edges WHERE "+predicate, "probe")
		require.NotEmpty(t, rows)
		for _, row := range rows {
			detail, ok := row[len(row)-1].(string)
			require.True(t, ok)
			require.Contains(t, detail, "SEARCH")
			require.Contains(t, detail, "INDEX")
		}
	}
}

// h24RequireEmpty checks graph projections while allowing explicitly committed contract scopes.
func h24RequireEmpty(t *testing.T, s *Store, committedScopes ...int) {
	t.Helper()
	for _, table := range []string{"nodes", "edges", "node_search_fts", "node_diagnostic_sets", "edge_candidate_targets", "constant_values", "code_scopes"} {
		var count int
		require.NoError(t, s.db.QueryRowContext(t.Context(), "SELECT COUNT(*) FROM "+table).Scan(&count))
		expected := 0
		if table == "code_scopes" && len(committedScopes) > 0 {
			expected = committedScopes[0]
		}
		require.Equal(t, expected, count, table)
	}
}
