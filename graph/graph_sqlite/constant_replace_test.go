package graph_sqlite

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/parser/basetypes"
)

// TestConstantReplaceAndSnapshot verifies file authority, rollback, empty replacement and snapshot readback.
func TestConstantReplaceAndSnapshot(t *testing.T) {
	s, err := Open(":memory:")
	require.NoError(t, err)
	defer s.Close()
	codeScope := testEvictScope("repo")
	node := canonicalSQLiteTestNode(&basetypes.Node{Kind: basetypes.KindConstant, Name: "Value", FilePath: "main.go", ScopeID: codeScope.ScopeID, WorkspaceID: codeScope.WorkspaceID, RepoPrefix: codeScope.RepoPrefix, ProjectID: codeScope.ProjectID})
	require.NoError(t, s.AddNodeContext(t.Context(), node))
	beforeReplace, err := s.ProjectionRevisionContext(t.Context())
	require.NoError(t, err)
	row := graph_store.ConstantValueRow{NodeID: node.ID, FilePath: "./main.go", Value: "old"}
	require.Error(t, s.BulkSetConstantValuesContext(t.Context(), codeScope.ScopeID, []graph_store.ConstantValueRow{{NodeID: "missing", FilePath: "main.go"}}))
	require.ErrorIs(t, s.BulkSetConstantValuesContext(nil, codeScope.ScopeID, []graph_store.ConstantValueRow{row}), graph_store.ErrNilContext)
	require.Error(t, s.BulkSetConstantValuesContext(t.Context(), "", []graph_store.ConstantValueRow{row}))
	require.NoError(t, s.ReplaceConstantValuesContext(t.Context(), codeScope.ScopeID, "main.go", []graph_store.ConstantValueRow{row, row}))
	afterReplace, err := s.ProjectionRevisionContext(t.Context())
	require.NoError(t, err)
	require.Greater(t, afterReplace, beforeReplace)
	snapshot, err := s.SidecarSnapshotContext(t.Context())
	require.NoError(t, err)
	want := row
	want.FilePath = "main.go"
	want.ScopeID = codeScope.ScopeID
	want.WorkspaceID = codeScope.WorkspaceID
	want.RepoPrefix = codeScope.RepoPrefix
	require.Equal(t, graph_store.SidecarSnapshot{ConstantValues: []graph_store.ConstantValueRow{want}}, snapshot)
	for _, tc := range []struct {
		name, scopeID, file string
		rows                []graph_store.ConstantValueRow
	}{
		{"invalid path", codeScope.ScopeID, "../main.go", nil},
		{"empty scope", "", "main.go", nil},
		{"unregistered scope", "missing", "main.go", nil},
		{"wrong replacement file", codeScope.ScopeID, "other.go", []graph_store.ConstantValueRow{row}},
		{"missing node", codeScope.ScopeID, "main.go", []graph_store.ConstantValueRow{{NodeID: "missing", FilePath: "main.go"}}},
		{"conflicting duplicate", codeScope.ScopeID, "main.go", []graph_store.ConstantValueRow{row, {NodeID: node.ID, FilePath: "main.go", Value: "other"}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			require.Error(t, s.ReplaceConstantValuesContext(t.Context(), tc.scopeID, tc.file, tc.rows))
		})
	}
	conflict := row
	conflict.Value = "conflict"
	require.Error(t, s.BulkSetConstantValuesContext(t.Context(), codeScope.ScopeID, []graph_store.ConstantValueRow{row, conflict}))
	got, err := s.SidecarSnapshotContext(t.Context())
	require.NoError(t, err)
	require.Equal(t, snapshot, got)
	afterRejectedReplace, err := s.ProjectionRevisionContext(t.Context())
	require.NoError(t, err)
	require.Equal(t, afterReplace, afterRejectedReplace)
	_, err = s.SidecarSnapshotContext(nil)
	require.ErrorIs(t, err, graph_store.ErrNilContext)
	require.ErrorIs(t, s.ReplaceConstantValuesContext(nil, codeScope.ScopeID, "main.go", nil), graph_store.ErrNilContext)
	row.Value = "new"
	require.NoError(t, s.ReplaceConstantValuesContext(t.Context(), codeScope.ScopeID, "main.go", []graph_store.ConstantValueRow{row}))
	afterUpdate, err := s.ProjectionRevisionContext(t.Context())
	require.NoError(t, err)
	require.Greater(t, afterUpdate, afterReplace)
	values, err := s.ConstantValuesByNodeIDsContext(t.Context(), codeScope.ScopeID, []string{node.ID})
	require.NoError(t, err)
	require.Equal(t, map[string]string{node.ID: "new"}, values)
	require.NoError(t, s.ReplaceConstantValuesContext(t.Context(), codeScope.ScopeID, "main.go", nil))
	afterDelete, err := s.ProjectionRevisionContext(t.Context())
	require.NoError(t, err)
	require.Greater(t, afterDelete, afterUpdate)
	got, err = s.SidecarSnapshotContext(t.Context())
	require.NoError(t, err)
	require.Equal(t, []graph_store.ConstantValueRow{}, got.ConstantValues)
	scopes, err := s.ListScopesContext(t.Context(), scope.ScopeFilter{WorkspaceID: codeScope.WorkspaceID, RepoPrefix: codeScope.RepoPrefix, ProjectID: codeScope.ProjectID})
	require.NoError(t, err)
	require.Len(t, scopes, 1)
	require.Equal(t, codeScope.ScopeID, scopes[0].ScopeID)
	_, err = s.ListScopesContext(nil, scope.ScopeFilter{})
	require.ErrorIs(t, err, graph_store.ErrNilContext)
	require.Equal(t, "sqlite", s.BackendName())
	_, err = s.AcquireResolution(nil)
	require.ErrorIs(t, err, graph_store.ErrNilContext)
	release, err := s.AcquireResolution(t.Context())
	require.NoError(t, err)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	_, err = s.AcquireResolution(ctx)
	require.ErrorIs(t, err, context.Canceled)
	release()
	_, err = s.SidecarSnapshotContext(ctx)
	require.ErrorIs(t, err, context.Canceled)
}

// TestAccessScopeCodecRejectsMalformedInput covers empty, typed and corrupted access boundaries.
func TestAccessScopeCodecRejectsMalformedInput(t *testing.T) {
	value, err := decodeAccessScopes(nil)
	require.NoError(t, err)
	require.Nil(t, value)
	value, err = decodeAccessScopes([]byte(`[]`))
	require.NoError(t, err)
	require.Equal(t, []basetypes.AccessScopeFact{}, value)
	_, err = decodeAccessScopes([]byte(`{`))
	require.EqualError(t, err, "decode access boundaries: unexpected end of JSON input")
}

// TestConstantIntegrityRejectsOrphans detects malformed rows even when injected outside the store API.
func TestConstantIntegrityRejectsOrphans(t *testing.T) {
	s, err := Open(":memory:")
	require.NoError(t, err)
	defer s.Close()
	codeScope := testEvictScope("repo")
	require.NoError(t, s.RegisterScopeContext(t.Context(), codeScope))
	_, err = s.db.Exec(`INSERT INTO constant_values(scope_id,node_id,file_path,value) VALUES (?,?,?,?)`, codeScope.ScopeID, "missing", "main.go", "value")
	require.NoError(t, err)
	require.EqualError(t, s.ValidateScopeIntegrityContext(t.Context()), "table constant_values contains invalid scope reference \""+codeScope.ScopeID+"\"; rebuild required")
}
