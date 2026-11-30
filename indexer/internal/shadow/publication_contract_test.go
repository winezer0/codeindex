package shadow

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/winezer0/codeindex/analysiscontract"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_sqlite"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/indexer/internal/sourcewalk"
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/parser/basetypes"
)

type publicationContractStore struct {
	*graph_sqlite.Store
	events []string
}

// BeginShadowLoadContext records an unexpected unscoped transaction entry.
func (s *publicationContractStore) BeginShadowLoadContext(ctx context.Context) error {
	s.events = append(s.events, "unscoped_begin")
	return s.Store.BeginShadowLoadContext(ctx)
}

// BeginShadowLoadForRepoContext records transaction entry on the real backend.
func (s *publicationContractStore) BeginShadowLoadForRepoContext(ctx context.Context, repository scope.RepositoryScope) error {
	s.events = append(s.events, "begin")
	return s.Store.BeginShadowLoadForRepoContext(ctx, repository)
}

// AddShadowMetadataContext records the mandatory freshness publication.
func (s *publicationContractStore) AddShadowMetadataContext(ctx context.Context, mtimes map[string]int64, state graph_store.RepoIndexState) error {
	s.events = append(s.events, "metadata")
	return s.Store.AddShadowMetadataContext(ctx, mtimes, state)
}

// FinishShadowLoadContext records the final transaction boundary.
func (s *publicationContractStore) FinishShadowLoadContext(ctx context.Context) error {
	s.events = append(s.events, "commit")
	return s.Store.FinishShadowLoadContext(ctx)
}

// newPublicationContractStore opens an isolated SQLite publication backend.
func newPublicationContractStore(t *testing.T) *publicationContractStore {
	t.Helper()
	store, err := graph_sqlite.Open(filepath.Join(t.TempDir(), "graph.sqlite"))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, store.Close()) })
	return &publicationContractStore{Store: store}
}

// publicationContractScope creates a root scope with an explicit repository owner.
func publicationContractScope(t *testing.T, repo string) scope.CodeScope {
	t.Helper()
	id, err := scope.BuildScopeID("workspace", repo, ".")
	require.NoError(t, err)
	return scope.CodeScope{WorkspaceID: "workspace", RepoPrefix: repo, ProjectID: ".", ScopeID: id}
}

// addPublicationContractNode inserts one fully scoped source fact.
func addPublicationContractNode(t *testing.T, graph graph_store.ContextGraphWriter, codeScope scope.CodeScope, path string) *basetypes.Node {
	t.Helper()
	node := &basetypes.Node{
		Kind: basetypes.KindFile, Language: basetypes.LanguageGo, Name: path, FilePath: path,
		WorkspaceID: codeScope.WorkspaceID, RepoPrefix: codeScope.RepoPrefix,
		ProjectID: codeScope.ProjectID, ScopeID: codeScope.ScopeID,
	}
	node.InitNodeID()
	require.NoError(t, graph.AddNodeContext(context.Background(), node))
	return node
}

// buildPublicationContractMetadata derives freshness from the supplied graph view.
func buildPublicationContractMetadata(ctx context.Context, files []sourcewalk.WalkedFile, graph graph_store.ContextGraphWriter, codeScope scope.CodeScope) (map[string]int64, graph_store.RepoIndexState, error) {
	stats, err := graph_store.ReadStatsStrict(ctx, graph)
	if err != nil {
		return nil, graph_store.RepoIndexState{}, err
	}
	mtimes := make(map[string]int64, len(files))
	for _, file := range files {
		mtimes[file.Path] = file.MtimeNano
	}
	return mtimes, graph_store.RepoIndexState{
		WorkspaceID: codeScope.WorkspaceID, RepoPrefix: codeScope.RepoPrefix,
		ProjectID: codeScope.ProjectID, ScopeID: codeScope.ScopeID, IndexedAt: 1000,
		NodeCount: stats.TotalNodes, EdgeCount: stats.TotalEdges,
		AnalysisContractSnapshot: analysiscontract.ContractSnapshot(),
	}, nil
}

// TestPublicationMetadataFailurePreservesSource rejects preparation failures before Begin.
func TestPublicationMetadataFailurePreservesSource(t *testing.T) {
	metadataErr := errors.New("metadata preparation failed")
	for _, name := range []string{"missing_builder", "builder_error"} {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			store := newPublicationContractStore(t)
			codeScope := publicationContractScope(t, "repo")
			source := graph_memory.New()
			node := addPublicationContractNode(t, source, codeScope, "source.go")
			sidecars := &graph_store.SidecarSnapshot{}
			result := SwapResult{Active: true, Shadow: source, Disk: store, Sidecars: sidecars}
			manager := &Manager{Graph: store, WorkspaceID: codeScope.WorkspaceID, RepoPrefix: codeScope.RepoPrefix}
			if name == "builder_error" {
				manager.BuildMetadata = func(context.Context, []sourcewalk.WalkedFile, graph_store.ContextGraphWriter) (map[string]int64, graph_store.RepoIndexState, error) {
					store.events = append(store.events, "build")
					return nil, graph_store.RepoIndexState{}, metadataErr
				}
			}
			err := manager.Drain(ctx, &result, nil)
			if name == "missing_builder" {
				require.EqualError(t, err, metadataBuilderUnavailable)
				require.Empty(t, store.events)
			} else {
				require.ErrorIs(t, err, metadataErr)
				require.Equal(t, []string{"build"}, store.events)
			}
			require.False(t, result.MetadataCommitted)
			require.Same(t, sidecars, result.Sidecars)
			nodes, err := graph_store.ReadAllNodesStrict(ctx, source)
			require.NoError(t, err)
			require.Equal(t, []*basetypes.Node{node}, nodes)
		})
	}
}

// TestPublicationEmptyFilesReplacesLedger treats nil and empty files as complete snapshots.
func TestPublicationEmptyFilesReplacesLedger(t *testing.T) {
	for _, test := range []struct {
		name  string
		files []sourcewalk.WalkedFile
	}{
		{name: "nil"},
		{name: "empty", files: []sourcewalk.WalkedFile{}},
	} {
		t.Run(test.name, func(t *testing.T) {
			ctx := context.Background()
			store := newPublicationContractStore(t)
			codeScope := publicationContractScope(t, "repo")
			require.NoError(t, store.RegisterScopeContext(ctx, codeScope))
			old := addPublicationContractNode(t, store, codeScope, "old.go")
			require.NoError(t, store.ReplaceFileMtimesContext(ctx, codeScope.ScopeID, map[string]int64{"old.go": 7}))
			require.NoError(t, store.SetRepoIndexStateContext(ctx, graph_store.RepoIndexState{
				WorkspaceID: codeScope.WorkspaceID, RepoPrefix: codeScope.RepoPrefix,
				ProjectID: codeScope.ProjectID, ScopeID: codeScope.ScopeID, IndexedAt: 1, NodeCount: 1,
			}))
			manager := &Manager{Graph: store, WorkspaceID: codeScope.WorkspaceID, RepoPrefix: codeScope.RepoPrefix}
			manager.BuildMetadata = func(ctx context.Context, files []sourcewalk.WalkedFile, graph graph_store.ContextGraphWriter) (map[string]int64, graph_store.RepoIndexState, error) {
				require.Equal(t, test.files, files)
				store.events = append(store.events, "build")
				return buildPublicationContractMetadata(ctx, files, graph, codeScope)
			}
			result := SwapResult{Active: true, Shadow: graph_memory.New(), Disk: store}
			require.NoError(t, manager.Drain(ctx, &result, test.files))
			require.True(t, result.MetadataCommitted)
			require.Equal(t, []string{"build", "begin", "metadata", "commit"}, store.events)
			mtimes, err := store.FileMtimesContext(ctx, codeScope.ScopeID)
			require.NoError(t, err)
			require.Equal(t, map[string]int64{}, mtimes)
			state, ok, err := store.GetRepoIndexStateContext(ctx, codeScope.ScopeID)
			require.NoError(t, err)
			require.True(t, ok)
			require.Equal(t, graph_store.RepoIndexState{
				WorkspaceID: codeScope.WorkspaceID, RepoPrefix: codeScope.RepoPrefix,
				ProjectID: codeScope.ProjectID, ScopeID: codeScope.ScopeID, IndexedAt: 1000,
				AnalysisContractSnapshot: analysiscontract.ContractSnapshot(),
			}, state)
			got, err := store.GetNodeContext(ctx, old.ID)
			require.NoError(t, err)
			require.Nil(t, got)
		})
	}
}

// TestPublicationMetadataUsesProjectionBeforeBegin excludes another repository from freshness counts.
func TestPublicationMetadataUsesProjectionBeforeBegin(t *testing.T) {
	ctx := context.Background()
	store := newPublicationContractStore(t)
	codeScope := publicationContractScope(t, "repo")
	otherScope := publicationContractScope(t, "other")
	source := graph_memory.New()
	first := addPublicationContractNode(t, source, codeScope, "first.go")
	second := addPublicationContractNode(t, source, codeScope, "second.go")
	other := addPublicationContractNode(t, source, otherScope, "other.go")
	edge := &basetypes.Edge{
		From: first.ID, To: basetypes.ToNodeFromID(second.ID).ToNodeID(), Kind: basetypes.EdgeCalls,
		SourceFile: "first.go", Origin: basetypes.OriginASTResolved,
	}
	require.NoError(t, source.AddEdgeContext(ctx, edge))
	wantEdges, err := graph_store.ReadAllEdgesStrict(ctx, source)
	require.NoError(t, err)
	otherEdge := &basetypes.Edge{
		From: other.ID, To: basetypes.ToNodeFromID(other.ID).ToNodeID(), Kind: basetypes.EdgeCalls,
		SourceFile: "other.go", Origin: basetypes.OriginASTResolved,
	}
	require.NoError(t, source.AddEdgeContext(ctx, otherEdge))
	files := []sourcewalk.WalkedFile{{Path: "first.go", MtimeNano: 11}, {Path: "second.go", MtimeNano: 12}}
	manager := &Manager{Graph: store, WorkspaceID: codeScope.WorkspaceID, RepoPrefix: codeScope.RepoPrefix}
	manager.BuildMetadata = func(ctx context.Context, gotFiles []sourcewalk.WalkedFile, graph graph_store.ContextGraphWriter) (map[string]int64, graph_store.RepoIndexState, error) {
		require.Empty(t, store.events)
		store.events = append(store.events, "build")
		require.Equal(t, files, gotFiles)
		nodes, err := graph_store.ReadAllNodesStrict(ctx, graph)
		require.NoError(t, err)
		require.ElementsMatch(t, []*basetypes.Node{first, second}, nodes)
		edges, err := graph_store.ReadAllEdgesStrict(ctx, graph)
		require.NoError(t, err)
		require.Equal(t, wantEdges, edges)
		return buildPublicationContractMetadata(ctx, gotFiles, graph, codeScope)
	}
	require.NoError(t, manager.PublishGraph(ctx, source, files, graph_store.SidecarSnapshot{}))
	require.Equal(t, []string{"build", "begin", "metadata", "commit"}, store.events)
	state, ok, err := store.GetRepoIndexStateContext(ctx, codeScope.ScopeID)
	require.NoError(t, err)
	require.True(t, ok)
	require.Equal(t, graph_store.RepoIndexState{
		WorkspaceID: codeScope.WorkspaceID, RepoPrefix: codeScope.RepoPrefix,
		ProjectID: codeScope.ProjectID, ScopeID: codeScope.ScopeID, IndexedAt: 1000,
		NodeCount: 2, EdgeCount: 1, AnalysisContractSnapshot: analysiscontract.ContractSnapshot(),
	}, state)
	mtimes, err := store.FileMtimesContext(ctx, codeScope.ScopeID)
	require.NoError(t, err)
	require.Equal(t, map[string]int64{"first.go": 11, "second.go": 12}, mtimes)
}

// TestPublicationBackendRequiresMetadata rejects a backend missing only metadata support.
func TestPublicationBackendRequiresMetadata(t *testing.T) {
	store := newPublicationContractStore(t)
	backend, err := publicationBackend(store)
	require.NoError(t, err)
	require.Same(t, store, backend)
	withoutMetadata := struct {
		graph_store.ContextGraphWriter
		graph_store.ShadowBatchWriter
		graph_store.ScopedShadowSidecarWriter
	}{store, store, store}
	backend, err = publicationBackend(withoutMetadata)
	require.EqualError(t, err, atomicPublicationUnavailable)
	require.Nil(t, backend)
}
