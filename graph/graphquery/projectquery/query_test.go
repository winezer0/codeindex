package projectquery_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_sqlite"
	"github.com/winezer0/codeindex/graph/graphquery/projectquery"
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/parser/basetypes"
)

// TestList verifies project aggregation, file counts, languages, and ordering.
func TestList(t *testing.T) {
	ctx := context.Background()
	reader := graph_memory.New()
	scopeID, err := scope.BuildScopeID("w", "r", "p")
	require.NoError(t, err)
	nodes := []*basetypes.Node{
		{Kind: basetypes.KindFile, Name: "f", WorkspaceID: "w", RepoPrefix: "r", ProjectID: "p", ScopeID: scopeID, Language: "go"},
		{Kind: basetypes.KindFunction, Name: "fn", WorkspaceID: "w", RepoPrefix: "r", ProjectID: "p", ScopeID: scopeID, Language: "go"},
	}
	for _, node := range nodes {
		node.InitNodeID()
	}
	require.NoError(t, reader.AddBatchContext(ctx, nodes, nil))
	result, err := projectquery.List(ctx, reader)
	require.NoError(t, err)
	require.Equal(t, []projectquery.Project{{WorkspaceID: "w", RepoPrefix: "r", ScopeID: scopeID, ProjectID: "p", NodeCount: 2, FileCount: 1, Languages: []string{"go"}}}, result)
}

// TestListEmpty verifies an empty graph has no project summaries.
func TestListEmpty(t *testing.T) {
	result, err := projectquery.List(context.Background(), graph_memory.New())
	require.NoError(t, err)
	require.Empty(t, result)
}

// TestListRejectsInvalidScope verifies persisted scope corruption is reported.
func TestListRejectsInvalidScope(t *testing.T) {
	reader, err := graph_sqlite.Open(":memory:")
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, reader.Close()) })
	require.NoError(t, reader.AddNodeContext(context.Background(), &basetypes.Node{ID: "incomplete", ProjectID: "."}))
	_, err = projectquery.List(context.Background(), reader)
	require.ErrorIs(t, err, projectquery.ErrInvalidScope)
}

// TestListCancellation verifies scope-reader failures are propagated.
func TestListCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := projectquery.List(ctx, graph_memory.New())
	require.ErrorIs(t, err, context.Canceled)
}
