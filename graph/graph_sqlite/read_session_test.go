package graph_sqlite

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/parser/basetypes"
)

func TestContextReadSessionKeepsOneSQLiteSnapshot(t *testing.T) {
	store, err := Open(filepath.Join(t.TempDir(), "session.sqlite"))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, store.Close()) })
	require.NoError(t, store.AddNodeContext(context.Background(), &basetypes.Node{ID: "before"}))
	err = store.WithContextReadSession(context.Background(), func(reader graph_store.ContextReader) error {
		before, err := reader.AllNodesContext(context.Background())
		if err != nil {
			return err
		}
		require.Len(t, before, 1)
		require.NoError(t, store.AddNodeContext(context.Background(), &basetypes.Node{ID: "after"}))
		after, err := reader.AllNodesContext(context.Background())
		if err != nil {
			return err
		}
		require.Len(t, after, 1)
		require.Equal(t, "before", after[0].ID)
		single, err := reader.GetNodesByIDsContext(context.Background(), []string{"before", "before"})
		require.NoError(t, err)
		require.Equal(t, map[string]*basetypes.Node{"before": before[0]}, single)
		single, err = reader.GetNodesByIDsContext(context.Background(), []string{"after"})
		require.NoError(t, err)
		require.Empty(t, single)
		batch, err := reader.GetNodesByIDsContext(context.Background(), []string{"before", "after"})
		require.NoError(t, err)
		require.Equal(t, map[string]*basetypes.Node{"before": before[0]}, batch)
		return nil
	})
	require.NoError(t, err)
	got, err := store.GetNodeContext(context.Background(), "after")
	require.NoError(t, err)
	require.NotNil(t, got)
}
func TestContextReadSessionPushesDownNodeQuery(t *testing.T) {
	store, err := Open(filepath.Join(t.TempDir(), "query-session.sqlite"))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, store.Close()) })
	require.NoError(t, store.AddNodeContext(context.Background(), &basetypes.Node{ID: "query-node", Name: "QueryNode"}))
	err = store.WithContextReadSession(context.Background(), func(reader graph_store.ContextReader) error {
		queryReader, ok := reader.(graph_store.ContextNodeQueryReader)
		require.True(t, ok)
		nodes, queryErr := queryReader.QueryNodesContext(context.Background(), graph_store.NodeQuery{Text: "query", Limit: 1})
		require.NoError(t, queryErr)
		require.Len(t, nodes, 1)
		require.Equal(t, "query-node", nodes[0].ID)
		return nil
	})
	require.NoError(t, err)
}

func TestContextReadSessionProvidesFileSubGraph(t *testing.T) {
	store, err := Open(filepath.Join(t.TempDir(), "file-subgraph-session.sqlite"))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, store.Close()) })
	nodes := []*basetypes.Node{{ID: "file", Kind: basetypes.KindFile, Name: "main.go", FilePath: "main.go"}, {ID: "function", Kind: basetypes.KindFunction, Name: "run", FilePath: "main.go"}}
	edges := []*basetypes.Edge{{From: "file", To: "function", Kind: basetypes.EdgeContains, Origin: basetypes.OriginASTResolved}}
	require.NoError(t, store.AddBatchContext(context.Background(), nodes, edges))
	err = store.WithContextReadSession(context.Background(), func(reader graph_store.ContextReader) error {
		fileReader, ok := reader.(graph_store.ContextFileSubGraphReader)
		require.True(t, ok)
		gotNodes, gotEdges, readErr := fileReader.GetFileSubGraphContext(context.Background(), "main.go")
		require.NoError(t, readErr)
		require.Len(t, gotNodes, 2)
		require.Len(t, gotEdges, 1)
		return nil
	})
	require.NoError(t, err)
}
func TestContextReadSessionKeepsImportBindingSnapshot(t *testing.T) {
	store, err := Open(filepath.Join(t.TempDir(), "binding-session.sqlite"))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, store.Close()) })
	codeScope := readSessionTestScope(t)
	require.NoError(t, store.ReplaceImportBindingsInScopeContext(context.Background(), codeScope, "main.go", completeTestImportBindings([]graph_store.ImportBinding{{BindingKind: basetypes.ImportBindingKindNamed,
		FilePath: "main.go", Language: basetypes.LanguageGo, LocalName: "before", ImportedName: "before", ImportPath: "example/before",
	}})))
	err = store.WithContextReadSession(context.Background(), func(reader graph_store.ContextReader) error {
		bindingReader, ok := reader.(graph_store.ScopedImportBindingReader)
		require.True(t, ok)
		before, readErr := bindingReader.ListImportBindingsInScopeContext(context.Background(), codeScope, "main.go")
		require.NoError(t, readErr)
		require.Len(t, before, 1)
		require.Equal(t, "before", before[0].LocalName)
		require.NoError(t, store.ReplaceImportBindingsInScopeContext(context.Background(), codeScope, "main.go", completeTestImportBindings([]graph_store.ImportBinding{{BindingKind: basetypes.ImportBindingKindNamed,
			FilePath: "main.go", Language: basetypes.LanguageGo, LocalName: "after", ImportedName: "after", ImportPath: "example/after",
		}})))
		after, readErr := bindingReader.ListImportBindingsInScopeContext(context.Background(), codeScope, "main.go")
		require.NoError(t, readErr)
		require.Len(t, after, 1)
		require.Equal(t, "before", after[0].LocalName)
		return nil
	})
	require.NoError(t, err)
	latest, err := store.ListImportBindingsInScopeContext(context.Background(), codeScope, "main.go")
	require.NoError(t, err)
	require.Len(t, latest, 1)
	require.Equal(t, "after", latest[0].LocalName)
}
func readSessionTestScope(t *testing.T) scope.CodeScope {
	t.Helper()
	scopeID, err := scope.BuildScopeID("read-session-workspace", "read-session-repo", ".")
	require.NoError(t, err)
	return scope.CodeScope{WorkspaceID: "read-session-workspace", RepoPrefix: "read-session-repo", ProjectID: ".", ScopeID: scopeID}
}
func TestContextReadSessionRejectsUseAfterCallback(t *testing.T) {
	store, err := Open(filepath.Join(t.TempDir(), "closed-session.sqlite"))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, store.Close()) })
	var reader graph_store.ContextReader
	require.NoError(t, store.WithContextReadSession(context.Background(), func(current graph_store.ContextReader) error {
		reader = current
		return nil
	}))
	_, err = reader.GetNodeContext(context.Background(), "missing")
	require.ErrorIs(t, err, graph_store.ErrContextReadSessionClosed)
}
func TestContextReadSessionPropagatesCancellation(t *testing.T) {
	store, err := Open(filepath.Join(t.TempDir(), "cancel-session.sqlite"))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, store.Close()) })
	ctx, cancel := context.WithCancel(context.Background())
	err = store.WithContextReadSession(ctx, func(reader graph_store.ContextReader) error {
		cancel()
		_, readErr := reader.GetNodeContext(ctx, "missing")
		return readErr
	})
	require.True(t, errors.Is(err, context.Canceled))
}
