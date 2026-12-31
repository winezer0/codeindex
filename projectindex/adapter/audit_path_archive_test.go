package adapter

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	codequery "github.com/winezer0/codeindex/tools/queryserv"
	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

// TestAuditSnapshotArchivesIntoPublishedIndex starts with the production audit index preparer.
func TestAuditSnapshotArchivesIntoPublishedIndex(t *testing.T) {
	ctx, root := t.Context(), t.TempDir()
	source := "package sample\nfunc source() string { return \"payload\" }\nfunc caller() { _ = source() }\n"
	require.NoError(t, os.WriteFile(filepath.Join(root, "sample.go"), []byte(source), 0600))
	preparer, err := NewLocalAuditPreparer()
	require.NoError(t, err)
	prepared, err := preparer.Prepare(ctx, root, false)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, prepared.Close(nil)) })

	var publication toolscontract.ResultReferences
	var expected toolscontract.GraphPath
	require.NoError(t, prepared.Queries.WithService(ctx, func(service *codequery.Service) error {
		ids := make(map[string]string, 2)
		for _, name := range []string{"caller", "source"} {
			nodes, err := service.QueryNodes(ctx, toolscontract.NodeCatalogRequest{CatalogPage: toolscontract.CatalogPage{Limit: 16}, Text: name})
			require.NoError(t, err)
			for _, node := range nodes.Nodes {
				if node.Name == name && node.Kind == basetypes.KindFunction {
					ids[name] = node.ID
				}
			}
			require.NotEmpty(t, ids[name])
		}
		result, err := service.QueryFlowPaths(ctx, toolscontract.FlowPathRequest{
			SourceIDs: []string{ids["caller"]}, TargetIDs: []string{ids["source"]},
			FlowQueryOptions: toolscontract.FlowQueryOptions{Profile: basetypes.FlowCall, MaxDepth: 2, Limit: 2},
		})
		require.NoError(t, err)
		require.Len(t, result.Paths, 1)
		expected = result.Paths[0]
		publication, err = service.PublishResultRefs(ctx, toolscontract.ResultReferenceRequest{
			Snapshot: result.SnapshotIdentity, Paths: result.Paths, ArchivePaths: true,
		})
		return err
	}))
	require.Equal(t, []string{expected.ID}, publication.ArchivedPaths)
	require.NoError(t, prepared.Close(nil))

	reopened, err := codequery.OpenReadOnlySession(root, prepared.Path)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, reopened.Close()) })
	result, err := reopened.ReadArchivedPaths(ctx, *publication.ArchiveScope, publication.ArchivedPaths)
	require.NoError(t, err)
	require.Len(t, result, 1)
	require.NoError(t, result[0].Err)
	require.Equal(t, expected.ID, result[0].Path.ID)
	same, err := toolscontract.SameEvidencePath(expected, result[0].Path)
	require.NoError(t, err)
	require.True(t, same)
}
