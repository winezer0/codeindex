package graph_sqlite

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// TestPathArchiveSameIndex verifies exact reads, revision isolation and atomic publication.
func TestPathArchiveSameIndex(t *testing.T) {
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "graph #1.sqlite")
	writer, err := Open(path)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, writer.Close()) })
	snapshot, err := writer.DurableSnapshotContext(ctx)
	require.NoError(t, err)
	a, err := NewPathArchive(path, PathArchiveLimits{MaxPaths: 3, MaxPayloadBytes: 64, Retention: time.Minute})
	require.NoError(t, err)
	now := time.Unix(2_000_000, 0)
	a.now = func() time.Time { return now }
	locator := graph_store.PathArchiveScope{Graph: snapshot, SnapshotID: "base query"}
	entry := graph_store.ArchivedPath{ID: "A", Data: []byte("ordered evidence")}
	equal := func(left, right []byte) (bool, error) { return bytes.Equal(left, right), nil }

	require.NoError(t, writer.WithContextReadSession(ctx, func(reader graph_store.ContextReader) error {
		r := reader.(graph_store.DurableSnapshotReader)
		require.NoError(t, a.Publish(ctx, locator, []graph_store.ArchivedPath{entry, entry}, equal))
		frozen, err := r.DurableSnapshotContext(ctx)
		require.NoError(t, err)
		require.Equal(t, snapshot, frozen)
		return nil
	}))
	afterArchive, err := writer.DurableSnapshotContext(ctx)
	require.NoError(t, err)
	require.Equal(t, snapshot, afterArchive)
	var entries int64
	require.NoError(t, writer.db.QueryRow("SELECT entries FROM graph_path_usage WHERE id=1").Scan(&entries))
	require.EqualValues(t, 1, entries)
	batch, err := a.Read(ctx, locator, []string{"B", entry.ID, "-invalid", entry.ID})
	require.NoError(t, err)
	require.Equal(t, []graph_store.ArchivedPathLookup{
		{ArchivedPath: graph_store.ArchivedPath{ID: "B"}, Err: graph_store.ErrArchivedPathMissing},
		{ArchivedPath: entry},
		{ArchivedPath: graph_store.ArchivedPath{ID: "-invalid"}, Err: graph_store.ErrArchiveInput},
		{ArchivedPath: entry},
	}, batch)

	equivalent := graph_store.ArchivedPath{ID: entry.ID, Data: []byte("annotated evidence")}
	now = now.Add(30 * time.Second)
	require.NoError(t, a.Publish(ctx, locator, []graph_store.ArchivedPath{equivalent}, func(left, right []byte) (bool, error) {
		require.Equal(t, entry.Data, left)
		require.Equal(t, equivalent.Data, right)
		return true, nil
	}))
	conflicting := graph_store.ArchivedPath{ID: entry.ID, Data: []byte("different chain")}
	missing := graph_store.ArchivedPath{ID: "B", Data: []byte("should roll back")}
	err = a.Publish(ctx, locator, []graph_store.ArchivedPath{missing, conflicting}, equal)
	require.ErrorIs(t, err, graph_store.ErrArchiveCollision)
	_, err = readOneArchive(a, ctx, locator, missing.ID)
	require.ErrorIs(t, err, graph_store.ErrArchivedPathMissing)
	err = a.Publish(ctx, locator, []graph_store.ArchivedPath{{ID: "C", Data: bytes.Repeat([]byte("x"), 64)}}, equal)
	require.ErrorIs(t, err, graph_store.ErrArchiveCapacity)
	_, err = readOneArchive(a, ctx, locator, "C")
	require.ErrorIs(t, err, graph_store.ErrArchivedPathMissing)

	require.NoError(t, writer.AddNodeContext(ctx, &basetypes.Node{ID: "new graph fact"}))
	require.ErrorIs(t, a.Publish(ctx, locator, []graph_store.ArchivedPath{entry}, equal), graph_store.ErrArchiveRevision)
	current, err := writer.DurableSnapshotContext(ctx)
	require.NoError(t, err)
	require.NoError(t, writer.Seal(ctx))
	reopened, err := NewPathArchive(path, a.limits)
	require.NoError(t, err)
	reopened.now = a.now
	now = now.Add(29 * time.Second)
	payload, err := readOneArchive(reopened, ctx, locator, entry.ID)
	require.NoError(t, err)
	require.Equal(t, entry.Data, payload)
	wrongGeneration := locator
	wrongGeneration.Graph.Generation = current.Generation
	_, err = readOneArchive(reopened, ctx, wrongGeneration, entry.ID)
	require.ErrorIs(t, err, graph_store.ErrArchivedPathMissing)
	foreign := locator
	foreign.Graph.InstanceID = "foreign"
	_, err = readOneArchive(reopened, ctx, foreign, entry.ID)
	require.ErrorIs(t, err, graph_store.ErrArchiveRevision)

	now = now.Add(31 * time.Second)
	_, err = readOneArchive(reopened, ctx, locator, entry.ID)
	require.ErrorIs(t, err, graph_store.ErrArchivedPathMissing)
	_, err = reopened.Prune(ctx, "wrong index")
	require.ErrorIs(t, err, graph_store.ErrArchiveRevision)
	removed, err := reopened.Prune(ctx, current.InstanceID)
	require.NoError(t, err)
	require.EqualValues(t, 1, removed)
	next := graph_store.PathArchiveScope{Graph: current, SnapshotID: "later query"}
	require.NoError(t, reopened.Publish(ctx, next, []graph_store.ArchivedPath{entry}, equal))
	db, err := sql.Open("sqlite", reopened.readDSN)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, db.Close()) })
	require.NoError(t, db.QueryRow("SELECT entries FROM graph_path_usage WHERE id=1").Scan(&entries))
	require.EqualValues(t, 1, entries)
}

func TestPathHoldsProtectArchivedPathsUntilLastRelease(t *testing.T) {
	ctx := t.Context()
	root := t.TempDir()
	path, rebuilt := filepath.Join(root, "index.sqlite"), filepath.Join(root, "rebuilt.sqlite")
	writer, err := Open(path)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, writer.Close()) })
	snapshot, err := writer.DurableSnapshotContext(ctx)
	require.NoError(t, err)
	require.NoError(t, writer.Seal(ctx))
	limits := PathArchiveLimits{MaxPaths: 3, MaxPayloadBytes: 64, Retention: time.Minute}
	archive, err := NewPathArchive(path, limits)
	require.NoError(t, err)
	now := time.Unix(2_000_000, 0)
	archive.now = func() time.Time { return now }
	scope := graph_store.PathArchiveScope{Graph: snapshot, SnapshotID: "view"}
	entry := graph_store.ArchivedPath{ID: "A", Data: []byte("path")}
	other := graph_store.ArchivedPath{ID: "B", Data: []byte("other path")}
	equal := func(left, right []byte) (bool, error) { return bytes.Equal(left, right), nil }
	require.NoError(t, archive.PublishRetained(ctx, "session-a", scope, []graph_store.ArchivedPath{entry}, equal))
	require.NoError(t, archive.Publish(ctx, scope, []graph_store.ArchivedPath{other}, equal))
	conflict := graph_store.ArchivedPath{ID: entry.ID, Data: []byte("other identity")}
	require.ErrorIs(t, archive.PublishRetained(ctx, "aborted", scope, []graph_store.ArchivedPath{other, conflict}, equal), graph_store.ErrArchiveCollision)
	require.ErrorIs(t, archive.RetainPaths(ctx, "incomplete", scope, []string{other.ID, "C"}), graph_store.ErrArchivedPathMissing)
	wrong := scope
	wrong.Graph.Generation = "another generation"
	require.ErrorIs(t, archive.RetainPaths(ctx, "foreign", wrong, []string{other.ID}), graph_store.ErrArchivedPathMissing)
	for _, owner := range []string{"session-a", "session-b", "session-a"} {
		require.NoError(t, archive.RetainPaths(ctx, owner, scope, []string{entry.ID, entry.ID}))
	}
	now = now.Add(2 * time.Minute)
	require.ErrorIs(t, archive.RetainPaths(ctx, "too late", scope, []string{other.ID}), graph_store.ErrArchivedPathMissing)
	removed, err := archive.Prune(ctx, snapshot.InstanceID)
	require.NoError(t, err)
	require.EqualValues(t, 1, removed)
	newWriter, err := Open(rebuilt)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, newWriter.Close()) })
	destSnapshot, err := newWriter.DurableSnapshotContext(ctx)
	require.NoError(t, err)
	require.NoError(t, newWriter.Seal(ctx))
	// Schema 21 already wrote holds and must carry them into the newer node schema.
	old, err := sql.Open("sqlite", archive.writeDSN)
	require.NoError(t, err)
	_, err = old.ExecContext(ctx, "UPDATE codeindex_meta SET schema_version=? WHERE id=1", retainedArchiveSchemaVersion)
	require.NoError(t, err)
	require.NoError(t, old.Close())
	require.NoError(t, WithIndexFileGuard(ctx, path, func() error { return CarryPathArchive(ctx, path, rebuilt) }))
	reopened, err := NewPathArchive(rebuilt, limits)
	require.NoError(t, err)
	reopened.now = archive.now
	payload, err := readOneArchive(reopened, ctx, scope, entry.ID)
	require.NoError(t, err)
	require.Equal(t, entry.Data, payload)
	forked := filepath.Join(root, "forked.sqlite")
	require.NoError(t, CopyIndexSnapshot(ctx, rebuilt, forked))
	require.NoError(t, SealForkedCopy(ctx, forked))
	fork, err := NewPathArchive(forked, limits)
	require.NoError(t, err)
	_, err = readOneArchive(fork, ctx, scope, entry.ID)
	require.ErrorIs(t, err, graph_store.ErrArchiveRevision)
	forkDB, err := sql.Open("sqlite", fork.readDSN)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, forkDB.Close()) })
	var holds int
	require.NoError(t, forkDB.QueryRow("SELECT count(*) FROM graph_path_holds").Scan(&holds))
	require.Zero(t, holds)
	require.NoError(t, reopened.ReleasePathHolds(ctx, "session-a"))
	require.NoError(t, reopened.ReleasePathHolds(ctx, "session-a"))
	now = now.Add(2 * time.Minute)
	removed, err = reopened.Prune(ctx, destSnapshot.InstanceID)
	require.NoError(t, err)
	require.Zero(t, removed)
	require.NoError(t, reopened.ReleasePathHolds(ctx, "session-b"))
	_, err = readOneArchive(reopened, ctx, scope, entry.ID)
	require.NoError(t, err)
	now = now.Add(time.Minute)
	_, err = readOneArchive(reopened, ctx, scope, entry.ID)
	require.ErrorIs(t, err, graph_store.ErrArchivedPathMissing)
	removed, err = reopened.Prune(ctx, destSnapshot.InstanceID)
	require.NoError(t, err)
	require.EqualValues(t, 1, removed)
	_, err = readOneArchive(reopened, ctx, scope, entry.ID)
	require.ErrorIs(t, err, graph_store.ErrArchiveRevision)
}

// TestPathArchiveDoesNotCreateMissingIndex verifies a publication cannot create an unrelated file.
func TestPathArchiveDoesNotCreateMissingIndex(t *testing.T) {
	path := filepath.Join(t.TempDir(), "missing.sqlite")
	a, err := NewPathArchive(path, PathArchiveLimits{MaxPaths: 1, MaxPayloadBytes: 4, Retention: time.Second})
	require.NoError(t, err)
	locator := graph_store.PathArchiveScope{Graph: graph_store.DurableSnapshot{InstanceID: "instance", Generation: "generation"}, SnapshotID: "snapshot"}
	err = a.Publish(t.Context(), locator, []graph_store.ArchivedPath{{ID: "A", Data: []byte("path")}}, func(_, _ []byte) (bool, error) {
		return false, fmt.Errorf("unexpected identity comparison")
	})
	require.Error(t, err)
	require.NoFileExists(t, path)
	_, err = NewPathArchive(":memory:", PathArchiveLimits{MaxPaths: 1, MaxPayloadBytes: 4, Retention: time.Second})
	require.ErrorIs(t, err, graph_store.ErrArchiveInput)
}

// TestPathArchiveColdProcess exercises independent SQLite ownership on replay.
func TestPathArchiveColdProcess(t *testing.T) {
	const childPayload = "CODEINDEX_TEST_ARCHIVE_REPLAY"
	type replayInput struct {
		Path    string
		Locator graph_store.PathArchiveScope
	}
	limits := PathArchiveLimits{MaxPaths: 4, MaxPayloadBytes: 64, Retention: 5 * time.Minute}
	const id = "A"
	const payload = "cold replay evidence"
	if encoded := os.Getenv(childPayload); encoded != "" {
		var input replayInput
		require.NoError(t, json.Unmarshal([]byte(encoded), &input))
		archive, err := NewPathArchive(input.Path, limits)
		require.NoError(t, err)
		result, err := readOneArchive(archive, t.Context(), input.Locator, id)
		require.NoError(t, err)
		require.Equal(t, payload, string(result))
		return
	}
	path := filepath.Join(t.TempDir(), "published.sqlite")
	store, err := Open(path)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, store.Close()) })
	base, err := store.DurableSnapshotContext(t.Context())
	require.NoError(t, err)
	locator := graph_store.PathArchiveScope{Graph: base, SnapshotID: "original view"}
	archive, err := NewPathArchive(path, limits)
	require.NoError(t, err)
	require.NoError(t, archive.Publish(t.Context(), locator, []graph_store.ArchivedPath{{ID: id, Data: []byte(payload)}}, func(left, right []byte) (bool, error) {
		return bytes.Equal(left, right), nil
	}))
	require.NoError(t, store.Seal(t.Context()))
	input, err := json.Marshal(replayInput{Path: path, Locator: locator})
	require.NoError(t, err)
	executable, err := os.Executable()
	require.NoError(t, err)
	cmd := exec.CommandContext(t.Context(), executable, "-test.run=^TestPathArchiveColdProcess$")
	cmd.Env = append(os.Environ(), childPayload+"="+string(input))
	output, err := cmd.CombinedOutput()
	require.NoError(t, err, "%s", output)

	copied := filepath.Join(t.TempDir(), "fork.sqlite")
	sealed, err := os.ReadFile(path)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(copied, sealed, 0600))
	require.NoError(t, SealForkedCopy(t.Context(), copied))
	fork, err := NewPathArchive(copied, limits)
	require.NoError(t, err)
	_, err = readOneArchive(fork, t.Context(), locator, id)
	require.ErrorIs(t, err, graph_store.ErrArchiveRevision)
	db, err := sql.Open("sqlite", fork.readDSN)
	require.NoError(t, err)
	defer db.Close()
	var count int
	require.NoError(t, db.QueryRow("SELECT COUNT(*) FROM graph_paths").Scan(&count))
	require.Zero(t, count)
	result, err := readOneArchive(archive, t.Context(), locator, id)
	require.NoError(t, err)
	require.Equal(t, payload, string(result))
}

// readOneArchive extracts the single result for tests exercising one locator.
func readOneArchive(a *PathArchive, ctx context.Context, scope graph_store.PathArchiveScope, id string) ([]byte, error) {
	paths, err := a.Read(ctx, scope, []string{id})
	if err != nil {
		return nil, err
	}
	return paths[0].Data, paths[0].Err
}
