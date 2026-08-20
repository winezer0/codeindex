package graph_sqlite

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_store"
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
