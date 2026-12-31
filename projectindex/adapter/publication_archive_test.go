package adapter

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/winezer0/codeindex/analysiscontract"
	"github.com/winezer0/codeindex/graph/graph_sqlite"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/indexprep"
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/parser/basetypes"
)

// TestPublishIndexCarriesLatePathArchives exercises actual SQLite index replacement.
func TestPublishIndexCarriesLatePathArchives(t *testing.T) {
	for _, mode := range []string{"incremental", "rebuild"} {
		t.Run(mode, func(t *testing.T) {
			ctx := t.Context()
			root := t.TempDir()
			target := filepath.Join(root, "published.sqlite")
			staged := filepath.Join(root, "staged.sqlite")
			original := seedPublishedGraph(t, target, "before")
			limits := graph_sqlite.PathArchiveLimits{MaxPaths: 16, MaxPayloadBytes: 1024, Retention: time.Hour}
			archive, err := graph_sqlite.NewPathArchive(target, limits)
			require.NoError(t, err)
			oldScope := graph_sqlite.PathArchiveScope{Graph: original, SnapshotID: "old-query"}
			first := graph_sqlite.ArchivedPath{ID: "A", Data: []byte("published before staging")}
			late := graph_sqlite.ArchivedPath{ID: "B", Data: []byte("published after staging started")}
			require.NoError(t, archive.Publish(ctx, oldScope, []graph_sqlite.ArchivedPath{first}, identicalArchivePayload))

			if mode == "incremental" {
				require.NoError(t, indexprep.CopyExistingIndex(ctx, target, staged))
			}
			next := seedPublishedGraph(t, staged, "after")
			require.NoError(t, archive.Publish(ctx, oldScope, []graph_sqlite.ArchivedPath{late}, identicalArchivePayload))

			require.NoError(t, publishIndex(ctx, staged, target))
			require.NoError(t, indexprep.ValidateArtifactReady(ctx, target))
			read, err := archive.Read(ctx, oldScope, []string{late.ID, first.ID})
			require.NoError(t, err)
			require.Equal(t, []graph_sqlite.ArchivedPathLookup{{ArchivedPath: late}, {ArchivedPath: first}}, read)
			require.ErrorIs(t, archive.Publish(ctx, oldScope, []graph_sqlite.ArchivedPath{late}, identicalArchivePayload), graph_sqlite.ErrArchiveRevision)

			current, err := graph_sqlite.OpenReadOnlyValidated(target)
			require.NoError(t, err)
			t.Cleanup(func() { require.NoError(t, current.Close()) })
			got, err := current.DurableSnapshotContext(ctx)
			require.NoError(t, err)
			require.Equal(t, next, got)
			rows, err := current.AllNodesContext(ctx)
			require.NoError(t, err)
			found := false
			for _, row := range rows {
				found = found || row.Name == "after"
			}
			require.True(t, found)
			oldLocator := oldScope
			oldLocator.Graph = next
			foreign, err := archive.Read(ctx, oldLocator, []string{first.ID})
			require.NoError(t, err)
			require.ErrorIs(t, foreign[0].Err, graph_sqlite.ErrArchivedPathMissing)
		})
	}
}

// TestPublishIndexWaitsForArchiveGuard verifies cancellation preserves both publication artifacts.
func TestPublishIndexWaitsForArchiveGuard(t *testing.T) {
	root := t.TempDir()
	target := filepath.Join(root, "published.sqlite")
	staged := filepath.Join(root, "staged.sqlite")
	base := seedPublishedGraph(t, target, "current")
	next := seedPublishedGraph(t, staged, "staged")

	require.NoError(t, graph_sqlite.WithIndexFileGuard(t.Context(), target, func() error {
		ctx, cancel := context.WithTimeout(t.Context(), 70*time.Millisecond)
		defer cancel()
		require.ErrorIs(t, publishIndex(ctx, staged, target), context.DeadlineExceeded)
		require.Equal(t, base, readPublishedIdentity(t, target))
		require.Equal(t, next, readPublishedIdentity(t, staged))
		return nil
	}))
	require.NoError(t, publishIndex(t.Context(), staged, target))
	require.Equal(t, next, readPublishedIdentity(t, target))
}

// TestPublishIndexRecoversInterruptedReplacement keeps the old archive when publication stopped after the first rename.
func TestPublishIndexRecoversInterruptedReplacement(t *testing.T) {
	ctx := t.Context()
	root := t.TempDir()
	target := filepath.Join(root, "published.sqlite")
	staged := filepath.Join(root, "staged.sqlite")
	old := seedPublishedGraph(t, target, "original")
	limits := graph_sqlite.PathArchiveLimits{MaxPaths: 8, MaxPayloadBytes: 512, Retention: time.Hour}
	archive, err := graph_sqlite.NewPathArchive(target, limits)
	require.NoError(t, err)
	locator := graph_sqlite.PathArchiveScope{Graph: old, SnapshotID: "original-query"}
	entry := graph_sqlite.ArchivedPath{ID: "A", Data: []byte("original durable chain")}
	require.NoError(t, archive.Publish(ctx, locator, []graph_sqlite.ArchivedPath{entry}, identicalArchivePayload))
	require.NoError(t, os.Rename(target, target+previousIndexSuffix))
	sealed := seedPublishedGraph(t, staged, "replacement")

	require.Error(t, publishNewIndex(ctx, staged, target))
	require.Equal(t, old, readPublishedIdentity(t, target))
	require.Equal(t, sealed, readPublishedIdentity(t, staged))
	require.NoError(t, publishIndex(ctx, staged, target))
	got, err := archive.Read(ctx, locator, []string{entry.ID})
	require.NoError(t, err)
	require.Equal(t, []graph_sqlite.ArchivedPathLookup{{ArchivedPath: entry}}, got)
}

// seedPublishedGraph seals a real SQLite index with a graph fact and current analysis metadata.
func seedPublishedGraph(t *testing.T, path, name string) graph_store.DurableSnapshot {
	t.Helper()
	ctx := t.Context()
	store, err := graph_sqlite.Open(path)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, store.Close()) })
	project, err := scope.BuildScopeID("workspace", "repo", ".")
	require.NoError(t, err)
	require.NoError(t, store.SetRepoIndexStateContext(ctx, graph_store.RepoIndexState{
		ScopeID: project, WorkspaceID: "workspace", RepoPrefix: "repo", ProjectID: ".",
		AnalysisContractSnapshot: analysiscontract.ContractSnapshot(),
	}))
	node := &basetypes.Node{Kind: basetypes.KindFunction, Name: name, FilePath: name + ".go", ScopeID: project,
		WorkspaceID: "workspace", RepoPrefix: "repo", ProjectID: "."}
	node.InitNodeID()
	require.NoError(t, store.AddNodeContext(ctx, node))
	revision, err := store.DurableSnapshotContext(ctx)
	require.NoError(t, err)
	require.NoError(t, store.Seal(ctx))
	return revision
}

// readPublishedIdentity reads the metadata through the normal validated graph opener.
func readPublishedIdentity(t *testing.T, path string) graph_store.DurableSnapshot {
	t.Helper()
	store, err := graph_sqlite.OpenReadOnlyValidated(path)
	require.NoError(t, err)
	defer store.Close()
	out, err := store.DurableSnapshotContext(t.Context())
	require.NoError(t, err)
	return out
}

// identicalArchivePayload compares test path bodies without interpreting the synthetic content.
func identicalArchivePayload(left, right []byte) (bool, error) { return bytes.Equal(left, right), nil }
