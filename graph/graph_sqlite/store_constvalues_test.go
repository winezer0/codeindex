package graph_sqlite_test

import (
	"context"
	"path/filepath"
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
		{NodeID: "a.go::ChargeCardActivity", FilePath: "a.go", Value: "ChargeCard"},
		{NodeID: "a.go::RefundActivity", FilePath: "a.go", Value: "Refund"},
	}
	require.NoError(t, s.BulkSetConstantValuesContext(context.Background(), scopeID, rows))

	got, err := s.ConstantValuesByNodeIDsContext(context.Background(), scopeID, []string{"a.go::ChargeCardActivity", "a.go::RefundActivity", "missing"})
	require.NoError(t, err)
	assert.Equal(t, "ChargeCard", got["a.go::ChargeCardActivity"])
	assert.Equal(t, "Refund", got["a.go::RefundActivity"])
	_, ok := got["missing"]
	assert.False(t, ok)
}

func TestConstantValues_DeleteByFile(t *testing.T) {
	s := openConstValStore(t)
	scopeID := registerSQLiteTestScope(t, s, "constants").ScopeID
	require.NoError(t, s.BulkSetConstantValuesContext(context.Background(), scopeID, []graph_store.ConstantValueRow{
		{NodeID: "a.go::X", FilePath: "a.go", Value: "vx"},
		{NodeID: "b.go::Y", FilePath: "b.go", Value: "vy"},
	}))
	require.NoError(t, s.DeleteConstantValuesByFilesContext(context.Background(), scopeID, []string{"a.go"}))

	got, err := s.ConstantValuesByNodeIDsContext(context.Background(), scopeID, []string{"a.go::X", "b.go::Y"})
	require.NoError(t, err)
	_, gone := got["a.go::X"]
	assert.False(t, gone, "a.go's value must be deleted")
	assert.Equal(t, "vy", got["b.go::Y"], "b.go's value must remain")
}

func TestConstantValues_Replace(t *testing.T) {
	s := openConstValStore(t)
	scopeID := registerSQLiteTestScope(t, s, "constants").ScopeID
	require.NoError(t, s.BulkSetConstantValuesContext(context.Background(), scopeID, []graph_store.ConstantValueRow{
		{NodeID: "a.go::X", FilePath: "a.go", Value: "old"},
	}))
	require.NoError(t, s.BulkSetConstantValuesContext(context.Background(), scopeID, []graph_store.ConstantValueRow{
		{NodeID: "a.go::X", FilePath: "a.go", Value: "new"},
	}))
	got, err := s.ConstantValuesByNodeIDsContext(context.Background(), scopeID, []string{"a.go::X"})
	require.NoError(t, err)
	assert.Equal(t, "new", got["a.go::X"], "INSERT OR REPLACE must update by node_id PK")
}

func TestConstantValues_EmptyNoop(t *testing.T) {
	s := openConstValStore(t)
	scopeID := registerSQLiteTestScope(t, s, "constants").ScopeID
	require.NoError(t, s.BulkSetConstantValuesContext(context.Background(), scopeID, nil))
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
	require.NoError(t, s.BulkSetConstantValuesContext(ctx, scopeA.ScopeID, []graph_store.ConstantValueRow{{
		NodeID: "shared", FilePath: `src\./main.go`, Value: "a",
	}}))
	require.NoError(t, s.BulkSetConstantValuesContext(ctx, scopeB.ScopeID, []graph_store.ConstantValueRow{{
		NodeID: "shared", FilePath: "src/main.go", Value: "b",
	}}))

	values, err := s.ConstantValuesByNodeIDsContext(ctx, scopeA.ScopeID, []string{"shared"})
	require.NoError(t, err)
	require.Equal(t, "a", values["shared"])
	values, err = s.ConstantValuesByNodeIDsContext(ctx, scopeB.ScopeID, []string{"shared"})
	require.NoError(t, err)
	require.Equal(t, "b", values["shared"])

	require.NoError(t, s.DeleteConstantValuesByFilesContext(ctx, scopeA.ScopeID, []string{"src/main.go"}))
	values, err = s.ConstantValuesByNodeIDsContext(ctx, scopeB.ScopeID, []string{"shared"})
	require.NoError(t, err)
	require.Equal(t, "b", values["shared"])
}
