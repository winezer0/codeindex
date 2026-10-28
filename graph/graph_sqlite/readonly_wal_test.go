package graph_sqlite

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/analysiscontract"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// TestReadOnlyObservesLiveWAL verifies committed frames are visible without granting write access.
func TestReadOnlyObservesLiveWAL(t *testing.T) {
	path := filepath.ToSlash(filepath.Join(t.TempDir(), "wal.sqlite"))
	w, err := Open(path)
	require.NoError(t, err)
	defer w.Close()
	_, err = w.db.Exec(`PRAGMA wal_autocheckpoint=0`)
	require.NoError(t, err)
	codeScope := testEvictScope("repo")
	node := &basetypes.Node{Kind: basetypes.KindFunction, Name: "Live", ScopeID: codeScope.ScopeID, WorkspaceID: codeScope.WorkspaceID, RepoPrefix: codeScope.RepoPrefix, ProjectID: codeScope.ProjectID}
	node.InitNodeID()
	require.NoError(t, w.AddNodeContext(t.Context(), node))
	require.NoError(t, w.SetRepoIndexStateContext(t.Context(), graph_store.RepoIndexState{ScopeID: codeScope.ScopeID, WorkspaceID: codeScope.WorkspaceID, RepoPrefix: codeScope.RepoPrefix, ProjectID: codeScope.ProjectID, AnalysisContractSnapshot: analysiscontract.ContractSnapshot()}))
	r, err := OpenReadOnly(path)
	require.NoError(t, err)
	defer r.Close()
	got, err := r.GetNodeContext(t.Context(), node.ID)
	require.NoError(t, err)
	require.Equal(t, "Live", got.Name)
	stats, err := r.CollectStorageStats(t.Context())
	require.NoError(t, err)
	require.Positive(t, stats.WALBytes)
	require.False(t, stats.FilesystemSampledAt.Before(stats.CollectedAt))
	_, err = r.db.Exec(`DELETE FROM nodes`)
	require.Error(t, err)
}
