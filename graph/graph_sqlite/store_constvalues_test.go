package graph_sqlite_test

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/winezer0/codeindex/graph/graph_sqlite"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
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
	rows := []constantValueFixture{
		{Node: testConstantNode(scopeID, "ChargeCardActivity", "a.go"), FilePath: "a.go", Value: "ChargeCard"},
		{Node: testConstantNode(scopeID, "RefundActivity", "a.go"), FilePath: "a.go", Value: "Refund"},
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
	require.NoError(t, setTestConstantValues(t, s, context.Background(), scopeID, []constantValueFixture{
		{Node: testConstantNode(scopeID, "X", "a.go"), FilePath: "a.go", Value: "vx"},
		{Node: testConstantNode(scopeID, "Y", "b.go"), FilePath: "b.go", Value: "vy"},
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
	require.NoError(t, setTestConstantValues(t, s, context.Background(), scopeID, []constantValueFixture{
		{Node: testConstantNode(scopeID, "X", "a.go"), FilePath: "a.go", Value: "old"},
	}))
	require.NoError(t, setTestConstantValues(t, s, context.Background(), scopeID, []constantValueFixture{
		{Node: testConstantNode(scopeID, "X", "a.go"), FilePath: "a.go", Value: "new"},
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
	require.NoError(t, setTestConstantValues(t, s, ctx, scopeA.ScopeID, []constantValueFixture{{
		Node: testConstantNode(scopeA.ScopeID, "shared", "src/main.go"), FilePath: `src\./main.go`, Value: "a",
	}}))
	require.NoError(t, setTestConstantValues(t, s, ctx, scopeB.ScopeID, []constantValueFixture{{
		Node: testConstantNode(scopeB.ScopeID, "shared", "src/main.go"), FilePath: "src/main.go", Value: "b",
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

type constantValueFixture struct {
	Node     *basetypes.Node
	FilePath string
	Value    string
}

// testConstantNode prepares the source facts needed for native sidecar persistence.
func testConstantNode(scopeID, name, file string) *basetypes.Node {
	node := &basetypes.Node{Kind: basetypes.KindConstant, Name: name, FilePath: file, ScopeID: scopeID}
	node.InitNodeID()
	return node
}

// testConstantID returns the native constant identity used in public lookups.
func testConstantID(scopeID, name, file string) string {
	return testConstantNode(scopeID, name, file).ID
}

// setTestConstantValues stages real constant nodes before exercising the bulk sidecar API.
func setTestConstantValues(t *testing.T, s *graph_sqlite.Store, ctx context.Context, scopeID string, rows []constantValueFixture) error {
	t.Helper()
	registered, found, err := s.GetScopeContext(ctx, scopeID)
	if err != nil {
		return err
	}
	if !found {
		t.Fatal("constant fixture scope is missing")
	}
	values := make([]graph_store.ConstantValueRow, 0, len(rows))
	for _, row := range rows {
		node := row.Node
		node.WorkspaceID, node.RepoPrefix, node.ProjectID = registered.WorkspaceID, registered.RepoPrefix, registered.ProjectID
		values = append(values, graph_store.ConstantValueRow{NodeID: node.ID, FilePath: row.FilePath, Value: row.Value})
		if err := s.AddNodeContext(ctx, node); err != nil {
			return err
		}
	}
	return s.BulkSetConstantValuesContext(ctx, scopeID, values)
}
