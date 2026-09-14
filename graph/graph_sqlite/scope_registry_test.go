package graph_sqlite

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_store"
	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/parser/basetypes"
)

func canonicalSQLiteTestNode(node *basetypes.Node) *basetypes.Node {
	if node != nil {
		node.InitNodeID()
	}
	return node
}

func TestValidateScopeIntegrityRejectsCandidateIndexMismatch(t *testing.T) {
	databasePath := filepath.Join(t.TempDir(), "candidate-integrity.sqlite")
	s, err := Open(databasePath)
	require.NoError(t, err)
	codeScope := scope.CodeScope{WorkspaceID: "workspace", RepoPrefix: "repo", ProjectID: "project"}
	codeScope.ScopeID, err = scope.BuildScopeID(codeScope.WorkspaceID, codeScope.RepoPrefix, codeScope.ProjectID)
	require.NoError(t, err)
	binding := graph_store.ImportBinding{ScopeID: codeScope.ScopeID, ProjectID: codeScope.ProjectID, WorkspaceID: codeScope.WorkspaceID, RepoPrefix: codeScope.RepoPrefix, FilePath: "main.go", Language: basetypes.LanguageGo, ImportPath: "pkg", LocalName: "pkg", BindingKind: basetypes.ImportBindingKindPackage, CandidateUnitIDs: []string{"unit-a", "unit-b"}, ResolutionState: basetypes.ResolutionAmbiguous}
	require.NoError(t, s.ReplaceImportBindingsInScopeContext(context.Background(), codeScope, binding.FilePath, completeTestImportBindings([]graph_store.ImportBinding{binding})))
	require.NoError(t, s.ValidateScopeIntegrityContext(context.Background()))
	_, err = s.db.Exec(`DELETE FROM import_binding_unit_candidates WHERE unit_id='unit-b'`)
	require.NoError(t, err)
	require.ErrorContains(t, s.ValidateScopeIntegrityContext(context.Background()), "candidate index is inconsistent")
	require.NoError(t, s.Close())
	fastStore, err := Open(databasePath)
	require.NoError(t, err)
	require.NoError(t, fastStore.Close())
	_, err = OpenValidated(databasePath)
	require.ErrorContains(t, err, "candidate index is inconsistent")
}

func TestScopedModeRejectsTransitionAfterUnscopedWrites(t *testing.T) {
	for _, test := range []struct {
		name  string
		write func(*Store) error
	}{
		{name: "node", write: func(s *Store) error {
			return s.AddNodeContext(context.Background(), &basetypes.Node{ID: "legacy", Kind: basetypes.KindFunction})
		}},
		{name: "edge", write: func(s *Store) error {
			return s.AddEdgeContext(context.Background(), &basetypes.Edge{From: "from", To: "to", Kind: basetypes.EdgeCalls})
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			s, err := Open(":memory:")
			require.NoError(t, err)
			t.Cleanup(func() { require.NoError(t, s.Close()) })
			require.NoError(t, test.write(s))
			codeScope := scope.CodeScope{WorkspaceID: "workspace", RepoPrefix: "repo", ProjectID: "."}
			codeScope.ScopeID, err = scope.BuildScopeID(codeScope.WorkspaceID, codeScope.RepoPrefix, codeScope.ProjectID)
			require.NoError(t, err)
			require.ErrorContains(t, s.RegisterScopeContext(context.Background(), codeScope), "cannot enable scoped mode")
		})
	}
}

func TestValidateScopeIntegrityRejectsInvalidRegisteredScope(t *testing.T) {
	s, err := Open(":memory:")
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, s.Close()) })
	codeScope := scope.CodeScope{WorkspaceID: "workspace", RepoPrefix: "repo", ProjectID: "."}
	codeScope.ScopeID, err = scope.BuildScopeID(codeScope.WorkspaceID, codeScope.RepoPrefix, codeScope.ProjectID)
	require.NoError(t, err)
	require.NoError(t, s.RegisterScopeContext(context.Background(), codeScope))
	_, err = s.db.Exec(`UPDATE code_scopes SET project_id='other'`)
	require.NoError(t, err)
	require.ErrorContains(t, s.ValidateScopeIntegrityContext(context.Background()), "scope registry contains invalid scope")
}

func TestValidateScopeIntegrityRejectsScopedTableTupleMismatch(t *testing.T) {
	tests := map[string]string{
		"file_mtimes":      `INSERT INTO file_mtimes(scope_id,repo_prefix,file_path,mtime_ns) VALUES (?,?,?,1)`,
		"repo_index_state": `INSERT INTO repo_index_state(scope_id,workspace_id,repo_prefix,project_id) VALUES (?,?,?,?)`,
		"constant_values":  `INSERT INTO constant_values(scope_id,node_id,workspace_id,repo_prefix) VALUES (?,'node',?,?)`,
		"ref_facts":        `INSERT INTO ref_facts(scope_id,workspace_id,repo_prefix,from_id,to_id,kind) VALUES (?,?,?,'from','to','references')`,
	}
	for tableName, insert := range tests {
		t.Run(tableName, func(t *testing.T) {
			s, err := Open(":memory:")
			require.NoError(t, err)
			t.Cleanup(func() { require.NoError(t, s.Close()) })
			codeScope := scope.CodeScope{WorkspaceID: "workspace", RepoPrefix: "repo", ProjectID: "."}
			codeScope.ScopeID, err = scope.BuildScopeID(codeScope.WorkspaceID, codeScope.RepoPrefix, codeScope.ProjectID)
			require.NoError(t, err)
			require.NoError(t, s.RegisterScopeContext(context.Background(), codeScope))
			args := []any{codeScope.ScopeID, "wrong-workspace", "wrong-repo"}
			if tableName == "file_mtimes" {
				args = []any{codeScope.ScopeID, "wrong-repo", "main.go"}
			}
			if tableName == "repo_index_state" {
				args = append(args, "wrong-project")
			}
			_, err = s.db.Exec(insert, args...)
			require.NoError(t, err)
			require.ErrorContains(t, s.ValidateScopeIntegrityContext(context.Background()), "table "+tableName+" contains invalid scope reference")
		})
	}
}

func TestValidateScopeIntegrityRejectsPrimaryFactTupleMismatch(t *testing.T) {
	t.Run("nodes", func(t *testing.T) {
		s, err := Open(":memory:")
		require.NoError(t, err)
		t.Cleanup(func() { require.NoError(t, s.Close()) })
		codeScope := scope.CodeScope{WorkspaceID: "workspace", RepoPrefix: "repo", ProjectID: "."}
		codeScope.ScopeID, err = scope.BuildScopeID(codeScope.WorkspaceID, codeScope.RepoPrefix, codeScope.ProjectID)
		require.NoError(t, err)
		node := canonicalSQLiteTestNode(&basetypes.Node{
			Kind: basetypes.KindFunction, Name: "Run", ScopeID: codeScope.ScopeID,
			WorkspaceID: codeScope.WorkspaceID, RepoPrefix: codeScope.RepoPrefix, ProjectID: codeScope.ProjectID,
		})
		require.NoError(t, s.AddNodeContext(context.Background(), node))
		_, err = s.db.Exec(`UPDATE nodes SET workspace_id='wrong'`)
		require.NoError(t, err)
		require.ErrorContains(t, s.ValidateScopeIntegrityContext(context.Background()), "table nodes contains invalid scope reference")
	})

	t.Run("import bindings and candidates", func(t *testing.T) {
		tests := map[string]string{
			"import_bindings":                `UPDATE import_bindings SET repo_prefix='wrong'`,
			"import_binding_unit_candidates": `UPDATE import_binding_unit_candidates SET project_id='wrong'`,
		}
		for tableName, update := range tests {
			t.Run(tableName, func(t *testing.T) {
				s, err := Open(":memory:")
				require.NoError(t, err)
				t.Cleanup(func() { require.NoError(t, s.Close()) })
				codeScope := scope.CodeScope{WorkspaceID: "workspace", RepoPrefix: "repo", ProjectID: "."}
				codeScope.ScopeID, err = scope.BuildScopeID(codeScope.WorkspaceID, codeScope.RepoPrefix, codeScope.ProjectID)
				require.NoError(t, err)
				binding := completeTestImportBindings([]graph_store.ImportBinding{{
					FilePath: "main.go", Language: basetypes.LanguageGo, ImportPath: "example/pkg",
					LocalName: "pkg", BindingKind: basetypes.ImportBindingKindPackage,
					CandidateUnitIDs: []string{"unit-a", "unit-b"}, ResolutionState: basetypes.ResolutionAmbiguous,
				}})[0]
				require.NoError(t, s.ReplaceImportBindingsInScopeContext(context.Background(), codeScope, binding.FilePath, []graph_store.ImportBinding{binding}))
				_, err = s.db.Exec(update)
				require.NoError(t, err)
				require.ErrorContains(t, s.ValidateScopeIntegrityContext(context.Background()), "table "+tableName+" contains invalid scope reference")
			})
		}
	})
}

// TestOpenAcceptsEntirelyUnscopedCurrentDatabase verifies the generic store mode remains stable.
func TestOpenAcceptsEntirelyUnscopedCurrentDatabase(t *testing.T) {
	path := filepath.Join(t.TempDir(), "unscoped.sqlite")
	s, err := Open(path)
	require.NoError(t, err)
	require.NoError(t, s.AddNodeContext(context.Background(), &basetypes.Node{ID: "legacy", Kind: basetypes.KindFunction, Name: "legacy"}))
	require.NoError(t, s.Close())
	s, err = Open(path)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, s.Close()) })
	node, err := s.GetNodeContext(context.Background(), "legacy")
	require.NoError(t, err)
	require.NotNil(t, node)
}

func TestImportBindingUnitFilterUsesBothIndexes(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "candidate-plan.sqlite"))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, s.Close()) })
	rows, err := s.db.Query(`EXPLAIN QUERY PLAN SELECT b.* FROM import_bindings b JOIN (
		SELECT scope_id,project_id,file_path,start_line,start_col,binding_ordinal FROM import_bindings
		WHERE scope_id=? AND project_id=? AND target_unit_id<>'' AND target_unit_id=? UNION
		SELECT scope_id,project_id,file_path,start_line,start_col,binding_ordinal FROM import_binding_unit_candidates
		WHERE scope_id=? AND project_id=? AND unit_id=?
	) matched USING(scope_id,project_id,file_path,start_line,start_col,binding_ordinal)`, "scope", "project", "unit", "scope", "project", "unit")
	require.NoError(t, err)
	defer rows.Close()
	details := make([]string, 0)
	for rows.Next() {
		var id, parent, unused int
		var detail string
		require.NoError(t, rows.Scan(&id, &parent, &unused, &detail))
		details = append(details, detail)
	}
	require.NoError(t, rows.Err())
	plan := strings.Join(details, "\n")
	require.Contains(t, plan, "import_bindings_by_target_unit")
	require.Contains(t, plan, "import_binding_candidates_by_unit")
}
func TestScopedEdgeEndpointContractKeepsUnresolvedTargetsOutOfNodes(t *testing.T) {
	s, err := Open(":memory:")
	require.NoError(t, err)
	defer s.Close()
	ctx := context.Background()
	scopeID, err := scope.BuildScopeID("ws", "repo", ".")
	require.NoError(t, err)
	source := canonicalSQLiteTestNode(&basetypes.Node{
		Kind: basetypes.KindFunction, Name: "Caller", FilePath: "main.go",
		StartLine: 1, StartCol: 1, ScopeID: scopeID,
		WorkspaceID: "ws", RepoPrefix: "repo", ProjectID: ".",
	})
	require.NoError(t, s.AddNodeContext(ctx, source))
	unresolved := (basetypes.ToNode{
		NodeKind: basetypes.KindFunction, Name: "Missing", ScopeID: scopeID,
	}).ToNodeID()
	require.True(t, basetypes.IsCanonicalUnresolvedTarget(unresolved))
	require.NoError(t, s.AddEdgeContext(ctx, &basetypes.Edge{
		From: source.ID, To: unresolved, Kind: basetypes.EdgeCalls,
	}))
	edges, err := s.EdgesWithUnresolvedTargetContext(ctx)
	require.NoError(t, err)
	require.Len(t, edges, 1)
	require.Equal(t, unresolved, edges[0].To)
	node, err := s.GetNodeContext(ctx, unresolved)
	require.NoError(t, err)
	require.Nil(t, node)
	count, err := s.NodeCountContext(ctx)
	require.NoError(t, err)
	require.Equal(t, 1, count)
	err = s.AddEdgeContext(ctx, &basetypes.Edge{From: unresolved, To: unresolved, Kind: basetypes.EdgeCalls})
	require.ErrorIs(t, err, graph_store.ErrPersistedEdgeEndpoint)
	badNode := &basetypes.Node{ID: unresolved, Kind: basetypes.KindFunction, Name: "Missing", ScopeID: scopeID}
	err = s.AddNodeContext(ctx, badNode)
	require.ErrorIs(t, err, graph_store.ErrPersistedNodeUnresolved)
}
func TestScopedEdgeEndpointContractAllowsUnscopedUnresolvedModule(t *testing.T) {
	s, err := Open(":memory:")
	require.NoError(t, err)
	defer s.Close()
	ctx := context.Background()
	scopeID, err := scope.BuildScopeID("ws", "repo", ".")
	require.NoError(t, err)
	source := canonicalSQLiteTestNode(&basetypes.Node{
		Kind: basetypes.KindFile, Name: "main.go", FilePath: "main.go",
		StartLine: 4, StartCol: 1, ScopeID: scopeID,
		WorkspaceID: "ws", RepoPrefix: "repo", ProjectID: ".",
	})
	require.NoError(t, s.AddNodeContext(ctx, source))
	unresolved := (basetypes.ToNode{
		NodeKind: basetypes.KindModule, Name: "yaml.v3", PkgName: "gopkg.in/yaml.v3",
		Language: basetypes.LanguageGo, Version: "v3.0.1",
	}).ToNodeID()
	require.True(t, basetypes.IsCanonicalUnresolvedTarget(unresolved))
	require.NoError(t, s.AddEdgeContext(ctx, &basetypes.Edge{
		From: source.ID, To: unresolved, Kind: basetypes.EdgeDependsOnModule,
		SourceFile: source.FilePath, Line: source.StartLine,
	}))
	edges, err := s.EdgesWithUnresolvedTargetContext(ctx)
	require.NoError(t, err)
	require.Len(t, edges, 1)
	require.Equal(t, unresolved, edges[0].To)
	require.Nil(t, graph_testutil.Node(t, ctx, s, unresolved))
}
func TestNodeWriteRegistersScope(t *testing.T) {
	s, err := Open(":memory:")
	require.NoError(t, err)
	defer s.Close()
	scopeID, err := scope.BuildScopeID("ws", "repo", "services/api")
	require.NoError(t, err)
	value := scope.CodeScope{ScopeID: scopeID, WorkspaceID: "ws", RepoPrefix: "repo", ProjectID: "services/api", IdentityVersion: scope.IdentityVersion}
	ctx := context.Background()
	require.NoError(t, s.AddNodeContext(ctx, canonicalSQLiteTestNode(&basetypes.Node{Kind: basetypes.KindFunction, Name: "Run", ScopeID: value.ScopeID, WorkspaceID: value.WorkspaceID, RepoPrefix: value.RepoPrefix, ProjectID: value.ProjectID})))
	got, found, err := s.GetScopeContext(ctx, value.ScopeID)
	require.NoError(t, err)
	require.True(t, found)
	require.Equal(t, value, got)
}
func TestValidateScopeIntegrityRejectsMissingNodeScope(t *testing.T) {
	s, err := Open(":memory:")
	require.NoError(t, err)
	defer s.Close()
	ctx := context.Background()
	scopeID, err := scope.BuildScopeID("ws", "repo", ".")
	require.NoError(t, err)
	require.NoError(t, s.AddNodeContext(ctx, canonicalSQLiteTestNode(&basetypes.Node{
		Kind: basetypes.KindFunction, ScopeID: scopeID,
		WorkspaceID: "ws", RepoPrefix: "repo", ProjectID: ".",
	})))
	_, err = s.db.ExecContext(ctx, `DELETE FROM code_scopes WHERE scope_id = ?`, scopeID)
	require.NoError(t, err)
	require.ErrorContains(t, s.ValidateScopeIntegrityContext(ctx), `table nodes contains invalid scope reference "`+scopeID+`"; rebuild required`)
}
func TestNodeWriteRejectsUnscopedAfterScopedWrite(t *testing.T) {
	s, err := Open(":memory:")
	require.NoError(t, err)
	defer s.Close()
	ctx := context.Background()
	scopeID, err := scope.BuildScopeID("ws", "repo", ".")
	require.NoError(t, err)
	require.NoError(t, s.AddNodeContext(ctx, canonicalSQLiteTestNode(&basetypes.Node{
		Kind: basetypes.KindFunction, ScopeID: scopeID,
		WorkspaceID: "ws", RepoPrefix: "repo", ProjectID: ".",
	})))
	err = s.AddNodeContext(ctx, &basetypes.Node{ID: "unscoped", Kind: basetypes.KindFunction, WorkspaceID: "ws"})
	require.ErrorContains(t, err, "scope ID is required")
}
func TestNodeWriteRejectsMismatchedCanonicalScope(t *testing.T) {
	s, err := Open(":memory:")
	require.NoError(t, err)
	defer s.Close()
	ctx := context.Background()
	scopeID, err := scope.BuildScopeID("ws", "repo", ".")
	require.NoError(t, err)
	id := basetypes.ToNode{
		NodeKind: basetypes.KindFunction, Name: "Run", FilePath: "main.go",
		StartLine: 1, StartCol: 1, ScopeID: "other-scope", IsResolved: true,
	}.ToNodeID()
	err = s.AddNodeContext(ctx, &basetypes.Node{
		ID: id, Kind: basetypes.KindFunction, Name: "Run", FilePath: "main.go",
		ScopeID: scopeID, WorkspaceID: "ws", RepoPrefix: "repo", ProjectID: ".",
	})
	require.ErrorIs(t, err, graph_store.ErrNodeIdentityScope)
}
