package shadow

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/analysiscontract"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_sqlite"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/indexer/internal/sourcewalk"
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/parser/basetypes"
)

var errPublicationTest = errors.New("injected publication failure")

type failingPublication struct {
	*graph_sqlite.Store
	phase       string
	nodeBatches int
	edgeBatches int
}

// AddShadowBatchContext injects failures after earlier batches may have been staged.
func (s *failingPublication) AddShadowBatchContext(ctx context.Context, nodes []*basetypes.Node, edges []*basetypes.Edge) error {
	if len(nodes) > 0 {
		s.nodeBatches++
	}
	if len(edges) > 0 {
		s.edgeBatches++
	}
	if s.phase == "nodes" && s.nodeBatches == 2 || s.phase == "edges" && s.edgeBatches == 2 {
		return errPublicationTest
	}
	return s.Store.AddShadowBatchContext(ctx, nodes, edges)
}

// AddShadowImportBindingsContext injects a binding staging failure.
func (s *failingPublication) AddShadowImportBindingsContext(ctx context.Context, rows []graph_store.ImportBinding) error {
	if s.phase == "bindings" {
		return errPublicationTest
	}
	return s.Store.AddShadowImportBindingsContext(ctx, rows)
}

// AddShadowSidecarsContext injects a sidecar staging failure.
func (s *failingPublication) AddShadowSidecarsContext(ctx context.Context, rows graph_store.SidecarSnapshot) error {
	if s.phase == "sidecars" {
		return errPublicationTest
	}
	return s.Store.AddShadowSidecarsContext(ctx, rows)
}

// AddShadowMetadataContext injects a metadata staging failure.
func (s *failingPublication) AddShadowMetadataContext(ctx context.Context, mtimes map[string]int64, state graph_store.RepoIndexState) error {
	if s.phase == "metadata" {
		return errPublicationTest
	}
	return s.Store.AddShadowMetadataContext(ctx, mtimes, state)
}

// FinishShadowLoadContext injects a failure before the transaction commits.
func (s *failingPublication) FinishShadowLoadContext(ctx context.Context) error {
	if s.phase == "commit" {
		return errPublicationTest
	}
	return s.Store.FinishShadowLoadContext(ctx)
}

// TestPublicationFailurePreservesSourceAndAllowsRetry checks rollback and source ownership together.
func TestPublicationFailurePreservesSourceAndAllowsRetry(t *testing.T) {
	t.Setenv("GORTEX_SHADOW_BATCH_SIZE", "1000")
	for _, phase := range []string{"nodes", "edges", "bindings", "sidecars", "metadata", "commit"} {
		t.Run(phase, func(t *testing.T) {
			ctx := context.Background()
			disk, err := graph_sqlite.Open(filepath.Join(t.TempDir(), "graph.sqlite"))
			require.NoError(t, err)
			t.Cleanup(func() { require.NoError(t, disk.Close()) })
			id, err := scope.BuildScopeID("workspace", "repo", "project")
			require.NoError(t, err)
			codeScope := scope.CodeScope{WorkspaceID: "workspace", RepoPrefix: "repo", ProjectID: "project", ScopeID: id}
			require.NoError(t, disk.RegisterScopeContext(ctx, codeScope))
			old := &basetypes.Node{Kind: basetypes.KindFile, Name: "old.go", FilePath: "old.go", WorkspaceID: "workspace", RepoPrefix: "repo", ProjectID: "project", ScopeID: id}
			old.InitNodeID()
			require.NoError(t, disk.AddNodeContext(ctx, old))
			source := graph_memory.New()
			node := *old
			node.Name, node.FilePath = "new.go", "new.go"
			node.InitNodeID()
			require.NoError(t, source.AddNodeContext(ctx, &node))
			binding := graph_store.ImportBinding{WorkspaceID: "workspace", RepoPrefix: "repo", ProjectID: "project", ScopeID: id, FilePath: "new.go", Language: basetypes.LanguageGo, ImportSiteID: basetypes.BuildImportSiteID(basetypes.ImportBindingSourceParserHeuristic, "new.go", 1, 1), ImportPath: "example.com/lib", LocalName: "lib", ImportedName: "lib", StartLine: 1, StartCol: 1, BindingKind: basetypes.ImportBindingKindPackage, ResolutionSource: basetypes.ImportBindingSourceParserHeuristic}
			require.NoError(t, source.ReplaceImportBindingsInScopeContext(ctx, codeScope, "new.go", []graph_store.ImportBinding{binding}))
			configured := binding
			configured.FilePath = "old.go"
			configured.ResolutionSource = basetypes.ImportBindingSourceUserConfig
			configured.ImportSiteID = basetypes.BuildImportSiteID(configured.ResolutionSource, configured.FilePath, 1, 1)
			configured.CandidateUnitIDs = graph_store.NormalizeImportCandidates(nil)
			require.NoError(t, disk.ReplaceImportBindingsInScopeContext(ctx, codeScope, "old.go", []graph_store.ImportBinding{configured}))
			other := *old
			other.RepoPrefix = "other"
			other.ScopeID, err = scope.BuildScopeID("workspace", "other", "project")
			require.NoError(t, err)
			other.InitNodeID()
			require.NoError(t, disk.AddNodeContext(ctx, &other))
			target := basetypes.ToNodeFromID(node.ID)
			edge := &basetypes.Edge{From: node.ID, To: target.ToNodeID(), Kind: basetypes.EdgeCalls, SourceFile: "new.go", Origin: basetypes.OriginASTResolved}
			require.NoError(t, source.AddEdgeContext(ctx, edge))
			wantIDs := map[string]bool{node.ID: true}
			for i := 0; i < 1000; i++ {
				extra := node
				extra.Name = fmt.Sprintf("extra%d.go", i)
				extra.FilePath = extra.Name
				extra.InitNodeID()
				require.NoError(t, source.AddNodeContext(ctx, &extra))
				wantIDs[extra.ID] = true
				extraEdge := *edge
				extraEdge.Line = i + 1
				require.NoError(t, source.AddEdgeContext(ctx, &extraEdge))
			}
			backend := &failingPublication{Store: disk, phase: phase}
			count := &atomic.Int32{}
			manager := &Manager{Graph: backend, IndexCount: count, WorkspaceID: "workspace", RepoPrefix: "repo"}
			result, err := manager.Swap(ctx, 1)
			require.NoError(t, err)
			require.True(t, result.Active)
			result.Shadow = source
			manager.BuildMetadata = func(context.Context, []sourcewalk.WalkedFile, graph_store.ContextGraphWriter) (map[string]int64, graph_store.RepoIndexState, error) {
				return map[string]int64{"new.go": 1}, graph_store.RepoIndexState{ScopeID: id, WorkspaceID: "workspace", RepoPrefix: "repo", ProjectID: "project", IndexedAt: 1, AnalysisContractSnapshot: analysiscontract.ContractSnapshot()}, nil
			}
			files := []sourcewalk.WalkedFile{}
			stop := make(chan struct{})
			var readers sync.WaitGroup
			readers.Add(1)
			go func() {
				defer readers.Done()
				ticker := time.NewTicker(time.Millisecond)
				defer ticker.Stop()
				for {
					select {
					case <-stop:
						return
					case <-ticker.C:
					}
					for range source.SnapshotNodes() {
						break
					}
					for range source.SnapshotEdges() {
						break
					}
					source.SnapshotImportBindings()
				}
			}()
			t.Cleanup(func() { close(stop); readers.Wait() })
			require.ErrorIs(t, manager.Drain(ctx, &result, files), errPublicationTest)
			require.Zero(t, count.Load())
			retrySwap, err := manager.Swap(ctx, 1)
			require.NoError(t, err)
			require.True(t, retrySwap.Active)
			nodes := 0
			for got := range source.SnapshotNodes() {
				require.True(t, wantIDs[got.ID], got.ID)
				nodes++
			}
			require.Equal(t, len(wantIDs), nodes)
			require.Len(t, source.SnapshotImportBindings(), 1)
			edges := 0
			for got := range source.SnapshotEdges() {
				require.Equal(t, edge.From, got.From)
				require.Equal(t, edge.To, got.To)
				require.Equal(t, edge.Kind, got.Kind)
				edges++
			}
			require.Equal(t, 1001, edges)
			got, err := disk.GetNodeContext(ctx, old.ID)
			require.NoError(t, err)
			require.NotNil(t, got)
			backend.phase = ""
			require.NoError(t, manager.Drain(ctx, &result, files))
			got, err = disk.GetNodeContext(ctx, old.ID)
			require.NoError(t, err)
			require.Nil(t, got)
			got, err = disk.GetNodeContext(ctx, node.ID)
			require.NoError(t, err)
			require.NotNil(t, got)
			require.Empty(t, source.SnapshotImportBindings())
			for range source.SnapshotNodes() {
				t.Fatal("committed source was not released")
			}
			// Empty publication removes only the current repository's generated facts.
			require.NoError(t, manager.PublishGraph(ctx, source, files, graph_store.SidecarSnapshot{}))
			got, err = disk.GetNodeContext(ctx, node.ID)
			require.NoError(t, err)
			require.Nil(t, got)
			otherGot, err := disk.GetNodeContext(ctx, other.ID)
			require.NoError(t, err)
			require.NotNil(t, otherGot)
			configuredGot, err := disk.ListImportBindingsInScopeContext(ctx, codeScope, "old.go")
			require.NoError(t, err)
			require.Equal(t, []graph_store.ImportBinding{configured}, configuredGot)
		})
	}
}

// TestPublicationRejectsMissingCapabilities verifies rejection before source consumption.
func TestPublicationRejectsMissingCapabilities(t *testing.T) {
	_, err := publicationBackend(graph_memory.New())
	require.EqualError(t, err, atomicPublicationUnavailable)
}

// TestPublishMemoryGraph keeps the direct atomic memory publication path covered.
func TestPublishMemoryGraph(t *testing.T) {
	ctx := context.Background()
	target, source := graph_memory.New(), graph_memory.New()
	manager := &Manager{Graph: target}
	require.NoError(t, manager.PublishGraph(ctx, source, nil, graph_store.SidecarSnapshot{}))
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	require.ErrorIs(t, manager.PublishGraph(cancelled, source, nil, graph_store.SidecarSnapshot{}), context.Canceled)
}

func TestPublishNativeGraphRetainsNestedSourceScope(t *testing.T) {
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "graph.sqlite")
	disk, err := graph_sqlite.Open(path)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, disk.Close()) })
	scopeID, err := scope.BuildScopeID("workspace", "repo", "nested")
	require.NoError(t, err)
	makeNode := func(name string) *basetypes.Node {
		node := &basetypes.Node{Kind: basetypes.KindFunction, Name: name, FilePath: "nested/fixture.go", StartLine: 1,
			WorkspaceID: "workspace", RepoPrefix: "repo", ProjectID: "nested", ScopeID: scopeID, Language: basetypes.LanguageGo}
		node.ID = node.IdentityTarget().NativeNodeID()
		return node
	}
	source, target := makeNode("source"), makeNode("target")
	stage := graph_memory.New()
	require.NoError(t, stage.AddBatchContext(ctx, []*basetypes.Node{source, target}, []*basetypes.Edge{{
		From: source.ID, To: target.ID, Kind: basetypes.EdgeCalls, SourceFile: source.FilePath, Line: 3,
	}}))
	manager := &Manager{Graph: disk, WorkspaceID: "workspace", RepoPrefix: "repo",
		BuildMetadata: func(context.Context, []sourcewalk.WalkedFile, graph_store.ContextGraphWriter) (map[string]int64, graph_store.RepoIndexState, error) {
			return nil, graph_store.RepoIndexState{ScopeID: scopeID, WorkspaceID: "workspace", RepoPrefix: "repo", ProjectID: "nested",
				IndexedAt: 1, AnalysisContractSnapshot: analysiscontract.ContractSnapshot()}, nil
		}}
	require.NoError(t, manager.PublishGraph(ctx, stage, nil, graph_store.SidecarSnapshot{}))
	require.NoError(t, graph_store.AuditGraphContext(ctx, disk))
	require.NoError(t, disk.Close())
	reader, err := graph_sqlite.OpenReadOnly(path)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, reader.Close()) })
	edges, err := reader.GetOutEdgesContext(ctx, source.ID)
	require.NoError(t, err)
	require.Len(t, edges, 1)
	require.Equal(t, target.ID, edges[0].To)
	require.Equal(t, scopeID, edges[0].Meta[basetypes.MetaScopeID])
	require.Equal(t, "nested", edges[0].Meta[basetypes.MetaProjectID])
}

// TestShadowLifecycleGuards covers inactive, repeated and stale-contract decisions.
func TestShadowLifecycleGuards(t *testing.T) {
	ctx := context.Background()
	memory := graph_memory.New()
	manager := &Manager{Graph: memory}
	result, err := manager.Swap(ctx, 1)
	require.NoError(t, err)
	require.False(t, result.Active)
	require.Same(t, memory, manager.Graph)
	require.NoError(t, manager.Drain(ctx, &result, nil))
	manager.ContextContractRebuild = true
	_, err = manager.Swap(ctx, 1)
	require.Error(t, err)
	disk, err := graph_sqlite.Open(filepath.Join(t.TempDir(), "graph.sqlite"))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, disk.Close()) })
	manager = &Manager{Graph: disk, IndexCount: &atomic.Int32{}}
	manager.IndexCount.Store(1)
	result, err = manager.Swap(ctx, 1)
	require.NoError(t, err)
	require.False(t, result.Active)
	manager.IndexCount.Store(0)
	result, err = manager.Swap(ctx, MaxFileCount()+1)
	require.NoError(t, err)
	require.False(t, result.Active)
	result, err = manager.Swap(ctx, 1)
	require.NoError(t, err)
	require.True(t, result.Active)
	require.Same(t, disk, result.Disk)
	bare := struct {
		graph_store.ContextGraphWriter
		graph_store.ShadowLoadCapable
	}{memory, disk}
	manager.Graph = bare
	_, err = manager.Swap(ctx, 1)
	require.EqualError(t, err, atomicPublicationUnavailable)
	require.EqualError(t, manager.Drain(ctx, &SwapResult{Active: true, Disk: bare}, nil), atomicPublicationUnavailable)
}
