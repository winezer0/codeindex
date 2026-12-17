package graph_sqlite

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/parser/basetypes"
)

func TestCompactValueFlowDiagnosticDetailsPersistsGapCodesAndCollectsPayloads(t *testing.T) {
	path := filepath.Join(t.TempDir(), "diagnostics.sqlite")
	store, err := Open(path)
	require.NoError(t, err)
	targetScope := registerCompactionScope(t, store, "target")
	otherScope := registerCompactionScope(t, store, "other")
	makeNode := func(value scope.CodeScope, name, file string) *basetypes.Node {
		node := &basetypes.Node{
			Kind: basetypes.KindFunction, Name: name, FilePath: file, Language: basetypes.LanguageGo,
			WorkspaceID: value.WorkspaceID, RepoPrefix: value.RepoPrefix, ProjectID: value.ProjectID, ScopeID: value.ScopeID,
			Meta: map[string]any{
				basetypes.MetaValueFlowDiagnostics: []basetypes.StageDiagnostic{{Code: basetypes.GapValueDefinitionMissing, FilePath: file, Symbol: name, NodeID: "missing", Line: 7, Column: 3, Message: "verbose parser detail"}},
				basetypes.MetaValueFlowGaps:        []string{basetypes.GapValueDefinitionMissing, basetypes.GapValueBindingBudget},
				basetypes.MetaSignature:            "func " + name + "()",
			},
		}
		node.InitNodeID()
		return node
	}
	target := makeNode(targetScope, "target", "target.go")
	other := makeNode(otherScope, "other", "other.go")
	require.NoError(t, store.AddBatchContext(t.Context(), []*basetypes.Node{target, other}, nil))
	var beforeRows, beforeBytes int
	require.NoError(t, store.db.QueryRowContext(t.Context(), `SELECT COUNT(*), COALESCE(SUM(length(payload)), 0) FROM node_diagnostic_sets`).Scan(&beforeRows, &beforeBytes))
	require.Equal(t, 2, beforeRows)
	require.Positive(t, beforeBytes)
	beforeRevision, err := store.ProjectionRevisionContext(t.Context())
	require.NoError(t, err)

	changed, err := store.CompactValueFlowDiagnosticDetailsContext(t.Context(), scope.RepositoryScope{WorkspaceID: targetScope.WorkspaceID, RepoPrefix: targetScope.RepoPrefix})
	require.NoError(t, err)
	require.Equal(t, 1, changed)
	compacted, err := store.GetNodeContext(t.Context(), target.ID)
	require.NoError(t, err)
	require.NotContains(t, compacted.Meta, basetypes.MetaValueFlowDiagnostics)
	require.Equal(t, []string{basetypes.GapValueDefinitionMissing, basetypes.GapValueBindingBudget}, basetypes.ValueFlowGapCodes(compacted))
	require.Equal(t, "func target()", compacted.Meta[basetypes.MetaSignature])
	retained, err := store.GetNodeContext(t.Context(), other.ID)
	require.NoError(t, err)
	require.Contains(t, retained.Meta, basetypes.MetaValueFlowDiagnostics)
	var afterRows, afterBytes int
	require.NoError(t, store.db.QueryRowContext(t.Context(), `SELECT COUNT(*), COALESCE(SUM(length(payload)), 0) FROM node_diagnostic_sets`).Scan(&afterRows, &afterBytes))
	require.Equal(t, 1, afterRows, "shared sidecar payloads should be collected only after their final node reference is removed")
	require.Less(t, afterBytes, beforeBytes)
	afterRevision, err := store.ProjectionRevisionContext(t.Context())
	require.NoError(t, err)
	require.Equal(t, beforeRevision+1, afterRevision)

	changed, err = store.CompactValueFlowDiagnosticDetailsContext(t.Context(), scope.RepositoryScope{WorkspaceID: targetScope.WorkspaceID, RepoPrefix: targetScope.RepoPrefix})
	require.NoError(t, err)
	require.Zero(t, changed)
	noOpRevision, err := store.ProjectionRevisionContext(t.Context())
	require.NoError(t, err)
	require.Equal(t, afterRevision, noOpRevision)
	require.NoError(t, store.Close())

	store, err = Open(path)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, store.Close()) })
	reopened, err := store.GetNodeContext(t.Context(), target.ID)
	require.NoError(t, err)
	require.NotContains(t, reopened.Meta, basetypes.MetaValueFlowDiagnostics)
	require.Equal(t, []string{basetypes.GapValueDefinitionMissing, basetypes.GapValueBindingBudget}, basetypes.ValueFlowGapCodes(reopened))
	retained, err = store.GetNodeContext(t.Context(), other.ID)
	require.NoError(t, err)
	require.Contains(t, retained.Meta, basetypes.MetaValueFlowDiagnostics)
}

func TestCompactValueFlowDiagnosticDetailsValidatesContextAndScope(t *testing.T) {
	store, err := Open(filepath.Join(t.TempDir(), "validation.sqlite"))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, store.Close()) })
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	_, err = store.CompactValueFlowDiagnosticDetailsContext(cancelled, scope.RepositoryScope{WorkspaceID: "workspace", RepoPrefix: "repo"})
	require.ErrorIs(t, err, context.Canceled)
	_, err = store.CompactValueFlowDiagnosticDetailsContext(t.Context(), scope.RepositoryScope{})
	require.Error(t, err)
}

func registerCompactionScope(t *testing.T, store *Store, repo string) scope.CodeScope {
	t.Helper()
	value := scope.CodeScope{WorkspaceID: "workspace-" + repo, RepoPrefix: repo, ProjectID: "."}
	var err error
	value.ScopeID, err = scope.BuildScopeID(value.WorkspaceID, value.RepoPrefix, value.ProjectID)
	require.NoError(t, err)
	require.NoError(t, store.RegisterScopeContext(t.Context(), value))
	return value
}
