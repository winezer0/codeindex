package indexprep

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/winezer0/codeindex/analysiscontract"
	"github.com/winezer0/codeindex/graph/graph_sqlite"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/codeindex/shortref"
	"github.com/winezer0/codeindex/tools/queryserv"
	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

// TestForkExistingIndexSeparatesReferences checks the persisted namespace and public resolution after independent writes.
func TestForkExistingIndexSeparatesReferences(t *testing.T) {
	ctx := t.Context()
	directory := t.TempDir()
	source := filepath.Join(directory, "source.sqlite")
	fork := filepath.Join(directory, "fork.sqlite")
	snapshot := filepath.Join(directory, "snapshot.sqlite")
	common := sealedForkFixture(t, source)
	originalBytes, err := os.ReadFile(source)
	require.NoError(t, err)

	require.NoError(t, CopyExistingIndex(ctx, source, snapshot))
	originalReader, err := graph_sqlite.OpenReadOnly(snapshot)
	require.NoError(t, err)
	_, original := lookupForkNode(t, originalReader, common.ID)
	require.NoError(t, originalReader.Close())
	require.Equal(t, "N1", original.Reference.Value)

	require.NoError(t, os.Chmod(source, 0o400))
	t.Cleanup(func() { require.NoError(t, os.Chmod(source, 0o600)) })
	require.NoError(t, ForkExistingIndex(ctx, source, fork))
	require.NoError(t, ValidateArtifactReady(ctx, fork))
	after, err := os.ReadFile(source)
	require.NoError(t, err)
	require.Equal(t, originalBytes, after)
	require.NoError(t, os.Chmod(source, 0o600))

	left, err := graph_sqlite.Open(source)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, left.Close()) })
	right, err := graph_sqlite.Open(fork)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, right.Close()) })
	_, base := lookupForkNode(t, left, common.ID)
	_, copied := lookupForkNode(t, right, common.ID)
	require.Equal(t, original.Reference.Scope.Namespace, base.Reference.Scope.Namespace)
	require.Equal(t, base.Reference.Value, copied.Reference.Value)
	require.NotEqual(t, base.Reference.Scope.Namespace, copied.Reference.Scope.Namespace)

	leftNode := forkNode(common.ScopeID, "left", basetypes.ToNode.InitToNodeID)
	rightNode := forkNode(common.ScopeID, "right", basetypes.ToNode.InitToNodeID)
	writes := make(chan error, 2)
	go func() { writes <- left.AddNodeContext(ctx, leftNode) }()
	go func() { writes <- right.AddNodeContext(ctx, rightNode) }()
	require.NoError(t, <-writes)
	require.NoError(t, <-writes)
	leftService, leftRef := lookupForkNode(t, left, leftNode.ID)
	rightService, rightRef := lookupForkNode(t, right, rightNode.ID)
	require.Equal(t, base.Reference.Scope.Namespace, leftRef.Reference.Scope.Namespace)
	require.Equal(t, copied.Reference.Scope.Namespace, rightRef.Reference.Scope.Namespace)
	require.Equal(t, "N2", leftRef.Reference.Value)
	require.Equal(t, leftRef.Reference.Value, rightRef.Reference.Value)
	require.NotEqual(t, leftRef.CanonicalID, rightRef.CanonicalID)
	checkForkResolution(t, leftService, leftRef, rightRef)
	checkForkResolution(t, rightService, rightRef, leftRef)
	require.NoError(t, right.Seal(ctx))

	reopened, err := graph_sqlite.OpenReadOnly(fork)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, reopened.Close()) })
	_, persisted := lookupForkNode(t, reopened, rightNode.ID)
	require.Equal(t, rightRef.CanonicalID, persisted.CanonicalID)
	require.Equal(t, rightRef.Reference.Value, persisted.Reference.Value)
	require.Equal(t, rightRef.Reference.Scope.Namespace, persisted.Reference.Scope.Namespace)
	require.NotEqual(t, rightRef.Reference.Scope.Snapshot, persisted.Reference.Scope.Snapshot)
}

// TestForkNativeIndexSeparatesReferences checks snapshot ownership when both indexes keep the same native ID.
func TestForkNativeIndexSeparatesReferences(t *testing.T) {
	ctx := t.Context()
	directory := t.TempDir()
	source, fork := filepath.Join(directory, "source.sqlite"), filepath.Join(directory, "fork.sqlite")
	common := sealedForkFixtureWithID(t, source, basetypes.ToNode.NativeNodeID)
	require.NoError(t, ForkExistingIndex(ctx, source, fork))
	left, err := graph_sqlite.OpenReadOnly(source)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, left.Close()) })
	right, err := graph_sqlite.OpenReadOnly(fork)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, right.Close()) })

	leftService, leftRef := lookupForkNode(t, left, common.ID)
	rightService, rightRef := lookupForkNode(t, right, common.ID)
	require.Equal(t, common.ID, leftRef.Reference.Value)
	require.Equal(t, common.ID, rightRef.Reference.Value)
	require.Equal(t, shortref.Node, leftRef.NativeKind)
	require.Equal(t, shortref.Node, rightRef.NativeKind)
	require.NotEqual(t, leftRef.Reference.Scope, rightRef.Reference.Scope)
	checkForkResolution(t, leftService, leftRef, rightRef)
	checkForkResolution(t, rightService, rightRef, leftRef)
}

// TestForkExistingIndexPublicationIsExclusive checks concurrent publication of a single destination.
func TestForkExistingIndexPublicationIsExclusive(t *testing.T) {
	directory := t.TempDir()
	source, fork := filepath.Join(directory, "source.sqlite"), filepath.Join(directory, "fork.sqlite")
	node := sealedForkFixture(t, source)
	results := make(chan error, 2)
	for range cap(results) {
		go func() { results <- ForkExistingIndex(t.Context(), source, fork) }()
	}
	var published int
	for range cap(results) {
		if err := <-results; err == nil {
			published++
		} else {
			require.ErrorIs(t, err, os.ErrExist)
		}
	}
	require.Equal(t, 1, published)
	reader, err := graph_sqlite.OpenReadOnly(fork)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, reader.Close()) })
	_, binding := lookupForkNode(t, reader, node.ID)
	require.Equal(t, "N1", binding.Reference.Value)
	requireForkStagingRemoved(t, directory)
}

// TestFailedForkNeverPublishes injects a SQLite metadata write failure after the private copy has been made.
func TestFailedForkNeverPublishes(t *testing.T) {
	for _, test := range []struct{ name, raise, message string }{
		{"aborted", "ABORT, 'forced identity write failure'", "forced identity write failure"},
		{"skipped", "IGNORE", "updated 0 metadata rows"},
	} {
		t.Run(test.name, func(t *testing.T) {
			directory := t.TempDir()
			source, fork := filepath.Join(directory, "source.sqlite"), filepath.Join(directory, "fork.sqlite")
			sealedForkFixture(t, source)
			database, err := sql.Open("sqlite", source)
			require.NoError(t, err)
			t.Cleanup(func() { _ = database.Close() })
			_, err = database.ExecContext(t.Context(), `CREATE TRIGGER refuse_fork BEFORE UPDATE OF index_instance_id ON codeindex_meta
				BEGIN SELECT RAISE(`+test.raise+`); END`)
			require.NoError(t, err)
			require.NoError(t, database.Close())
			before, err := os.ReadFile(source)
			require.NoError(t, err)
			require.ErrorContains(t, ForkExistingIndex(t.Context(), source, fork), test.message)
			_, err = os.Lstat(fork)
			require.ErrorIs(t, err, os.ErrNotExist)
			after, err := os.ReadFile(source)
			require.NoError(t, err)
			require.Equal(t, before, after)
			requireForkStagingRemoved(t, directory)
		})
	}
}

// TestForkKeepsExistingDestinationFiles verifies the no-replace boundary and the sidecar guard.
func TestForkKeepsExistingDestinationFiles(t *testing.T) {
	directory := t.TempDir()
	source := filepath.Join(directory, "source.sqlite")
	sealedForkFixture(t, source)
	for _, suffix := range []string{"", "-wal", "-shm", "-journal"} {
		t.Run("existing_destination"+suffix, func(t *testing.T) {
			fork := filepath.Join(t.TempDir(), "fork.sqlite")
			require.NoError(t, os.WriteFile(fork+suffix, []byte("unowned"), 0o600))
			require.Error(t, ForkExistingIndex(t.Context(), source, fork))
			data, err := os.ReadFile(fork + suffix)
			require.NoError(t, err)
			require.Equal(t, "unowned", string(data))
			if suffix != "" {
				_, err := os.Lstat(fork)
				require.ErrorIs(t, err, os.ErrNotExist)
			}
		})
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	fork := filepath.Join(directory, "canceled.sqlite")
	require.ErrorIs(t, ForkExistingIndex(ctx, source, fork), context.Canceled)
	_, err := os.Lstat(fork)
	require.ErrorIs(t, err, os.ErrNotExist)
	requireForkStagingRemoved(t, directory)
}

// TestForkRejectsMissingInputs checks that early failures never reserve the public destination.
func TestForkRejectsMissingInputs(t *testing.T) {
	directory := t.TempDir()
	source, fork := filepath.Join(directory, "source.sqlite"), filepath.Join(directory, "fork.sqlite")
	require.ErrorIs(t, ForkExistingIndex(nil, source, fork), graph_store.ErrNilContext)
	require.ErrorIs(t, ForkExistingIndex(t.Context(), source, fork), os.ErrNotExist)
	sealedForkFixture(t, source)
	require.ErrorIs(t, ForkExistingIndex(t.Context(), source, filepath.Join(directory, "missing", "fork.sqlite")), os.ErrNotExist)
	_, err := os.Lstat(fork)
	require.ErrorIs(t, err, os.ErrNotExist)
	requireForkStagingRemoved(t, directory)
}

// sealedForkFixture preserves the historical ordinal reference fixture.
func sealedForkFixture(t *testing.T, path string) *basetypes.Node {
	t.Helper()
	return sealedForkFixtureWithID(t, path, basetypes.ToNode.InitToNodeID)
}

func sealedForkFixtureWithID(t *testing.T, path string, encode func(basetypes.ToNode) string) *basetypes.Node {
	t.Helper()
	store, err := graph_sqlite.Open(path)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, store.Close()) })
	scopeID, err := scope.BuildScopeID("workspace", "repo", ".")
	require.NoError(t, err)
	require.NoError(t, store.SetRepoIndexStateContext(t.Context(), graph_store.RepoIndexState{
		ScopeID: scopeID, WorkspaceID: "workspace", RepoPrefix: "repo", ProjectID: ".",
		AnalysisContractSnapshot: analysiscontract.ContractSnapshot(),
	}))
	node := forkNode(scopeID, "common", encode)
	require.NoError(t, store.AddNodeContext(t.Context(), node))
	require.NoError(t, store.Seal(t.Context()))
	return node
}

// forkNode returns a scoped canonical node.
func forkNode(scopeID, name string, encode func(basetypes.ToNode) string) *basetypes.Node {
	node := &basetypes.Node{ScopeID: scopeID, Name: name, Kind: basetypes.KindFunction,
		WorkspaceID: "workspace", RepoPrefix: "repo", ProjectID: "."}
	node.ID = encode(node.IdentityTarget())
	return node
}

// lookupForkNode reads a short reference through the public snapshot API.
func lookupForkNode(t *testing.T, store *graph_sqlite.Store, id string) (*queryserv.Service, toolscontract.ReferenceBinding) {
	t.Helper()
	service, err := queryserv.NewService(store)
	require.NoError(t, err)
	bindings, err := service.LookupNodeRefs(t.Context(), toolscontract.ReferenceScope{}, []string{id})
	require.NoError(t, err)
	require.Len(t, bindings, 1)
	require.NoError(t, bindings[0].Err)
	require.Equal(t, id, bindings[0].CanonicalID)
	return service, bindings[0]
}

// checkForkResolution compares the reported identity and rejects both forms of cross-index reuse.
func checkForkResolution(t *testing.T, service *queryserv.Service, local, foreign toolscontract.ReferenceBinding) {
	t.Helper()
	query := []toolscontract.ReferenceLookup{
		{Kind: shortref.Node, Reference: local.Reference},
		{Kind: shortref.Node, Reference: foreign.Reference},
	}
	result, err := service.ResolveRefs(t.Context(), local.Reference.Scope, query)
	require.NoError(t, err)
	require.Len(t, result, 2)
	require.Equal(t, local, result[0])
	require.ErrorIs(t, result[1].Err, toolscontract.ErrRevisionMismatch)
	_, err = service.ResolveRefs(t.Context(), foreign.Reference.Scope, query[1:])
	require.ErrorIs(t, err, toolscontract.ErrRevisionMismatch)
}

// requireForkStagingRemoved verifies the private staging directory is gone.
func requireForkStagingRemoved(t *testing.T, directory string) {
	t.Helper()
	stages, err := filepath.Glob(filepath.Join(directory, ".codeindex-fork-*"))
	require.NoError(t, err)
	require.Empty(t, stages)
}
