package queryserv

import (
	"context"
	"encoding/json"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_sqlite"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/graph/graphquery"
	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

// TestReleaseArchivedPathHoldsForAbsentIndex preserves an explicitly discarded archive location.
func TestReleaseArchivedPathHoldsForAbsentIndex(t *testing.T) {
	path := filepath.Join(t.TempDir(), "missing.sqlite")
	require.ErrorIs(t, ReleaseArchivedPathHolds(t.Context(), path, ""), graph_store.ErrArchiveInput)
	require.NoError(t, ReleaseArchivedPathHolds(t.Context(), path, "committed-task"))
	require.NoFileExists(t, path)
	cancelled, cancel := context.WithCancel(t.Context())
	cancel()
	require.ErrorIs(t, ReleaseArchivedPathHolds(cancelled, path, "committed-task"), context.Canceled)
}

// TestArchivePublicFlowPath verifies native IDs and replay through two independent SQLite query owners.
func TestArchivePublicFlowPath(t *testing.T) {
	ctx := t.Context()
	root := t.TempDir()
	path := filepath.Join(root, "graph.sqlite")
	writer, err := graph_sqlite.Open(path)
	require.NoError(t, err)
	registerQuerySQLiteContract(t, writer)
	nodes := []*basetypes.Node{
		{ID: "source", Name: "source", Kind: basetypes.KindFunction},
		{ID: "sink", Name: "sink", Kind: basetypes.KindFunction},
	}
	edges := []*basetypes.Edge{{From: "source", To: "sink", Kind: basetypes.EdgeCalls, SourceFile: "src.go", Line: 9}}
	applyQuerySQLiteScope(t, nodes, edges)
	require.NoError(t, writer.AddBatchContext(ctx, nodes, edges))
	base, err := writer.DurableSnapshotContext(ctx)
	require.NoError(t, err)
	require.NoError(t, writer.Seal(ctx))

	var previousScope graph_store.PathArchiveScope
	var expected toolscontract.GraphPath
	var previousRuntime string
	for i := range 2 {
		session, err := OpenReadOnlySession(root, path)
		require.NoError(t, err)
		t.Cleanup(func() { require.NoError(t, session.Close()) })
		require.NoError(t, session.WithService(ctx, func(service *Service) error {
			result, err := service.QueryFlowPaths(ctx, toolscontract.FlowPathRequest{
				SourceIDs: []string{benchmarkScopedNodeID("source")}, TargetIDs: []string{benchmarkScopedNodeID("sink")},
				FlowQueryOptions: toolscontract.FlowQueryOptions{Profile: basetypes.FlowCall, MaxDepth: 2, Limit: 1},
			})
			require.NoError(t, err)
			require.Len(t, result.Paths, 1)
			input := toolscontract.ResultReferenceRequest{Snapshot: result.SnapshotIdentity, Paths: result.Paths, ArchivePaths: true}
			if i == 0 {
				input.ArchiveOwner = "resumable-task"
			}
			archived, err := service.PublishResultRefs(ctx, input)
			require.NoError(t, err)
			require.Empty(t, archived.Paths)
			require.Equal(t, []string{result.Paths[0].ID}, archived.ArchivedPaths)
			require.Equal(t, base, archived.ArchiveScope.Graph)
			if i == 0 {
				previousScope, previousRuntime, expected = *archived.ArchiveScope, result.SnapshotIdentity, result.Paths[0]
			} else {
				require.NotEqual(t, previousRuntime, result.SnapshotIdentity)
				require.Equal(t, previousScope, *archived.ArchiveScope)
			}

			wrong := input
			wrong.Snapshot = "wrong"
			_, err = service.PublishResultRefs(ctx, wrong)
			require.ErrorIs(t, err, toolscontract.ErrRevisionMismatch)
			wrong = input
			wrong.EndpointIDs = []string{"endpoint"}
			_, err = service.PublishResultRefs(ctx, wrong)
			require.ErrorIs(t, err, graph_store.ErrArchiveInput)
			wrong = input
			wrong.ArchivePaths = false
			wrong.ArchiveOwner = "resumable-task"
			_, err = service.PublishResultRefs(ctx, wrong)
			require.ErrorIs(t, err, graph_store.ErrArchiveInput)
			return nil
		}))

		output, err := session.ReadArchivedPaths(ctx, previousScope, []string{expected.ID, "0", expected.ID})
		require.NoError(t, err)
		require.Len(t, output, 3)
		require.NoError(t, output[0].Err)
		require.Equal(t, expected.NodeIDs, output[0].Path.NodeIDs)
		require.Equal(t, expected.Edges[0].SourceFile, output[0].Path.Edges[0].SourceFile)
		require.Equal(t, expected.Edges[0].Line, output[0].Path.Edges[0].Line)
		require.Equal(t, expected.ID, output[0].Path.ID)
		require.ErrorIs(t, output[1].Err, graph_store.ErrArchivedPathMissing)
		require.Equal(t, output[0], output[2])
		if i == 1 {
			require.NoError(t, session.ReleaseArchivedPathHolds(ctx, "resumable-task"))
		}
		require.NoError(t, session.Close())
		_, err = session.ReadArchivedPaths(ctx, previousScope, []string{expected.ID})
		require.ErrorIs(t, err, ErrSessionClosed)
	}
	cold, err := ReadArchivedPathsAtIndex(ctx, path, previousScope, []string{expected.ID, "0", expected.ID})
	require.NoError(t, err)
	require.NoError(t, cold[0].Err)
	require.Equal(t, expected.ID, cold[0].Path.ID)
	require.Equal(t, cold[0], cold[2])
	require.ErrorIs(t, cold[1].Err, graph_store.ErrArchivedPathMissing)
	missing := filepath.Join(root, "missing.sqlite")
	_, err = ReadArchivedPathsAtIndex(ctx, missing, previousScope, []string{expected.ID})
	require.Error(t, err)
	require.NoFileExists(t, missing)
}

// TestArchivePathEncodingPreservesEdgeIdentity exercises numbers, corruption, and identity mismatch.
func TestArchivePathEncodingPreservesEdgeIdentity(t *testing.T) {
	const precise = "9007199254740993"
	path := toolscontract.GraphPath{
		NodeIDs: []string{"from", "to"},
		Edges:   []toolscontract.EdgeInfo{{From: "from", To: "to", Kind: basetypes.EdgeCalls, Meta: map[string]any{"observation": json.Number(precise)}}},
	}
	record, err := encodeArchivedPath(path)
	require.NoError(t, err)
	replayed, err := decodeArchivedPath(record.Data, record.ID)
	require.NoError(t, err)
	require.Equal(t, json.Number(precise), replayed.Edges[0].Meta["observation"])
	require.Equal(t, record.ID, replayed.ID)
	_, err = decodeArchivedPath(record.Data, "other")
	require.ErrorIs(t, err, toolscontract.ErrRevisionMismatch)
	_, err = decodeArchivedPath(append(record.Data, []byte("{}")...), record.ID)
	require.ErrorIs(t, err, graph_store.ErrArchiveInput)
	_, err = decodeArchivedPath([]byte(`{"version":7}`), record.ID)
	require.ErrorIs(t, err, graph_store.ErrArchiveInput)

	path.Explanations = []string{"updated display annotation"}
	annotated, err := encodeArchivedPath(path)
	require.NoError(t, err)
	same, err := sameArchivedPath(record.Data, annotated.Data)
	require.NoError(t, err)
	require.True(t, same)
	path.Edges[0].Line++
	changed, err := encodeArchivedPath(path)
	require.NoError(t, err)
	same, err = sameArchivedPath(record.Data, changed.Data)
	require.NoError(t, err)
	require.False(t, same)
	path.Truncated = true
	_, err = encodeArchivedPath(path)
	require.ErrorIs(t, err, graph_store.ErrArchiveInput)
	path.Truncated, path.ID = false, record.ID
	_, err = encodeArchivedPath(path)
	require.ErrorIs(t, err, toolscontract.ErrRevisionMismatch)
}

// TestArchiveScopeCapturesOverlayContent checks durable scope stability and separation.
func TestArchiveScopeCapturesOverlayContent(t *testing.T) {
	base := graph_store.DurableSnapshot{InstanceID: "index", Generation: "graph"}
	facts := graphquery.EnrichedFactSet{Revision: "live", GapCodes: []string{"one"}}
	first, err := archiveScope(base, &facts)
	require.NoError(t, err)
	facts.Revision = "reopened"
	second, err := archiveScope(base, &facts)
	require.NoError(t, err)
	require.Equal(t, first, second)
	facts.GapCodes = []string{"two"}
	changed, err := archiveScope(base, &facts)
	require.NoError(t, err)
	require.NotEqual(t, first, changed)
}

// TestArchiveRequestsDoNotFallBackToLegacyReferences checks an explicit durable request on memory.
func TestArchiveRequestsDoNotFallBackToLegacyReferences(t *testing.T) {
	ctx := t.Context()
	owner, err := NewSession(SessionConfig{Source: graph_memory.New()})
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, owner.Close()) })
	require.NoError(t, owner.WithService(ctx, func(service *Service) error {
		snapshot, err := service.SnapshotIdentity(ctx)
		require.NoError(t, err)
		_, err = service.PublishResultRefs(ctx, toolscontract.ResultReferenceRequest{
			Snapshot: snapshot, ArchivePaths: true, Paths: []toolscontract.GraphPath{{NodeIDs: []string{"node"}}},
		})
		require.ErrorIs(t, err, toolscontract.ErrCapabilityUnavailable)
		return nil
	}))
	_, err = owner.ReadArchivedPaths(ctx, graph_store.PathArchiveScope{}, nil)
	require.ErrorIs(t, err, toolscontract.ErrCapabilityUnavailable)
}
