package graph_sqlite_test

import (
	"context"
	"github.com/winezer0/parser/basetypes"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_sqlite"
	"github.com/winezer0/codeindex/graph/graph_store"
)

func openConstValStore(t *testing.T) *graph_sqlite.Store {
	t.Helper()
	s, err := graph_sqlite.Open(filepath.Join(t.TempDir(), "cv.sqlite"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = s.Close() })
	return s
}
func TestConstantValues_Roundtrip(t *testing.T) {
	s := openConstValStore(t)
	scopeID := registerSQLiteTestScope(t, s, "constants").ScopeID
	rows := []graph_store.ConstantValueRow{
		{NodeID: testConstantID(scopeID, "ChargeCardActivity", "a.go"), FilePath: "a.go", Value: "ChargeCard"},
		{NodeID: testConstantID(scopeID, "RefundActivity", "a.go"), FilePath: "a.go", Value: "Refund"},
	}
	require.NoError(t, setTestConstantValues(t, s, context.Background(), scopeID, rows))
	got, err := s.ConstantValuesByNodeIDsContext(context.Background(), scopeID, []string{testConstantID(scopeID, "ChargeCardActivity", "a.go"), testConstantID(scopeID, "RefundActivity", "a.go"), "missing"})
	require.NoError(t, err)
	assert.Equal(t, "ChargeCard", got[testConstantID(scopeID, "ChargeCardActivity", "a.go")])
	assert.Equal(t, "Refund", got[testConstantID(scopeID, "RefundActivity", "a.go")])
	_, ok := got["missing"]
	assert.False(t, ok)
}
func TestConstantValues_DeleteByFile(t *testing.T) {
	s := openConstValStore(t)
	scopeID := registerSQLiteTestScope(t, s, "constants").ScopeID
	require.NoError(t, setTestConstantValues(t, s, context.Background(), scopeID, []graph_store.ConstantValueRow{
		{NodeID: testConstantID(scopeID, "X", "a.go"), FilePath: "a.go", Value: "vx"},
		{NodeID: testConstantID(scopeID, "Y", "b.go"), FilePath: "b.go", Value: "vy"},
	}))
	require.NoError(t, s.DeleteConstantValuesByFilesContext(context.Background(), scopeID, []string{"a.go"}))
	got, err := s.ConstantValuesByNodeIDsContext(context.Background(), scopeID, []string{testConstantID(scopeID, "X", "a.go"), testConstantID(scopeID, "Y", "b.go")})
	require.NoError(t, err)
	_, gone := got[testConstantID(scopeID, "X", "a.go")]
	assert.False(t, gone, "a.go's value must be deleted")
	assert.Equal(t, "vy", got[testConstantID(scopeID, "Y", "b.go")], "b.go's value must remain")
}
func TestConstantValues_Replace(t *testing.T) {
	s := openConstValStore(t)
	scopeID := registerSQLiteTestScope(t, s, "constants").ScopeID
	require.NoError(t, setTestConstantValues(t, s, context.Background(), scopeID, []graph_store.ConstantValueRow{
		{NodeID: testConstantID(scopeID, "X", "a.go"), FilePath: "a.go", Value: "old"},
	}))
	require.NoError(t, setTestConstantValues(t, s, context.Background(), scopeID, []graph_store.ConstantValueRow{
		{NodeID: testConstantID(scopeID, "X", "a.go"), FilePath: "a.go", Value: "new"},
	}))
	got, err := s.ConstantValuesByNodeIDsContext(context.Background(), scopeID, []string{testConstantID(scopeID, "X", "a.go")})
	require.NoError(t, err)
	assert.Equal(t, "new", got[testConstantID(scopeID, "X", "a.go")], "INSERT OR REPLACE must update by node_id PK")
}
func TestConstantValues_EmptyNoop(t *testing.T) {
	s := openConstValStore(t)
	scopeID := registerSQLiteTestScope(t, s, "constants").ScopeID
	require.NoError(t, setTestConstantValues(t, s, context.Background(), scopeID, nil))
	require.NoError(t, s.DeleteConstantValuesByFilesContext(context.Background(), scopeID, nil))
	got, err := s.ConstantValuesByNodeIDsContext(context.Background(), scopeID, nil)
	require.NoError(t, err)
	assert.Empty(t, got)
}
func TestConstantValuesScopeIsolation(t *testing.T) {
	s := openConstValStore(t)
	ctx := context.Background()
	scopeA := registerSQLiteTestScope(t, s, "a")
	scopeB := registerSQLiteTestScope(t, s, "b")
	require.NoError(t, setTestConstantValues(t, s, ctx, scopeA.ScopeID, []graph_store.ConstantValueRow{{
		NodeID: testConstantID(scopeA.ScopeID, "shared", "src/main.go"), FilePath: `src\./main.go`, Value: "a",
	}}))
	require.NoError(t, setTestConstantValues(t, s, ctx, scopeB.ScopeID, []graph_store.ConstantValueRow{{
		NodeID: testConstantID(scopeB.ScopeID, "shared", "src/main.go"), FilePath: "src/main.go", Value: "b",
	}}))
	values, err := s.ConstantValuesByNodeIDsContext(ctx, scopeA.ScopeID, []string{testConstantID(scopeA.ScopeID, "shared", "src/main.go")})
	require.NoError(t, err)
	require.Equal(t, "a", values[testConstantID(scopeA.ScopeID, "shared", "src/main.go")])
	values, err = s.ConstantValuesByNodeIDsContext(ctx, scopeB.ScopeID, []string{testConstantID(scopeB.ScopeID, "shared", "src/main.go")})
	require.NoError(t, err)
	require.Equal(t, "b", values[testConstantID(scopeB.ScopeID, "shared", "src/main.go")])
	require.NoError(t, s.DeleteConstantValuesByFilesContext(ctx, scopeA.ScopeID, []string{"src/main.go"}))
	values, err = s.ConstantValuesByNodeIDsContext(ctx, scopeB.ScopeID, []string{testConstantID(scopeB.ScopeID, "shared", "src/main.go")})
	require.NoError(t, err)
	require.Equal(t, "b", values[testConstantID(scopeB.ScopeID, "shared", "src/main.go")])
}

// testConstantID builds a legacy scope-qualified ID to exercise sidecar compatibility.
func testConstantID(scopeID, name, file string) string {
	return (basetypes.ToNode{NodeKind: basetypes.KindConstant, Name: name, FilePath: file, ScopeID: scopeID, IsResolved: true}).InitToNodeID()
}

// setTestConstantValues stages real constant nodes before exercising the bulk sidecar API.
func setTestConstantValues(t *testing.T, s *graph_sqlite.Store, ctx context.Context, scopeID string, rows []graph_store.ConstantValueRow) error {
	t.Helper()
	registered, found, err := s.GetScopeContext(ctx, scopeID)
	if err != nil {
		return err
	}
	if !found {
		t.Fatal("constant fixture scope is missing")
	}
	for _, row := range rows {
		parsed := basetypes.ToNodeFromID(row.NodeID)
		node := &basetypes.Node{ID: row.NodeID, Kind: basetypes.KindConstant, Name: parsed.Name, FilePath: strings.ReplaceAll(parsed.FilePath, "\\", "/"), ScopeID: scopeID, WorkspaceID: registered.WorkspaceID, RepoPrefix: registered.RepoPrefix, ProjectID: registered.ProjectID}
		if err := s.AddNodeContext(ctx, node); err != nil {
			return err
		}
	}
	return s.BulkSetConstantValuesContext(ctx, scopeID, rows)
}
