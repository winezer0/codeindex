package graph_sqlite

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/parser/basetypes"
)

func TestScopedBatchRollsBackImplicitScopeRegistration(t *testing.T) {
	s, err := Open(":memory:")
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, s.Close()) })
	scopeID, err := scope.BuildScopeID("workspace", "repo", ".")
	require.NoError(t, err)
	node := canonicalSQLiteTestNode(&basetypes.Node{
		Kind: basetypes.KindFunction, Name: "Run", ScopeID: scopeID,
		WorkspaceID: "workspace", RepoPrefix: "repo", ProjectID: ".",
		Meta: map[string]any{"invalid": make(chan struct{})},
	})
	require.Error(t, s.AddNodeContext(context.Background(), node))
	_, found, err := s.GetScopeContext(context.Background(), scopeID)
	require.NoError(t, err)
	require.False(t, found)
	require.NoError(t, s.AddNodeContext(context.Background(), &basetypes.Node{ID: "legacy", Kind: basetypes.KindFunction}))
}

func TestResolvedTargetMutationRejectsScopedTransitionAfterUnscopedWrite(t *testing.T) {
	s, err := Open(":memory:")
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, s.Close()) })
	require.NoError(t, s.AddNodeContext(context.Background(), &basetypes.Node{ID: "legacy", Kind: basetypes.KindFunction}))
	scopeID, err := scope.BuildScopeID("workspace", "repo", ".")
	require.NoError(t, err)
	node := canonicalSQLiteTestNode(&basetypes.Node{
		Kind: basetypes.KindFunction, Name: "Target", ScopeID: scopeID,
		WorkspaceID: "workspace", RepoPrefix: "repo", ProjectID: ".",
	})
	unresolved := (basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "Target", ScopeID: scopeID}).ToNodeID()
	_, err = s.EnsureResolvedTargetAndRetargetEdgeContext(context.Background(), node, &basetypes.Edge{
		From: node.ID, To: unresolved, Kind: basetypes.EdgeCalls,
	})
	require.ErrorContains(t, err, "cannot enable scoped mode")
}

func TestShadowLoadPublishesAndEnforcesPersistentMode(t *testing.T) {
	t.Run("scoped", func(t *testing.T) {
		s, err := Open(":memory:")
		require.NoError(t, err)
		t.Cleanup(func() { require.NoError(t, s.Close()) })
		scopeID, err := scope.BuildScopeID("workspace", "repo", ".")
		require.NoError(t, err)
		node := canonicalSQLiteTestNode(&basetypes.Node{
			Kind: basetypes.KindFunction, Name: "Run", ScopeID: scopeID,
			WorkspaceID: "workspace", RepoPrefix: "repo", ProjectID: ".",
		})
		before, err := s.ProjectionRevisionContext(context.Background())
		require.NoError(t, err)
		require.NoError(t, s.BeginShadowLoadContext(context.Background()))
		require.NoError(t, s.AddShadowBatchContext(context.Background(), []*basetypes.Node{node}, nil))
		require.NoError(t, s.FinishShadowLoadContext(context.Background()))
		after, err := s.ProjectionRevisionContext(context.Background())
		require.NoError(t, err)
		require.Equal(t, before+1, after)
		require.ErrorContains(t, s.AddNodeContext(context.Background(), &basetypes.Node{ID: "legacy", Kind: basetypes.KindFunction}), "scope ID is required")
	})

	t.Run("abort does not advance revision", func(t *testing.T) {
		s, err := Open(":memory:")
		require.NoError(t, err)
		t.Cleanup(func() { require.NoError(t, s.Close()) })
		before, err := s.ProjectionRevisionContext(context.Background())
		require.NoError(t, err)
		require.NoError(t, s.BeginShadowLoadContext(context.Background()))
		require.NoError(t, s.AddShadowBatchContext(context.Background(), []*basetypes.Node{{ID: "temporary", Kind: basetypes.KindFunction}}, nil))
		require.NoError(t, s.AbortShadowLoadContext(context.Background()))
		after, err := s.ProjectionRevisionContext(context.Background())
		require.NoError(t, err)
		require.Equal(t, before, after)
	})

	for _, test := range []struct {
		name  string
		write func(*Store, scope.CodeScope) error
	}{
		{name: "import bindings", write: func(s *Store, codeScope scope.CodeScope) error {
			binding := completeTestImportBindings([]graph_store.ImportBinding{{
				WorkspaceID: codeScope.WorkspaceID, ScopeID: codeScope.ScopeID,
				RepoPrefix: codeScope.RepoPrefix, ProjectID: codeScope.ProjectID,
				FilePath: "main.go", Language: basetypes.LanguageGo, ImportPath: "example/pkg",
				LocalName: "pkg", BindingKind: basetypes.ImportBindingKindPackage,
			}})[0]
			return s.AddShadowImportBindingsContext(context.Background(), []graph_store.ImportBinding{binding})
		}},
		{name: "metadata", write: func(s *Store, codeScope scope.CodeScope) error {
			return s.AddShadowMetadataContext(context.Background(), nil, graph_store.RepoIndexState{
				ScopeID: codeScope.ScopeID, WorkspaceID: codeScope.WorkspaceID,
				RepoPrefix: codeScope.RepoPrefix, ProjectID: codeScope.ProjectID,
			})
		}},
	} {
		t.Run("unscoped rejects "+test.name, func(t *testing.T) {
			s, err := Open(":memory:")
			require.NoError(t, err)
			t.Cleanup(func() { require.NoError(t, s.Close()) })
			require.NoError(t, s.AddNodeContext(context.Background(), &basetypes.Node{ID: "legacy", Kind: basetypes.KindFunction}))
			codeScope := scope.CodeScope{WorkspaceID: "workspace", RepoPrefix: "repo", ProjectID: "."}
			codeScope.ScopeID, err = scope.BuildScopeID(codeScope.WorkspaceID, codeScope.RepoPrefix, codeScope.ProjectID)
			require.NoError(t, err)
			require.NoError(t, s.BeginShadowLoadContext(context.Background()))
			require.ErrorContains(t, test.write(s, codeScope), "cannot enable scoped mode")
			require.NoError(t, s.AbortShadowLoadContext(context.Background()))
		})
	}

	t.Run("unscoped rejects scoped batch", func(t *testing.T) {
		s, err := Open(":memory:")
		require.NoError(t, err)
		t.Cleanup(func() { require.NoError(t, s.Close()) })
		require.NoError(t, s.AddNodeContext(context.Background(), &basetypes.Node{ID: "legacy", Kind: basetypes.KindFunction}))
		scopeID, err := scope.BuildScopeID("workspace", "repo", ".")
		require.NoError(t, err)
		node := canonicalSQLiteTestNode(&basetypes.Node{
			Kind: basetypes.KindFunction, Name: "Run", ScopeID: scopeID,
			WorkspaceID: "workspace", RepoPrefix: "repo", ProjectID: ".",
		})
		require.NoError(t, s.BeginShadowLoadContext(context.Background()))
		require.ErrorContains(t, s.AddShadowBatchContext(context.Background(), []*basetypes.Node{node}, nil), "cannot enable scoped mode")
		require.NoError(t, s.AbortShadowLoadContext(context.Background()))
	})
}

func TestShadowSidecarsEnforceScopedMode(t *testing.T) {
	codeScope := scope.CodeScope{WorkspaceID: "workspace", RepoPrefix: "repo", ProjectID: "."}
	var err error
	codeScope.ScopeID, err = scope.BuildScopeID(codeScope.WorkspaceID, codeScope.RepoPrefix, codeScope.ProjectID)
	require.NoError(t, err)

	t.Run("registered scope commits", func(t *testing.T) {
		s, err := Open(":memory:")
		require.NoError(t, err)
		t.Cleanup(func() { require.NoError(t, s.Close()) })
		node := canonicalSQLiteTestNode(&basetypes.Node{
			Kind: basetypes.KindConstant, Name: "Value", ScopeID: codeScope.ScopeID,
			WorkspaceID: codeScope.WorkspaceID, RepoPrefix: codeScope.RepoPrefix, ProjectID: codeScope.ProjectID,
		})
		require.NoError(t, s.BeginShadowLoadContext(context.Background()))
		require.NoError(t, s.AddShadowBatchContext(context.Background(), []*basetypes.Node{node}, nil))
		require.NoError(t, s.AddShadowSidecarsContext(context.Background(), graph_store.SidecarSnapshot{
			ConstantValues: []graph_store.ConstantValueRow{{
				ScopeID: codeScope.ScopeID, WorkspaceID: codeScope.WorkspaceID,
				RepoPrefix: codeScope.RepoPrefix, NodeID: node.ID, FilePath: "./main.go", Value: "1",
			}},
			RefFacts: []graph_store.RefFact{{
				ScopeID: codeScope.ScopeID, WorkspaceID: codeScope.WorkspaceID,
				RepoPrefix: codeScope.RepoPrefix, FromID: node.ID, ToID: node.ID,
				Kind: string(basetypes.EdgeReferences), FilePath: "./main.go",
			}},
		}))
		require.NoError(t, s.FinishShadowLoadContext(context.Background()))
		require.NoError(t, s.ValidateScopeIntegrityContext(context.Background()))
		var constantPath, refPath string
		require.NoError(t, s.db.QueryRow(`SELECT file_path FROM constant_values`).Scan(&constantPath))
		require.NoError(t, s.db.QueryRow(`SELECT file_path FROM ref_facts`).Scan(&refPath))
		require.Equal(t, "main.go", constantPath)
		require.Equal(t, "main.go", refPath)
		require.ErrorContains(t, s.AddNodeContext(context.Background(), &basetypes.Node{ID: "legacy", Kind: basetypes.KindFunction}), "scope ID is required")
	})

	t.Run("invalid path rolls back", func(t *testing.T) {
		s, err := Open(":memory:")
		require.NoError(t, err)
		t.Cleanup(func() { require.NoError(t, s.Close()) })
		require.NoError(t, s.RegisterScopeContext(context.Background(), codeScope))
		require.NoError(t, s.BeginShadowLoadContext(context.Background()))
		err = s.AddShadowSidecarsContext(context.Background(), graph_store.SidecarSnapshot{
			ConstantValues: []graph_store.ConstantValueRow{{
				ScopeID: codeScope.ScopeID, WorkspaceID: codeScope.WorkspaceID,
				RepoPrefix: codeScope.RepoPrefix, FilePath: "../main.go",
			}},
		})
		require.ErrorContains(t, err, "constant value file path")
		require.Error(t, s.FinishShadowLoadContext(context.Background()))
		var count int
		require.NoError(t, s.db.QueryRow(`SELECT COUNT(*) FROM constant_values`).Scan(&count))
		require.Zero(t, count)
	})

	t.Run("unscoped facts reject sidecars", func(t *testing.T) {
		s, err := Open(":memory:")
		require.NoError(t, err)
		t.Cleanup(func() { require.NoError(t, s.Close()) })
		require.NoError(t, s.AddNodeContext(context.Background(), &basetypes.Node{ID: "legacy", Kind: basetypes.KindFunction}))
		require.NoError(t, s.BeginShadowLoadContext(context.Background()))
		err = s.AddShadowSidecarsContext(context.Background(), graph_store.SidecarSnapshot{
			ConstantValues: []graph_store.ConstantValueRow{{
				ScopeID: codeScope.ScopeID, WorkspaceID: codeScope.WorkspaceID, RepoPrefix: codeScope.RepoPrefix,
			}},
		})
		require.ErrorContains(t, err, "cannot enable scoped mode")
		require.Error(t, s.FinishShadowLoadContext(context.Background()))
		require.False(t, s.shadowScoped)
		require.False(t, s.shadowUnscoped)
	})

	for _, test := range []struct {
		name string
		row  graph_store.ConstantValueRow
		want string
	}{
		{name: "missing scope", row: graph_store.ConstantValueRow{FilePath: "main.go"}, want: "scope ID is required"},
		{name: "unregistered scope", row: graph_store.ConstantValueRow{
			ScopeID: codeScope.ScopeID, WorkspaceID: codeScope.WorkspaceID, RepoPrefix: codeScope.RepoPrefix, FilePath: "main.go",
		}, want: "is not registered"},
		{name: "mismatched tuple", row: graph_store.ConstantValueRow{
			ScopeID: codeScope.ScopeID, WorkspaceID: "other", RepoPrefix: codeScope.RepoPrefix, FilePath: "main.go",
		}, want: "identity tuple does not match"},
	} {
		t.Run(test.name, func(t *testing.T) {
			s, err := Open(":memory:")
			require.NoError(t, err)
			t.Cleanup(func() { require.NoError(t, s.Close()) })
			if test.name == "mismatched tuple" {
				require.NoError(t, s.RegisterScopeContext(context.Background(), codeScope))
			}
			require.NoError(t, s.BeginShadowLoadContext(context.Background()))
			err = s.AddShadowSidecarsContext(context.Background(), graph_store.SidecarSnapshot{
				ConstantValues: []graph_store.ConstantValueRow{test.row},
			})
			require.ErrorContains(t, err, test.want)
			require.Error(t, s.FinishShadowLoadContext(context.Background()))
			require.False(t, s.shadowScoped)
			require.False(t, s.shadowUnscoped)
		})
	}
}

// TestValidateScopeIntegrityRejectsIncompleteImportBindingIdentity verifies corrupt rows fail fast.
func TestValidateScopeIntegrityRejectsIncompleteImportBindingIdentity(t *testing.T) {
	tests := map[string]string{
		"empty source":    `UPDATE import_bindings SET resolution_source = ''`,
		"blank source":    `UPDATE import_bindings SET resolution_source = '   '`,
		"tab source":      `UPDATE import_bindings SET resolution_source = char(9)`,
		"newline source":  `UPDATE import_bindings SET resolution_source = char(10)`,
		"unicode source":  `UPDATE import_bindings SET resolution_source = char(160)`,
		"empty site ID":   `UPDATE import_bindings SET import_site_id = ''`,
		"blank site ID":   `UPDATE import_bindings SET import_site_id = '   '`,
		"unicode site ID": `UPDATE import_bindings SET import_site_id = char(160)`,
	}
	for name, update := range tests {
		t.Run(name, func(t *testing.T) {
			s, err := Open(":memory:")
			require.NoError(t, err)
			t.Cleanup(func() { require.NoError(t, s.Close()) })
			codeScope := scope.CodeScope{WorkspaceID: "workspace", RepoPrefix: "repo", ProjectID: "."}
			codeScope.ScopeID, err = scope.BuildScopeID(codeScope.WorkspaceID, codeScope.RepoPrefix, codeScope.ProjectID)
			require.NoError(t, err)
			binding := completeTestImportBindings([]graph_store.ImportBinding{{
				FilePath: "main.go", Language: basetypes.LanguageGo, ImportPath: "example/pkg",
				LocalName: "pkg", BindingKind: basetypes.ImportBindingKindPackage,
			}})[0]
			require.NoError(t, s.ReplaceImportBindingsInScopeContext(context.Background(), codeScope, binding.FilePath, []graph_store.ImportBinding{binding}))
			_, err = s.db.Exec(update)
			require.NoError(t, err)
			require.ErrorContains(t, s.ValidateScopeIntegrityContext(context.Background()), "identity is incomplete; rebuild required")
		})
	}
}
