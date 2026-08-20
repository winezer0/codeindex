// Package storetest provides a conformance test suite that every
// graph_store.Store implementation MUST pass. Each backend (in-memory,
// bbolt-on-disk, SQLite-on-disk, remote-network-client) has a thin
// _test.go that calls RunConformance(t, factory) and inherits the
// full battery.
//
// The contract this package encodes is the union of behaviour the
// rest of gortex depends on from *graph_store.Graph today. New Store
// implementations are expected to satisfy every test before they can
// be considered a drop-in replacement.
package storetest

import (
	"context"
	"fmt"
	"sort"
	"sync"
	"testing"

	"github.com/winezer0/codeindex/graph/estimate"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/graph/repoutils"
	"github.com/winezer0/codeindex/graphsidecar"
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/parser/basetypes"
)

// ConformanceStore is the store contract exercised by the backend conformance
// suite. All reads use the cancellation-aware ContextReader surface.
type ConformanceStore interface {
	graph_store.Store
	graph_store.ContextNodeQueryReader
	RepoMemoryEstimate(string) estimate.RepoMemoryEstimate
	AllRepoMemoryEstimates() map[string]estimate.RepoMemoryEstimate
}

var conformanceContext = context.Background()

type conformanceStore struct{ ConformanceStore }

func newConformanceStore(t *testing.T, factory Factory) conformanceStore {
	t.Helper()
	return conformanceStore{ConformanceStore: factory(t)}
}

func registerConformanceSidecarScopes(t *testing.T, store ConformanceStore) (string, string) {
	t.Helper()
	registry, ok := store.(graph_store.ScopeRegistry)
	if !ok {
		t.Skip("sidecar backend must implement ScopeRegistry")
	}
	ids := make([]string, 2)
	for i, label := range []string{"repoA", "repoB"} {
		workspaceID := "conformance-workspace-" + label
		repositoryID := "conformance-repository-" + label
		id, err := scope.BuildScopeID(workspaceID, repositoryID, ".")
		if err != nil {
			t.Fatalf("BuildScopeID(%s): %v", label, err)
		}
		if err := registry.RegisterScopeContext(conformanceContext, scope.CodeScope{
			ScopeID: id, WorkspaceID: workspaceID, RepositoryID: repositoryID,
			RepoPrefix: label, ProjectID: ".",
		}); err != nil {
			t.Fatalf("RegisterScopeContext(%s): %v", label, err)
		}
		ids[i] = id
	}
	return ids[0], ids[1]
}

func conformanceRepositoryScope(repo string) scope.RepositoryScope {
	return scope.RepositoryScope{WorkspaceID: "conformance-workspace-" + repo, RepositoryID: "conformance-repository-" + repo, RepoPrefix: repo}
}

func readNode(s graph_store.ContextReader, id string) *basetypes.Node {
	v, err := s.GetNodeContext(conformanceContext, id)
	if err != nil {
		panic(err)
	}
	return v
}
func readNodeByQualName(s graph_store.ContextReader, name string) *basetypes.Node {
	v, err := s.GetNodeByQualNameContext(conformanceContext, name)
	if err != nil {
		panic(err)
	}
	return v
}
func readOutEdges(s graph_store.ContextReader, id string) []*basetypes.Edge {
	v, err := s.GetOutEdgesContext(conformanceContext, id)
	if err != nil {
		panic(err)
	}
	return v
}
func readInEdges(s graph_store.ContextReader, id string) []*basetypes.Edge {
	v, err := s.GetInEdgesContext(conformanceContext, id)
	if err != nil {
		panic(err)
	}
	return v
}
func readOutEdgesByNodeIDs(s graph_store.ContextReader, ids []string) map[string][]*basetypes.Edge {
	v, err := s.GetOutEdgesByNodeIDsContext(conformanceContext, ids)
	if err != nil {
		panic(err)
	}
	return v
}
func readInEdgesByNodeIDs(s graph_store.ContextReader, ids []string) map[string][]*basetypes.Edge {
	v, err := s.GetInEdgesByNodeIDsContext(conformanceContext, ids)
	if err != nil {
		panic(err)
	}
	return v
}
func readAllNodes(s graph_store.ContextReader) []*basetypes.Node {
	v, err := s.AllNodesContext(conformanceContext)
	if err != nil {
		panic(err)
	}
	return v
}
func readAllEdges(s graph_store.ContextReader) []*basetypes.Edge {
	v, err := s.AllEdgesContext(conformanceContext)
	if err != nil {
		panic(err)
	}
	return v
}
func readEdgesByKind(s graph_store.ContextReader, kind basetypes.EdgeKind) []*basetypes.Edge {
	v, err := s.EdgesByKindContext(conformanceContext, kind)
	if err != nil {
		panic(err)
	}
	return v
}
func readNodesByKind(s graph_store.ContextReader, kind basetypes.NodeKind) []*basetypes.Node {
	v, err := s.NodesByKindContext(conformanceContext, kind)
	if err != nil {
		panic(err)
	}
	return v
}
func readUnresolvedEdges(s graph_store.ContextReader) []*basetypes.Edge {
	v, err := s.EdgesWithUnresolvedTargetContext(conformanceContext)
	if err != nil {
		panic(err)
	}
	return v
}
func readNodeCount(s graph_store.ContextReader) int {
	v, err := s.NodeCountContext(conformanceContext)
	if err != nil {
		panic(err)
	}
	return v
}
func readEdgeCount(s graph_store.ContextReader) int {
	v, err := s.EdgeCountContext(conformanceContext)
	if err != nil {
		panic(err)
	}
	return v
}
func readStats(s graph_store.ContextReader) graph_store.GraphStats {
	v, err := s.StatsContext(conformanceContext)
	if err != nil {
		panic(err)
	}
	return v
}
func readRepoStats(s graph_store.ContextReader) map[string]graph_store.GraphStats {
	v, err := s.RepoStatsContext(conformanceContext)
	if err != nil {
		panic(err)
	}
	return v
}
func readRepoPrefixValues(s graph_store.ContextReader) []string {
	nodes, err := s.AllNodesContext(conformanceContext)
	if err != nil {
		panic(err)
	}
	seen := make(map[string]struct{})
	for _, node := range nodes {
		if node != nil && node.RepoPrefix != "" {
			seen[node.RepoPrefix] = struct{}{}
		}
	}
	v := make([]string, 0, len(seen))
	for repo := range seen {
		v = append(v, repo)
	}
	sort.Strings(v)
	return v
}
func readEdgesByRepoPrefix(s graph_store.ContextReader, repo string) []*basetypes.Edge {
	if repo == "" {
		return nil
	}
	nodes := readNodesByRepoPrefix(s, repo)
	ids := make([]string, 0, len(nodes))
	for _, node := range nodes {
		if node != nil && node.ID != "" {
			ids = append(ids, node.ID)
		}
	}
	byNode, err := s.GetOutEdgesByNodeIDsContext(conformanceContext, ids)
	if err != nil {
		panic(err)
	}
	v := make([]*basetypes.Edge, 0)
	for _, edges := range byNode {
		v = append(v, edges...)
	}
	return v
}
func readFileNodes(s graph_store.ContextReader, file string) []*basetypes.Node {
	v, err := s.GetFileNodesContext(conformanceContext, file)
	if err != nil {
		panic(err)
	}
	return v
}
func readNodesByRepoPrefix(s graph_store.ContextReader, repo string) []*basetypes.Node {
	if repo == "" {
		return nil
	}
	reader, ok := s.(graph_store.ContextNodeQueryReader)
	if !ok {
		panic(graph_store.ErrContextReaderUnavailable)
	}
	v, err := reader.QueryNodesContext(conformanceContext, graph_store.NodeQuery{RepoPrefixes: []string{repo}})
	if err != nil {
		panic(err)
	}
	return v
}
func readFindNodesByName(s graph_store.ContextReader, name string) []*basetypes.Node {
	v, err := s.FindNodesByNameContext(conformanceContext, name)
	if err != nil {
		panic(err)
	}
	return v
}
func readNodesByNameAndRepoPrefix(s graph_store.ContextReader, name, repo string) []*basetypes.Node {
	v := readNodesByRepoPrefix(s, repo)
	filtered := make([]*basetypes.Node, 0, len(v))
	for _, node := range v {
		if node != nil && node.Name == name {
			filtered = append(filtered, node)
		}
	}
	return filtered
}
func readFindNodesByNameContaining(s graph_store.ContextReader, text string, limit int) []*basetypes.Node {
	v, err := s.FindNodesByNameContainingContext(conformanceContext, text, limit)
	if err != nil {
		panic(err)
	}
	return v
}
func readNodesByIDs(s graph_store.ContextReader, ids []string) map[string]*basetypes.Node {
	v, err := s.GetNodesByIDsContext(conformanceContext, ids)
	if err != nil {
		panic(err)
	}
	return v
}
func readFindNodesByNames(s graph_store.ContextReader, names []string) map[string][]*basetypes.Node {
	v, err := s.FindNodesByNamesContext(conformanceContext, names)
	if err != nil {
		panic(err)
	}
	return v
}

// Factory constructs a new empty Store. RunConformance calls it multiple
// times across subtests; each call must yield an independent store with
// no leakage from prior runs. Backends with disk-backed state should use
// t.TempDir() internally for isolation.
type Factory func(t *testing.T) ConformanceStore

// RunConformance runs the full conformance test suite against the Store
// produced by factory. Backends call it from their own package's _test.go.
func RunConformance(t *testing.T, factory Factory) {
	t.Helper()
	t.Run("AddGetNode", func(t *testing.T) { testAddGetNode(t, factory) })
	t.Run("AddGetEdge", func(t *testing.T) { testAddGetEdge(t, factory) })
	t.Run("AddNodeIdempotent", func(t *testing.T) { testAddNodeIdempotent(t, factory) })
	t.Run("AddEdgeIdempotent", func(t *testing.T) { testAddEdgeIdempotent(t, factory) })
	t.Run("AddEdgeLineDisambiguates", func(t *testing.T) { testAddEdgeLineDisambiguates(t, factory) })
	t.Run("AddBatch", func(t *testing.T) { testAddBatch(t, factory) })
	t.Run("RemoveEdge", func(t *testing.T) { testRemoveEdge(t, factory) })
	t.Run("EvictFile", func(t *testing.T) { testEvictFile(t, factory) })
	t.Run("EvictFile_NoNodes", func(t *testing.T) { testEvictFileNoNodes(t, factory) })
	t.Run("EvictRepo", func(t *testing.T) { testEvictRepo(t, factory) })
	t.Run("EvictRepo_NoNodes", func(t *testing.T) { testEvictRepoNoNodes(t, factory) })
	t.Run("NodeAndEdgeCount", func(t *testing.T) { testNodeAndEdgeCount(t, factory) })
	t.Run("AllNodesAndEdges", func(t *testing.T) { testAllNodesAndEdges(t, factory) })
	t.Run("FindNodesByName", func(t *testing.T) { testFindNodesByName(t, factory) })
	t.Run("QueryNodesByNameAndRepoPrefix", func(t *testing.T) { testQueryNodesByNameAndRepoPrefix(t, factory) })
	t.Run("FindNodesByNameContaining", func(t *testing.T) { testFindNodesByNameContaining(t, factory) })
	t.Run("GetFileNodes", func(t *testing.T) { testGetFileNodes(t, factory) })
	t.Run("QueryNodesByRepoPrefix", func(t *testing.T) { testQueryNodesByRepoPrefix(t, factory) })
	t.Run("QueryEdgesByRepoPrefix", func(t *testing.T) { testQueryEdgesByRepoPrefix(t, factory) })
	t.Run("GetNodeByQualName", func(t *testing.T) { testGetNodeByQualName(t, factory) })
	t.Run("Stats", func(t *testing.T) { testStats(t, factory) })
	t.Run("RepoStats", func(t *testing.T) { testRepoStats(t, factory) })
	t.Run("QueryRepoPrefixValues", func(t *testing.T) { testQueryRepoPrefixValues(t, factory) })
	t.Run("SetEdgeProvenance", func(t *testing.T) { testSetEdgeProvenance(t, factory) })
	t.Run("SetEdgeProvenanceBatch", func(t *testing.T) { testSetEdgeProvenanceBatch(t, factory) })
	t.Run("ReindexEdge", func(t *testing.T) { testReindexEdge(t, factory) })
	t.Run("ReindexEdges", func(t *testing.T) { testReindexEdges(t, factory) })
	t.Run("Concurrency", func(t *testing.T) { testConcurrency(t, factory) })
	t.Run("EdgeIdentityRevisions", func(t *testing.T) { testEdgeIdentityRevisions(t, factory) })
	t.Run("VerifyEdgeIdentities", func(t *testing.T) { testVerifyEdgeIdentities(t, factory) })
	t.Run("RepoMemoryEstimate", func(t *testing.T) { testRepoMemoryEstimate(t, factory) })
	t.Run("AllRepoMemoryEstimates", func(t *testing.T) { testAllRepoMemoryEstimates(t, factory) })
	t.Run("MetaPreserved", func(t *testing.T) { testMetaPreserved(t, factory) })
	t.Run("EmptyStore", func(t *testing.T) { testEmptyStore(t, factory) })
	t.Run("EdgesByKind", func(t *testing.T) { testEdgesByKind(t, factory) })
	t.Run("NodesByKind", func(t *testing.T) { testNodesByKind(t, factory) })
	t.Run("EdgesWithUnresolvedTarget", func(t *testing.T) { testEdgesWithUnresolvedTarget(t, factory) })
	t.Run("GetNodesByIDs", func(t *testing.T) { testGetNodesByIDs(t, factory) })
	t.Run("FindNodesByNames", func(t *testing.T) { testFindNodesByNames(t, factory) })
	t.Run("GetEdgesByNodeIDs", func(t *testing.T) { testGetEdgesByNodeIDs(t, factory) })
	t.Run("DeadCodeCandidator", func(t *testing.T) { testDeadCodeCandidator(t, factory) })
	t.Run("NodeFanAggregator", func(t *testing.T) { testNodeFanAggregator(t, factory) })
	t.Run("ChurnEnrichmentSidecar", func(t *testing.T) { testChurnEnrichmentSidecar(t, factory) })
	t.Run("CoverageEnrichmentSidecar", func(t *testing.T) { testCoverageEnrichmentSidecar(t, factory) })
	t.Run("ReleaseEnrichmentSidecar", func(t *testing.T) { testReleaseEnrichmentSidecar(t, factory) })
	t.Run("BlameEnrichmentSidecar", func(t *testing.T) { testBlameEnrichmentSidecar(t, factory) })
	t.Run("ContractBridgeRoundTrip", func(t *testing.T) { testContractBridgeRoundTrip(t, factory) })
}

// -- fixture helpers ---------------------------------------------------

func mkNode(id, name, file string, kind basetypes.NodeKind) *basetypes.Node {
	return &basetypes.Node{
		ID:        id,
		Kind:      kind,
		Name:      name,
		FilePath:  file,
		StartLine: 1,
		EndLine:   10,
		Language:  "go",
	}
}

func mkRepoNode(id, name, file, repo string, kind basetypes.NodeKind) *basetypes.Node {
	n := mkNode(id, name, file, kind)
	repository := conformanceRepositoryScope(repo)
	n.RepoPrefix = repository.RepoPrefix
	n.WorkspaceID = repository.WorkspaceID
	n.RepositoryID = repository.RepositoryID
	n.ProjectID = "."
	scopeID, err := scope.BuildScopeID(repository.WorkspaceID, repository.RepositoryID, n.ProjectID)
	if err != nil {
		panic(err)
	}
	n.ScopeID = scopeID
	return n
}

func mkEdge(from, to string, kind basetypes.EdgeKind) *basetypes.Edge {
	return &basetypes.Edge{
		From: from, To: to, Kind: kind,
		SourceFile: "test.go", Line: 1,
		Confidence: 1.0,
		Origin:     basetypes.OriginASTResolved,
	}
}

func sortNodeIDs(nodes []*basetypes.Node) []string {
	ids := make([]string, 0, len(nodes))
	for _, n := range nodes {
		if n != nil {
			ids = append(ids, n.ID)
		}
	}
	sort.Strings(ids)
	return ids
}

func sortEdgeKeys(edges []*basetypes.Edge) []string {
	keys := make([]string, 0, len(edges))
	for _, e := range edges {
		if e != nil {
			keys = append(keys, fmt.Sprintf("%s|%s|%s|%d", e.From, e.To, e.Kind, e.Line))
		}
	}
	sort.Strings(keys)
	return keys
}

// -- individual subtests ----------------------------------------------

func testAddGetNode(t *testing.T, factory Factory) {
	t.Helper()
	s := newConformanceStore(t, factory)
	n := mkNode("a.go::Foo", "Foo", "a.go", basetypes.KindFunction)
	s.AddNodeContext(conformanceContext, n)
	got := readNode(s, "a.go::Foo")
	if got == nil {
		t.Fatalf("GetNode returned nil for inserted node")
		return
	}
	if got.Name != "Foo" || got.FilePath != "a.go" || got.Kind != basetypes.KindFunction {
		t.Fatalf("round-trip mismatch: %+v", got)
	}
	if readNode(s, "missing") != nil {
		t.Fatalf("GetNode should return nil for missing key")
	}
}

func testAddGetEdge(t *testing.T, factory Factory) {
	t.Helper()
	s := newConformanceStore(t, factory)
	s.AddNodeContext(conformanceContext, mkNode("a", "A", "x.go", basetypes.KindFunction))
	s.AddNodeContext(conformanceContext, mkNode("b", "B", "x.go", basetypes.KindFunction))
	s.AddEdgeContext(conformanceContext, mkEdge("a", "b", basetypes.EdgeCalls))

	out := readOutEdges(s, "a")
	if len(out) != 1 || out[0].To != "b" {
		t.Fatalf("GetOutEdges(a) = %+v, want one edge to b", out)
	}
	in := readInEdges(s, "b")
	if len(in) != 1 || in[0].From != "a" {
		t.Fatalf("GetInEdges(b) = %+v, want one edge from a", in)
	}
}

func testAddNodeIdempotent(t *testing.T, factory Factory) {
	t.Helper()
	s := newConformanceStore(t, factory)
	n := mkNode("dup", "Dup", "x.go", basetypes.KindFunction)
	s.AddNodeContext(conformanceContext, n)
	s.AddNodeContext(conformanceContext, n)
	s.AddNodeContext(conformanceContext, n)
	if readNodeCount(s) != 1 {
		t.Fatalf("NodeCount after 3x add = %d, want 1", readNodeCount(s))
	}
}

func testAddEdgeIdempotent(t *testing.T, factory Factory) {
	t.Helper()
	s := newConformanceStore(t, factory)
	s.AddNodeContext(conformanceContext, mkNode("a", "A", "x.go", basetypes.KindFunction))
	s.AddNodeContext(conformanceContext, mkNode("b", "B", "x.go", basetypes.KindFunction))
	e := mkEdge("a", "b", basetypes.EdgeCalls)
	s.AddEdgeContext(conformanceContext, e)
	s.AddEdgeContext(conformanceContext, e)
	s.AddEdgeContext(conformanceContext, e)
	if got := len(readOutEdges(s, "a")); got != 1 {
		t.Fatalf("OutEdges after 3x add = %d, want 1", got)
	}
}

func testAddEdgeLineDisambiguates(t *testing.T, factory Factory) {
	t.Helper()
	s := newConformanceStore(t, factory)
	s.AddNodeContext(conformanceContext, mkNode("a", "A", "x.go", basetypes.KindFunction))
	s.AddNodeContext(conformanceContext, mkNode("b", "B", "x.go", basetypes.KindFunction))
	e1 := mkEdge("a", "b", basetypes.EdgeCalls)
	e1.Line = 1
	e2 := mkEdge("a", "b", basetypes.EdgeCalls)
	e2.Line = 5
	s.AddEdgeContext(conformanceContext, e1)
	s.AddEdgeContext(conformanceContext, e2)
	if got := len(readOutEdges(s, "a")); got != 2 {
		t.Fatalf("OutEdges with different lines = %d, want 2", got)
	}
}

func testAddBatch(t *testing.T, factory Factory) {
	t.Helper()
	s := newConformanceStore(t, factory)
	nodes := []*basetypes.Node{
		mkNode("a", "A", "x.go", basetypes.KindFunction),
		mkNode("b", "B", "x.go", basetypes.KindFunction),
		mkNode("c", "C", "y.go", basetypes.KindType),
	}
	edges := []*basetypes.Edge{
		mkEdge("a", "b", basetypes.EdgeCalls),
		mkEdge("b", "c", basetypes.EdgeReferences),
	}
	s.AddBatchContext(conformanceContext, nodes, edges)
	if readNodeCount(s) != 3 {
		t.Fatalf("NodeCount after AddBatch = %d, want 3", readNodeCount(s))
	}
	if readEdgeCount(s) != 2 {
		t.Fatalf("EdgeCount after AddBatch = %d, want 2", readEdgeCount(s))
	}
}

func testRemoveEdge(t *testing.T, factory Factory) {
	t.Helper()
	s := newConformanceStore(t, factory)
	s.AddNodeContext(conformanceContext, mkNode("a", "A", "x.go", basetypes.KindFunction))
	s.AddNodeContext(conformanceContext, mkNode("b", "B", "x.go", basetypes.KindFunction))
	e := mkEdge("a", "b", basetypes.EdgeCalls)
	s.AddEdgeContext(conformanceContext, e)
	removed, err := s.RemoveEdgeContext(conformanceContext, "a", "b", basetypes.EdgeCalls)
	if err != nil || !removed {
		t.Fatalf("RemoveEdge returned false for existing edge")
	}
	if len(readOutEdges(s, "a")) != 0 {
		t.Fatalf("OutEdges after RemoveEdge = nonzero")
	}
	if len(readInEdges(s, "b")) != 0 {
		t.Fatalf("InEdges after RemoveEdge = nonzero")
	}
	// Removing non-existent should report false but not panic.
	removed, err = s.RemoveEdgeContext(conformanceContext, "a", "b", basetypes.EdgeCalls)
	if err != nil || removed {
		t.Fatalf("RemoveEdge returned true for missing edge")
	}
}

func testEvictFile(t *testing.T, factory Factory) {
	t.Helper()
	s := newConformanceStore(t, factory)
	s.AddNodeContext(conformanceContext, mkNode("a.go::Foo", "Foo", "a.go", basetypes.KindFunction))
	s.AddNodeContext(conformanceContext, mkNode("a.go::Bar", "Bar", "a.go", basetypes.KindFunction))
	s.AddNodeContext(conformanceContext, mkNode("b.go::Baz", "Baz", "b.go", basetypes.KindFunction))
	s.AddEdgeContext(conformanceContext, mkEdge("a.go::Foo", "a.go::Bar", basetypes.EdgeCalls))
	s.AddEdgeContext(conformanceContext, mkEdge("a.go::Bar", "b.go::Baz", basetypes.EdgeCalls))

	nodesRemoved, edgesRemoved, err := s.EvictFileContext(conformanceContext, "a.go")
	if err != nil {
		t.Fatalf("EvictFile: %v", err)
	}
	if nodesRemoved != 2 {
		t.Fatalf("EvictFile nodesRemoved = %d, want 2", nodesRemoved)
	}
	if edgesRemoved == 0 {
		t.Fatalf("EvictFile edgesRemoved should be > 0")
	}
	if readNode(s, "a.go::Foo") != nil {
		t.Fatalf("evicted node still present")
	}
	if readNode(s, "b.go::Baz") == nil {
		t.Fatalf("unrelated node was evicted")
	}
}

func testEvictFileNoNodes(t *testing.T, factory Factory) {
	t.Helper()
	s := newConformanceStore(t, factory)
	n, e, err := s.EvictFileContext(conformanceContext, "nonexistent.go")
	if err != nil {
		t.Fatalf("EvictFile: %v", err)
	}
	if n != 0 || e != 0 {
		t.Fatalf("EvictFile on empty file returned (%d, %d), want (0, 0)", n, e)
	}
}

func testEvictRepo(t *testing.T, factory Factory) {
	t.Helper()
	s := newConformanceStore(t, factory)
	s.AddNodeContext(conformanceContext, mkRepoNode("r1/a.go::Foo", "Foo", "r1/a.go", "r1", basetypes.KindFunction))
	s.AddNodeContext(conformanceContext, mkRepoNode("r1/b.go::Bar", "Bar", "r1/b.go", "r1", basetypes.KindFunction))
	s.AddNodeContext(conformanceContext, mkRepoNode("r2/x.go::Baz", "Baz", "r2/x.go", "r2", basetypes.KindFunction))
	s.AddEdgeContext(conformanceContext, mkEdge("r1/a.go::Foo", "r1/b.go::Bar", basetypes.EdgeCalls))

	nodesRemoved, edgesRemoved, err := s.EvictRepoContext(conformanceContext, conformanceRepositoryScope("r1"))
	if err != nil {
		t.Fatalf("EvictRepo: %v", err)
	}
	if nodesRemoved != 2 {
		t.Fatalf("EvictRepo nodesRemoved = %d, want 2", nodesRemoved)
	}
	if edgesRemoved == 0 {
		t.Fatalf("EvictRepo edgesRemoved should be > 0")
	}
	if readNode(s, "r1/a.go::Foo") != nil {
		t.Fatalf("r1 node still present")
	}
	if readNode(s, "r2/x.go::Baz") == nil {
		t.Fatalf("r2 node was evicted")
	}
}

func testEvictRepoNoNodes(t *testing.T, factory Factory) {
	t.Helper()
	s := newConformanceStore(t, factory)
	n, e, err := s.EvictRepoContext(conformanceContext, conformanceRepositoryScope("nonexistent-repo"))
	if err != nil {
		t.Fatalf("EvictRepo: %v", err)
	}
	if n != 0 || e != 0 {
		t.Fatalf("EvictRepo on missing repo returned (%d, %d), want (0, 0)", n, e)
	}
}

func testNodeAndEdgeCount(t *testing.T, factory Factory) {
	t.Helper()
	s := newConformanceStore(t, factory)
	if readNodeCount(s) != 0 || readEdgeCount(s) != 0 {
		t.Fatalf("empty store reports nonzero counts")
	}
	s.AddNodeContext(conformanceContext, mkNode("a", "A", "x.go", basetypes.KindFunction))
	s.AddNodeContext(conformanceContext, mkNode("b", "B", "x.go", basetypes.KindFunction))
	s.AddEdgeContext(conformanceContext, mkEdge("a", "b", basetypes.EdgeCalls))
	if readNodeCount(s) != 2 {
		t.Fatalf("NodeCount = %d, want 2", readNodeCount(s))
	}
	if readEdgeCount(s) != 1 {
		t.Fatalf("EdgeCount = %d, want 1", readEdgeCount(s))
	}
}

func testAllNodesAndEdges(t *testing.T, factory Factory) {
	t.Helper()
	s := newConformanceStore(t, factory)
	s.AddNodeContext(conformanceContext, mkNode("a", "A", "x.go", basetypes.KindFunction))
	s.AddNodeContext(conformanceContext, mkNode("b", "B", "y.go", basetypes.KindType))
	s.AddEdgeContext(conformanceContext, mkEdge("a", "b", basetypes.EdgeReferences))

	gotN := sortNodeIDs(readAllNodes(s))
	wantN := []string{"a", "b"}
	if fmt.Sprint(gotN) != fmt.Sprint(wantN) {
		t.Fatalf("AllNodes = %v, want %v", gotN, wantN)
	}
	gotE := sortEdgeKeys(readAllEdges(s))
	if len(gotE) != 1 {
		t.Fatalf("AllEdges = %v, want one entry", gotE)
	}
}

func testFindNodesByName(t *testing.T, factory Factory) {
	t.Helper()
	s := newConformanceStore(t, factory)
	s.AddNodeContext(conformanceContext, mkNode("a.go::Foo", "Foo", "a.go", basetypes.KindFunction))
	s.AddNodeContext(conformanceContext, mkNode("b.go::Foo", "Foo", "b.go", basetypes.KindFunction))
	s.AddNodeContext(conformanceContext, mkNode("c.go::Bar", "Bar", "c.go", basetypes.KindFunction))
	got := sortNodeIDs(readFindNodesByName(s, "Foo"))
	want := []string{"a.go::Foo", "b.go::Foo"}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("FindNodesByName(Foo) = %v, want %v", got, want)
	}
	if len(readFindNodesByName(s, "MissingName")) != 0 {
		t.Fatalf("FindNodesByName for missing name should be empty")
	}
}

func testQueryNodesByNameAndRepoPrefix(t *testing.T, factory Factory) {
	t.Helper()
	s := newConformanceStore(t, factory)
	s.AddNodeContext(conformanceContext, mkRepoNode("r1/a.go::Foo", "Foo", "r1/a.go", "r1", basetypes.KindFunction))
	s.AddNodeContext(conformanceContext, mkRepoNode("r2/a.go::Foo", "Foo", "r2/a.go", "r2", basetypes.KindFunction))
	got := sortNodeIDs(readNodesByNameAndRepoPrefix(s, "Foo", "r1"))
	want := []string{"r1/a.go::Foo"}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("QueryNodesByNameAndRepoPrefix(Foo, r1) = %v, want %v", got, want)
	}
}

func testFindNodesByNameContaining(t *testing.T, factory Factory) {
	t.Helper()
	s := newConformanceStore(t, factory)
	// Three "log"-containing names + one unrelated.
	s.AddNodeContext(conformanceContext, mkNode("a.go::Login", "Login", "a.go", basetypes.KindFunction))
	s.AddNodeContext(conformanceContext, mkNode("b.go::LoginHandler", "LoginHandler", "b.go", basetypes.KindFunction))
	s.AddNodeContext(conformanceContext, mkNode("c.go::Logout", "Logout", "c.go", basetypes.KindFunction))
	s.AddNodeContext(conformanceContext, mkNode("d.go::Unrelated", "Unrelated", "d.go", basetypes.KindFunction))

	// Case-insensitive substring match should return exactly the 3
	// "log"-bearing nodes.
	got := sortNodeIDs(readFindNodesByNameContaining(s, "log", 10))
	want := []string{"a.go::Login", "b.go::LoginHandler", "c.go::Logout"}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("FindNodesByNameContaining(log, 10) = %v, want %v", got, want)
	}

	// Mixed-case query �?must still match (case-insensitive).
	gotUpper := sortNodeIDs(readFindNodesByNameContaining(s, "LOG", 10))
	if fmt.Sprint(gotUpper) != fmt.Sprint(want) {
		t.Fatalf("FindNodesByNameContaining(LOG, 10) = %v, want %v", gotUpper, want)
	}

	// Limit is honoured. Asking for 2 must return at most 2.
	gotLimited := readFindNodesByNameContaining(s, "log", 2)
	if len(gotLimited) != 2 {
		t.Fatalf("FindNodesByNameContaining(log, 2) returned %d, want 2", len(gotLimited))
	}

	// Empty needle returns nothing �?never the whole graph_store.
	if got := readFindNodesByNameContaining(s, "", 10); len(got) != 0 {
		t.Fatalf("FindNodesByNameContaining(\"\") returned %d, want 0", len(got))
	}

	// No match �?empty slice.
	if got := readFindNodesByNameContaining(s, "nonexistent_substring_xyz", 10); len(got) != 0 {
		t.Fatalf("FindNodesByNameContaining(no-match) returned %d, want 0", len(got))
	}
}

func testGetFileNodes(t *testing.T, factory Factory) {
	t.Helper()
	s := newConformanceStore(t, factory)
	s.AddNodeContext(conformanceContext, mkNode("a.go::Foo", "Foo", "a.go", basetypes.KindFunction))
	s.AddNodeContext(conformanceContext, mkNode("a.go::Bar", "Bar", "a.go", basetypes.KindFunction))
	s.AddNodeContext(conformanceContext, mkNode("b.go::Baz", "Baz", "b.go", basetypes.KindFunction))
	got := sortNodeIDs(readFileNodes(s, "a.go"))
	want := []string{"a.go::Bar", "a.go::Foo"}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("GetFileNodes(a.go) = %v, want %v", got, want)
	}
}

func testQueryNodesByRepoPrefix(t *testing.T, factory Factory) {
	t.Helper()
	s := newConformanceStore(t, factory)
	s.AddNodeContext(conformanceContext, mkRepoNode("r1/a.go::Foo", "Foo", "r1/a.go", "r1", basetypes.KindFunction))
	s.AddNodeContext(conformanceContext, mkRepoNode("r1/b.go::Bar", "Bar", "r1/b.go", "r1", basetypes.KindFunction))
	s.AddNodeContext(conformanceContext, mkRepoNode("r2/x.go::Baz", "Baz", "r2/x.go", "r2", basetypes.KindFunction))
	got := sortNodeIDs(readNodesByRepoPrefix(s, "r1"))
	want := []string{"r1/a.go::Foo", "r1/b.go::Bar"}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("QueryNodesByRepoPrefix(r1) = %v, want %v", got, want)
	}
}

// testQueryEdgesByRepoPrefix asserts that the repository-filtered edge query returns every edge whose
// SOURCE node carries the requested PkgName, regardless of where
// the target lives �?same-repo intra edges, cross-repo edges (source
// in r1 �?target in r2), AND UNRS::* targets all count. Edges
// whose source is in a different repo (or unscoped) MUST NOT appear.
// Empty prefix returns nil so callers don't accidentally fall through
// to a full-graph scan.
func testQueryEdgesByRepoPrefix(t *testing.T, factory Factory) {
	t.Helper()
	s := newConformanceStore(t, factory)
	// r1 has two nodes that originate outgoing edges; r2 has a target
	// node and one of its own source nodes.
	s.AddNodeContext(conformanceContext, mkRepoNode("r1/a.go::Foo", "Foo", "r1/a.go", "r1", basetypes.KindFunction))
	s.AddNodeContext(conformanceContext, mkRepoNode("r1/b.go::Bar", "Bar", "r1/b.go", "r1", basetypes.KindFunction))
	s.AddNodeContext(conformanceContext, mkRepoNode("r2/x.go::Baz", "Baz", "r2/x.go", "r2", basetypes.KindFunction))
	s.AddNodeContext(conformanceContext, mkRepoNode("r2/y.go::Qux", "Qux", "r2/y.go", "r2", basetypes.KindFunction))

	// r1-intra (Foo �?Bar) �?same repo.
	s.AddEdgeContext(conformanceContext, mkEdge("r1/a.go::Foo", "r1/b.go::Bar", basetypes.EdgeCalls))
	// r1 �?r2 cross-repo (Foo �?Baz).
	s.AddEdgeContext(conformanceContext, mkEdge("r1/a.go::Foo", "r2/x.go::Baz", basetypes.EdgeCalls))
	// r1 �?unresolved (Bar �?UNRS::Missing) �?counts because
	// source is in r1.
	s.AddEdgeContext(conformanceContext, mkEdge("r1/b.go::Bar", "UNRS::Missing", basetypes.EdgeCalls))
	// r2-intra (Qux �?Baz) �?MUST NOT appear in r1's slice.
	s.AddEdgeContext(conformanceContext, mkEdge("r2/y.go::Qux", "r2/x.go::Baz", basetypes.EdgeCalls))
	// r2 �?r1 cross-repo (Qux �?Foo) �?MUST NOT appear in r1's slice
	// because the source is in r2.
	s.AddEdgeContext(conformanceContext, mkEdge("r2/y.go::Qux", "r1/a.go::Foo", basetypes.EdgeCalls))

	gotR1 := sortEdgeKeys(readEdgesByRepoPrefix(s, "r1"))
	wantR1 := sortEdgeKeys([]*basetypes.Edge{
		mkEdge("r1/a.go::Foo", "r1/b.go::Bar", basetypes.EdgeCalls),
		mkEdge("r1/a.go::Foo", "r2/x.go::Baz", basetypes.EdgeCalls),
		mkEdge("r1/b.go::Bar", "UNRS::Missing", basetypes.EdgeCalls),
	})
	if fmt.Sprint(gotR1) != fmt.Sprint(wantR1) {
		t.Fatalf("QueryEdgesByRepoPrefix(r1) =\n  %v\nwant\n  %v", gotR1, wantR1)
	}

	gotR2 := sortEdgeKeys(readEdgesByRepoPrefix(s, "r2"))
	wantR2 := sortEdgeKeys([]*basetypes.Edge{
		mkEdge("r2/y.go::Qux", "r2/x.go::Baz", basetypes.EdgeCalls),
		mkEdge("r2/y.go::Qux", "r1/a.go::Foo", basetypes.EdgeCalls),
	})
	if fmt.Sprint(gotR2) != fmt.Sprint(wantR2) {
		t.Fatalf("QueryEdgesByRepoPrefix(r2) =\n  %v\nwant\n  %v", gotR2, wantR2)
	}

	// Empty prefix MUST return nothing (use AllEdges for the global
	// view). Disk backends must not fall through to a full scan.
	if got := readEdgesByRepoPrefix(s, ""); len(got) != 0 {
		t.Fatalf("QueryEdgesByRepoPrefix(\"\") = %d edges, want 0", len(got))
	}

	// Unknown prefix MUST return empty (no panic, no fallthrough).
	if got := readEdgesByRepoPrefix(s, "nope"); len(got) != 0 {
		t.Fatalf("QueryEdgesByRepoPrefix(nope) = %d edges, want 0", len(got))
	}
}

func testGetNodeByQualName(t *testing.T, factory Factory) {
	t.Helper()
	s := newConformanceStore(t, factory)
	n := mkNode("a.go::Foo", "Foo", "a.go", basetypes.KindFunction)
	n.QualName = "pkg.Foo"
	s.AddNodeContext(conformanceContext, n)
	got := readNodeByQualName(s, "pkg.Foo")
	if got == nil || got.ID != "a.go::Foo" {
		t.Fatalf("GetNodeByQualName(pkg.Foo) = %v, want a.go::Foo", got)
	}
	if readNodeByQualName(s, "missing.Qual") != nil {
		t.Fatalf("GetNodeByQualName missing should be nil")
	}
}

func testStats(t *testing.T, factory Factory) {
	t.Helper()
	s := newConformanceStore(t, factory)
	s.AddNodeContext(conformanceContext, mkNode("a", "A", "x.go", basetypes.KindFunction))
	s.AddNodeContext(conformanceContext, mkNode("b", "B", "y.go", basetypes.KindType))
	emptyLanguage := mkNode("c", "C", "z.go", basetypes.KindContract)
	emptyLanguage.Language = ""
	s.AddNodeContext(conformanceContext, emptyLanguage)
	s.AddEdgeContext(conformanceContext, mkEdge("a", "b", basetypes.EdgeReferences))
	st := readStats(s)
	if st.TotalNodes != 3 || st.TotalEdges != 1 {
		t.Fatalf("Stats = %+v, want TotalNodes=3, TotalEdges=1", st)
	}
	if st.ByKind[string(basetypes.KindFunction)] != 1 || st.ByKind[string(basetypes.KindType)] != 1 {
		t.Fatalf("Stats.ByKind = %v, want one each", st.ByKind)
	}
	if st.ByLanguage[""] != 1 {
		t.Fatalf("Stats.ByLanguage[empty] = %d, want 1", st.ByLanguage[""])
	}
}

func testRepoStats(t *testing.T, factory Factory) {
	t.Helper()
	s := newConformanceStore(t, factory)
	s.AddNodeContext(conformanceContext, mkRepoNode("r1/a.go::Foo", "Foo", "r1/a.go", "r1", basetypes.KindFunction))
	s.AddNodeContext(conformanceContext, mkRepoNode("r2/x.go::Baz", "Baz", "r2/x.go", "r2", basetypes.KindType))
	emptyLanguage := mkRepoNode("r1/z.go::Contract", "Contract", "r1/z.go", "r1", basetypes.KindContract)
	emptyLanguage.Language = ""
	s.AddNodeContext(conformanceContext, emptyLanguage)
	st := readRepoStats(s)
	if len(st) != 2 {
		t.Fatalf("RepoStats has %d entries, want 2", len(st))
	}
	if st["r1"].TotalNodes != 2 {
		t.Fatalf("RepoStats[r1].TotalNodes = %d, want 2", st["r1"].TotalNodes)
	}
	if st["r1"].ByLanguage[""] != 1 {
		t.Fatalf("RepoStats[r1].ByLanguage[empty] = %d, want 1", st["r1"].ByLanguage[""])
	}
}

func testQueryRepoPrefixValues(t *testing.T, factory Factory) {
	t.Helper()
	s := newConformanceStore(t, factory)
	s.AddNodeContext(conformanceContext, mkRepoNode("r1/a.go::Foo", "Foo", "r1/a.go", "r1", basetypes.KindFunction))
	s.AddNodeContext(conformanceContext, mkRepoNode("r2/x.go::Baz", "Baz", "r2/x.go", "r2", basetypes.KindType))
	got := readRepoPrefixValues(s)
	sort.Strings(got)
	want := []string{"r1", "r2"}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("RepoPrefix = %v, want %v", got, want)
	}
}

func testSetEdgeProvenance(t *testing.T, factory Factory) {
	t.Helper()
	s := newConformanceStore(t, factory)
	s.AddNodeContext(conformanceContext, mkNode("a", "A", "x.go", basetypes.KindFunction))
	s.AddNodeContext(conformanceContext, mkNode("b", "B", "x.go", basetypes.KindFunction))
	e := mkEdge("a", "b", basetypes.EdgeCalls)
	e.Origin = basetypes.OriginTextMatched
	s.AddEdgeContext(conformanceContext, e)

	bumped, err := s.SetEdgeProvenanceContext(conformanceContext, e, basetypes.OriginLSPResolved)
	if err != nil {
		t.Fatalf("SetEdgeProvenance: %v", err)
	}
	if !bumped {
		t.Fatalf("SetEdgeProvenance returned false for real upgrade")
	}
	out := readOutEdges(s, "a")
	if len(out) != 1 || out[0].Origin != basetypes.OriginLSPResolved {
		t.Fatalf("Origin did not propagate: %+v", out)
	}
}

func testReindexEdges(t *testing.T, factory Factory) {
	t.Helper()
	s := newConformanceStore(t, factory)
	// Build a small graph with three out-edges from "a" pointing at
	// three different targets, then re-bind all three to a fourth
	// target in one batched call.
	s.AddNodeContext(conformanceContext, mkNode("a", "A", "x.go", basetypes.KindFunction))
	s.AddNodeContext(conformanceContext, mkNode("b", "B", "x.go", basetypes.KindFunction))
	s.AddNodeContext(conformanceContext, mkNode("c", "C", "x.go", basetypes.KindFunction))
	s.AddNodeContext(conformanceContext, mkNode("d", "D", "x.go", basetypes.KindFunction))
	s.AddNodeContext(conformanceContext, mkNode("z", "Z", "x.go", basetypes.KindFunction))

	e1 := mkEdge("a", "b", basetypes.EdgeCalls)
	e1.Line = 1
	e2 := mkEdge("a", "c", basetypes.EdgeCalls)
	e2.Line = 2
	e3 := mkEdge("a", "d", basetypes.EdgeCalls)
	e3.Line = 3
	s.AddEdgeContext(conformanceContext, e1)
	s.AddEdgeContext(conformanceContext, e2)
	s.AddEdgeContext(conformanceContext, e3)

	// Mutate each edge's To, then hand the batch over. After the
	// call, all three edges must show as in-edges of z; none of the
	// originals must remain.
	oldKey1 := basetypes.EdgeKeyOf(e1)
	oldKey2 := basetypes.EdgeKeyOf(e2)
	oldKey3 := basetypes.EdgeKeyOf(e3)
	e1.To, e2.To, e3.To = "z", "z", "z"
	e1.SourceFile, e1.Line = "y.go", 11
	if err := s.ReindexEdgesContext(conformanceContext, []graph_store.EdgeReindex{
		{Edge: e1, OldKey: &oldKey1},
		{Edge: e2, OldKey: &oldKey2},
		{Edge: e3, OldKey: &oldKey3},
	}); err != nil {
		t.Fatalf("ReindexEdges: %v", err)
	}

	for _, oldID := range []string{"b", "c", "d"} {
		if got := len(readInEdges(s, oldID)); got != 0 {
			t.Fatalf("GetInEdges(%q) after batch reindex = %d, want 0", oldID, got)
		}
	}
	if got := len(readInEdges(s, "z")); got != 3 {
		t.Fatalf("GetInEdges(z) after batch reindex = %d, want 3", got)
	}
	if got := len(readOutEdges(s, "a")); got != 3 {
		t.Fatalf("GetOutEdges(a) after batch reindex = %d, want 3", got)
	}

	// Empty batch is a no-op.
	if err := s.ReindexEdgesContext(conformanceContext, nil); err != nil {
		t.Fatalf("ReindexEdges(nil): %v", err)
	}
	if err := s.ReindexEdgesContext(conformanceContext, []graph_store.EdgeReindex{}); err != nil {
		t.Fatalf("ReindexEdges(empty): %v", err)
	}
	if err := s.ReindexEdgesContext(conformanceContext, []graph_store.EdgeReindex{{Edge: e1}}); err == nil {
		t.Fatal("ReindexEdges must reject an entry without OldKey")
	}
}

func testSetEdgeProvenanceBatch(t *testing.T, factory Factory) {
	t.Helper()
	s := newConformanceStore(t, factory)
	s.AddNodeContext(conformanceContext, mkNode("a", "A", "x.go", basetypes.KindFunction))
	s.AddNodeContext(conformanceContext, mkNode("b", "B", "x.go", basetypes.KindFunction))

	e1 := mkEdge("a", "b", basetypes.EdgeCalls)
	e1.Line = 1
	e1.Origin = basetypes.OriginTextMatched
	e2 := mkEdge("a", "b", basetypes.EdgeCalls)
	e2.Line = 2
	e2.Origin = basetypes.OriginTextMatched
	e3 := mkEdge("a", "b", basetypes.EdgeCalls)
	e3.Line = 3
	e3.Origin = basetypes.OriginLSPResolved // already at target tier �?should be no-op
	s.AddEdgeContext(conformanceContext, e1)
	s.AddEdgeContext(conformanceContext, e2)
	s.AddEdgeContext(conformanceContext, e3)

	changed, err := s.SetEdgeProvenanceBatchContext(conformanceContext, []graph_store.EdgeProvenanceUpdate{
		{Edge: e1, NewOrigin: basetypes.OriginLSPResolved},
		{Edge: e2, NewOrigin: basetypes.OriginLSPResolved},
		{Edge: e3, NewOrigin: basetypes.OriginLSPResolved},
	})
	if err != nil {
		t.Fatalf("SetEdgeProvenanceBatch: %v", err)
	}
	if changed != 2 {
		t.Fatalf("SetEdgeProvenanceBatch reported %d changed, want 2 (one was already at target tier)", changed)
	}
	// Verify both promotions landed in the persisted edges.
	out := readOutEdges(s, "a")
	if len(out) != 3 {
		t.Fatalf("GetOutEdges(a) = %d, want 3", len(out))
	}
	for _, e := range out {
		if e.Origin != basetypes.OriginLSPResolved {
			t.Fatalf("edge %s->%s Origin = %q, want lsp_resolved", e.From, e.To, e.Origin)
		}
	}

	// Empty batch is a no-op and returns 0.
	if got, err := s.SetEdgeProvenanceBatchContext(conformanceContext, nil); err != nil || got != 0 {
		t.Fatalf("empty batch returned %d, want 0", got)
	}
	if got, err := s.SetEdgeProvenanceBatchContext(conformanceContext, []graph_store.EdgeProvenanceUpdate{}); err != nil || got != 0 {
		t.Fatalf("empty batch returned %d, want 0", got)
	}
}

func testReindexEdge(t *testing.T, factory Factory) {
	t.Helper()
	s := newConformanceStore(t, factory)
	s.AddNodeContext(conformanceContext, mkNode("a", "A", "x.go", basetypes.KindFunction))
	s.AddNodeContext(conformanceContext, mkNode("old", "Old", "x.go", basetypes.KindFunction))
	s.AddNodeContext(conformanceContext, mkNode("new", "New", "x.go", basetypes.KindFunction))
	e := mkEdge("a", "old", basetypes.EdgeCalls)
	s.AddEdgeContext(conformanceContext, e)

	oldKey := basetypes.EdgeKeyOf(e)
	e.To = "new"
	e.SourceFile, e.Line = "y.go", 42
	if err := s.ReindexEdgeByKeyContext(conformanceContext, oldKey, e); err != nil {
		t.Fatalf("ReindexEdgeByKey: %v", err)
	}

	if got := len(readInEdges(s, "old")); got != 0 {
		t.Fatalf("InEdges(old) after reindex = %d, want 0", got)
	}
	in := readInEdges(s, "new")
	if len(in) != 1 || in[0].From != "a" || in[0].SourceFile != "y.go" || in[0].Line != 42 {
		t.Fatalf("InEdges(new) = %+v, want one edge from a", in)
	}
}

func testConcurrency(t *testing.T, factory Factory) {
	t.Helper()
	s := newConformanceStore(t, factory)
	const workers = 8
	const perWorker = 50
	var wg sync.WaitGroup
	for w := range workers {
		wg.Add(1)
		go func(w int) {
			defer wg.Done()
			for i := range perWorker {
				id := fmt.Sprintf("w%d/n%d", w, i)
				s.AddNodeContext(conformanceContext, mkNode(id, fmt.Sprintf("N%d", i), fmt.Sprintf("f%d.go", w), basetypes.KindFunction))
			}
		}(w)
	}
	wg.Wait()
	if got, want := readNodeCount(s), workers*perWorker; got != want {
		t.Fatalf("concurrent NodeCount = %d, want %d", got, want)
	}
}

func testEdgeIdentityRevisions(t *testing.T, factory Factory) {
	t.Helper()
	s := newConformanceStore(t, factory)
	// Just ensure the method exists and returns a non-negative int.
	// The semantic invariant ("bumps on origin change") is
	// implementation-defined; backends may return 0 if they don't
	// track this.
	if got, err := s.EdgeIdentityRevisionsContext(conformanceContext); err != nil {
		t.Fatalf("EdgeIdentityRevisions: %v", err)
	} else if got < 0 {
		t.Fatalf("EdgeIdentityRevisions negative: %d", got)
	}
}

func testVerifyEdgeIdentities(t *testing.T, factory Factory) {
	t.Helper()
	s := newConformanceStore(t, factory)
	s.AddNodeContext(conformanceContext, mkNode("a", "A", "x.go", basetypes.KindFunction))
	s.AddNodeContext(conformanceContext, mkNode("b", "B", "x.go", basetypes.KindFunction))
	s.AddEdgeContext(conformanceContext, mkEdge("a", "b", basetypes.EdgeCalls))
	if err := s.VerifyEdgeIdentitiesContext(conformanceContext); err != nil {
		t.Fatalf("VerifyEdgeIdentities on consistent store: %v", err)
	}
}

func testRepoMemoryEstimate(t *testing.T, factory Factory) {
	t.Helper()
	s := newConformanceStore(t, factory)
	s.AddNodeContext(conformanceContext, mkRepoNode("r1/a.go::Foo", "Foo", "r1/a.go", "r1", basetypes.KindFunction))
	// Backends may return zero (disk/remote) or a real estimate
	// (in-memory). The contract is that the call succeeds and
	// NodeCount matches what we inserted.
	est := s.RepoMemoryEstimate("r1")
	if est.NodeCount != 1 {
		t.Fatalf("RepoMemoryEstimate NodeCount = %d, want 1", est.NodeCount)
	}
}

func testAllRepoMemoryEstimates(t *testing.T, factory Factory) {
	t.Helper()
	s := newConformanceStore(t, factory)
	s.AddNodeContext(conformanceContext, mkRepoNode("r1/a.go::Foo", "Foo", "r1/a.go", "r1", basetypes.KindFunction))
	s.AddNodeContext(conformanceContext, mkRepoNode("r2/x.go::Baz", "Baz", "r2/x.go", "r2", basetypes.KindFunction))
	all := s.AllRepoMemoryEstimates()
	if len(all) != 2 {
		t.Fatalf("AllRepoMemoryEstimates len = %d, want 2", len(all))
	}
}

func testMetaPreserved(t *testing.T, factory Factory) {
	t.Helper()
	s := newConformanceStore(t, factory)
	n := mkNode("a.go::Foo", "Foo", "a.go", basetypes.KindFunction)
	n.Meta = map[string]any{
		basetypes.MetaSignature:  "func Foo(x int) error",
		basetypes.MetaVisibility: basetypes.VisibilityPublic,
	}
	s.AddNodeContext(conformanceContext, n)
	got := readNode(s, "a.go::Foo")
	if got == nil {
		t.Fatalf("GetNode returned nil")
		return
	}
	if got.Meta == nil {
		t.Fatalf("Meta not preserved")
	}
	if got.Meta[basetypes.MetaSignature] != "func Foo(x int) error" {
		t.Fatalf("Meta[signature] = %v", got.Meta[basetypes.MetaSignature])
	}
	if got.Meta[basetypes.MetaVisibility] != basetypes.VisibilityPublic {
		t.Fatalf("Meta[visibility] = %v", got.Meta[basetypes.MetaVisibility])
	}
}

func testEdgesByKind(t *testing.T, factory Factory) {
	t.Helper()
	s := newConformanceStore(t, factory)
	s.AddNodeContext(conformanceContext, mkNode("a", "A", "x.go", basetypes.KindFunction))
	s.AddNodeContext(conformanceContext, mkNode("b", "B", "x.go", basetypes.KindFunction))
	s.AddNodeContext(conformanceContext, mkNode("c", "C", "y.go", basetypes.KindType))

	e1 := mkEdge("a", "b", basetypes.EdgeCalls)
	e1.Line = 1
	e2 := mkEdge("a", "b", basetypes.EdgeCalls)
	e2.Line = 2
	e3 := mkEdge("a", "c", basetypes.EdgeReferences)
	s.AddEdgeContext(conformanceContext, e1)
	s.AddEdgeContext(conformanceContext, e2)
	s.AddEdgeContext(conformanceContext, e3)

	var calls []*basetypes.Edge
	for _, e := range readEdgesByKind(s, basetypes.EdgeCalls) {
		calls = append(calls, e)
	}
	if len(calls) != 2 {
		t.Fatalf("EdgesByKind(EdgeCalls) yielded %d, want 2", len(calls))
	}
	for _, e := range calls {
		if e.Kind != basetypes.EdgeCalls {
			t.Fatalf("yielded edge has wrong kind: %s", e.Kind)
		}
	}

	var refs []*basetypes.Edge
	for _, e := range readEdgesByKind(s, basetypes.EdgeReferences) {
		refs = append(refs, e)
	}
	if len(refs) != 1 {
		t.Fatalf("EdgesByKind(EdgeReferences) yielded %d, want 1", len(refs))
	}

	// Unknown kind yields nothing.
	count := 0
	for range readEdgesByKind(s, "nonexistent") {
		count++
	}
	if count != 0 {
		t.Fatalf("EdgesByKind(nonexistent) yielded %d, want 0", count)
	}

	// Early stop honours the contract.
	stopped := 0
	for range readEdgesByKind(s, basetypes.EdgeCalls) {
		stopped++
		if stopped == 1 {
			break
		}
	}
	if stopped != 1 {
		t.Fatalf("early stop yielded %d before break, want 1", stopped)
	}
}

func testNodesByKind(t *testing.T, factory Factory) {
	t.Helper()
	s := newConformanceStore(t, factory)
	s.AddNodeContext(conformanceContext, mkNode("a", "A", "x.go", basetypes.KindFunction))
	s.AddNodeContext(conformanceContext, mkNode("b", "B", "x.go", basetypes.KindFunction))
	s.AddNodeContext(conformanceContext, mkNode("c", "C", "y.go", basetypes.KindType))

	var fns []*basetypes.Node
	for _, n := range readNodesByKind(s, basetypes.KindFunction) {
		fns = append(fns, n)
	}
	if len(fns) != 2 {
		t.Fatalf("NodesByKind(KindFunction) yielded %d, want 2", len(fns))
	}
	for _, n := range fns {
		if n.Kind != basetypes.KindFunction {
			t.Fatalf("yielded node has wrong kind: %s", n.Kind)
		}
	}

	var types []*basetypes.Node
	for _, n := range readNodesByKind(s, basetypes.KindType) {
		types = append(types, n)
	}
	if len(types) != 1 {
		t.Fatalf("NodesByKind(KindType) yielded %d, want 1", len(types))
	}

	// Early stop honours the contract.
	stopped := 0
	for range readNodesByKind(s, basetypes.KindFunction) {
		stopped++
		if stopped == 1 {
			break
		}
	}
	if stopped != 1 {
		t.Fatalf("early stop yielded %d before break, want 1", stopped)
	}
}

func testEdgesWithUnresolvedTarget(t *testing.T, factory Factory) {
	t.Helper()
	s := newConformanceStore(t, factory)
	s.AddNodeContext(conformanceContext, mkNode("a", "A", "x.go", basetypes.KindFunction))
	s.AddNodeContext(conformanceContext, mkNode("b", "B", "x.go", basetypes.KindFunction))

	e1 := mkEdge("a", "b", basetypes.EdgeCalls)
	e1.Line = 1
	e2 := mkEdge("a", "UNRS::Foo", basetypes.EdgeCalls)
	e2.Line = 2
	e3 := mkEdge("a", "UNRS::Bar", basetypes.EdgeCalls)
	e3.Line = 3
	e4 := mkEdge("a", "resolved", basetypes.EdgeCalls)
	e4.Line = 4
	// Multi-repo COPY rewrite form: copyBulkLocked rewrites a bare
	// `UNRS::<name>` stub to `<repoPrefix>::UNRS::<name>`
	// so per-repo stubs can't collide on the COPY primary key. The
	// pending-edge scan MUST yield this form too, or the Go resolver
	// never gets a second pass at multi-repo stubs (the whole-repo
	// "every function looks dead" bug). graph_store.IsUnresolvedTarget is
	// the canonical matcher for both encodings.
	e5 := mkEdge("a", "gortex::UNRS::Baz", basetypes.EdgeCalls)
	e5.Line = 5
	s.AddEdgeContext(conformanceContext, e1)
	s.AddEdgeContext(conformanceContext, e2)
	s.AddEdgeContext(conformanceContext, e3)
	s.AddEdgeContext(conformanceContext, e4)
	s.AddEdgeContext(conformanceContext, e5)

	var unres []*basetypes.Edge
	for _, e := range readUnresolvedEdges(s) {
		unres = append(unres, e)
	}
	if len(unres) != 3 {
		t.Fatalf("EdgesWithUnresolvedTarget yielded %d, want 3 (UNRS::Foo, UNRS::Bar, gortex::UNRS::Baz)", len(unres))
	}
	gotPrefixed := false
	for _, e := range unres {
		if !repoutils.IsUnresolvedTarget(e.To) {
			t.Fatalf("yielded edge has non-unresolved To: %s", e.To)
		}
		if e.To == "gortex::UNRS::Baz" {
			gotPrefixed = true
		}
	}
	if !gotPrefixed {
		t.Fatalf("EdgesWithUnresolvedTarget did not yield the multi-repo prefixed stub gortex::UNRS::Baz")
	}
}

func testEmptyStore(t *testing.T, factory Factory) {
	t.Helper()
	s := newConformanceStore(t, factory)
	if readNodeCount(s) != 0 {
		t.Fatalf("empty NodeCount = %d, want 0", readNodeCount(s))
	}
	if readEdgeCount(s) != 0 {
		t.Fatalf("empty EdgeCount = %d, want 0", readEdgeCount(s))
	}
	if len(readAllNodes(s)) != 0 {
		t.Fatalf("empty AllNodes nonzero")
	}
	if len(readAllEdges(s)) != 0 {
		t.Fatalf("empty AllEdges nonzero")
	}
	if len(readRepoPrefixValues(s)) != 0 {
		t.Fatalf("empty RepoPrefix nonzero")
	}
}

func testGetNodesByIDs(t *testing.T, factory Factory) {
	t.Helper()
	s := newConformanceStore(t, factory)
	s.AddNodeContext(conformanceContext, mkNode("a.go::Foo", "Foo", "a.go", basetypes.KindFunction))
	s.AddNodeContext(conformanceContext, mkNode("a.go::Bar", "Bar", "a.go", basetypes.KindFunction))
	s.AddNodeContext(conformanceContext, mkNode("b.go::Baz", "Baz", "b.go", basetypes.KindType))

	got := readNodesByIDs(s, []string{"a.go::Foo", "b.go::Baz", "missing", "a.go::Bar", "a.go::Foo"})
	if len(got) != 3 {
		t.Fatalf("GetNodesByIDs len = %d, want 3 (3 present, 1 missing, 1 duplicate)", len(got))
	}
	if got["a.go::Foo"] == nil || got["a.go::Foo"].Name != "Foo" {
		t.Fatalf("missing or wrong Foo: %v", got["a.go::Foo"])
	}
	if got["b.go::Baz"] == nil || got["b.go::Baz"].Kind != basetypes.KindType {
		t.Fatalf("missing or wrong Baz: %v", got["b.go::Baz"])
	}
	if _, present := got["missing"]; present {
		t.Fatalf("missing ID should not be in map, got %v", got["missing"])
	}

	// Empty / nil input is a no-op.
	if got := readNodesByIDs(s, nil); len(got) != 0 {
		t.Fatalf("nil input returned %d entries", len(got))
	}
	if got := readNodesByIDs(s, []string{}); len(got) != 0 {
		t.Fatalf("empty input returned %d entries", len(got))
	}
	if got := readNodesByIDs(s, []string{""}); len(got) != 0 {
		t.Fatalf("empty-string ID returned %d entries", len(got))
	}
}

func testFindNodesByNames(t *testing.T, factory Factory) {
	t.Helper()
	s := newConformanceStore(t, factory)
	s.AddNodeContext(conformanceContext, mkNode("a.go::Foo", "Foo", "a.go", basetypes.KindFunction))
	s.AddNodeContext(conformanceContext, mkNode("b.go::Foo", "Foo", "b.go", basetypes.KindFunction))
	s.AddNodeContext(conformanceContext, mkNode("c.go::Bar", "Bar", "c.go", basetypes.KindFunction))

	got := readFindNodesByNames(s, []string{"Foo", "Missing", "Bar", "Foo"})
	if len(got) != 2 {
		t.Fatalf("FindNodesByNames len = %d, want 2 (2 present, 1 missing, 1 duplicate)", len(got))
	}
	foos := got["Foo"]
	if len(foos) != 2 {
		t.Fatalf("Foo matches = %d, want 2", len(foos))
	}
	for _, n := range foos {
		if n.Name != "Foo" {
			t.Fatalf("matched node has wrong Name: %s", n.Name)
		}
	}
	bars := got["Bar"]
	if len(bars) != 1 || bars[0].Name != "Bar" {
		t.Fatalf("Bar matches wrong: %v", bars)
	}
	if _, present := got["Missing"]; present {
		t.Fatalf("missing name should not be in map")
	}

	// Empty / nil input.
	if got := readFindNodesByNames(s, nil); len(got) != 0 {
		t.Fatalf("nil input returned %d entries", len(got))
	}
	if got := readFindNodesByNames(s, []string{}); len(got) != 0 {
		t.Fatalf("empty input returned %d entries", len(got))
	}
}

// testGetEdgesByNodeIDs covers the batched fan-in / fan-out edge
// lookups. Builds a small graph with mixed fan-in/out, calls both
// methods with a mix of present and missing ids (plus an empty
// string), and asserts the per-id slices match what GetInEdges /
// GetOutEdges would return individually.
func testGetEdgesByNodeIDs(t *testing.T, factory Factory) {
	t.Helper()
	s := newConformanceStore(t, factory)
	// Nodes
	s.AddNodeContext(conformanceContext, mkNode("a", "A", "x.go", basetypes.KindFunction))
	s.AddNodeContext(conformanceContext, mkNode("b", "B", "x.go", basetypes.KindFunction))
	s.AddNodeContext(conformanceContext, mkNode("c", "C", "y.go", basetypes.KindFunction))
	s.AddNodeContext(conformanceContext, mkNode("d", "D", "y.go", basetypes.KindFunction))
	// Edges: a→b, a→c, b→c, d→c (so c has 3 in-edges, a has 2 out-edges).
	s.AddEdgeContext(conformanceContext, mkEdge("a", "b", basetypes.EdgeCalls))
	s.AddEdgeContext(conformanceContext, mkEdge("a", "c", basetypes.EdgeCalls))
	s.AddEdgeContext(conformanceContext, mkEdge("b", "c", basetypes.EdgeCalls))
	s.AddEdgeContext(conformanceContext, mkEdge("d", "c", basetypes.EdgeReferences))

	// --- GetOutEdgesByNodeIDs ---
	outMap := readOutEdgesByNodeIDs(s, []string{"a", "b", "d", "missing", "a"})
	// a has 2 out-edges (a→b, a→c).
	if got := sortEdgeKeys(outMap["a"]); len(got) != 2 {
		t.Fatalf("GetOutEdgesByNodeIDs[a] = %v, want 2 edges", got)
	}
	// b has 1 out-edge (b→c).
	if got := outMap["b"]; len(got) != 1 || got[0].To != "c" {
		t.Fatalf("GetOutEdgesByNodeIDs[b] = %v, want one edge to c", got)
	}
	// d has 1 out-edge (d→c).
	if got := outMap["d"]; len(got) != 1 || got[0].To != "c" {
		t.Fatalf("GetOutEdgesByNodeIDs[d] = %v, want one edge to c", got)
	}
	// missing key �?range over nil is a no-op, so callers can index
	// without an ok-check.
	if got := outMap["missing"]; len(got) != 0 {
		t.Fatalf("GetOutEdgesByNodeIDs[missing] = %v, want empty", got)
	}

	// --- GetInEdgesByNodeIDs ---
	inMap := readInEdgesByNodeIDs(s, []string{"a", "b", "c", "missing"})
	// a has 0 in-edges.
	if got := inMap["a"]; len(got) != 0 {
		t.Fatalf("GetInEdgesByNodeIDs[a] = %v, want empty", got)
	}
	// b has 1 in-edge (a→b).
	if got := inMap["b"]; len(got) != 1 || got[0].From != "a" {
		t.Fatalf("GetInEdgesByNodeIDs[b] = %v, want one edge from a", got)
	}
	// c has 3 in-edges (a→c, b→c, d→c).
	if got := inMap["c"]; len(got) != 3 {
		t.Fatalf("GetInEdgesByNodeIDs[c] = %v, want 3 edges", got)
	}
	froms := map[string]bool{}
	for _, e := range inMap["c"] {
		froms[e.From] = true
	}
	for _, want := range []string{"a", "b", "d"} {
		if !froms[want] {
			t.Fatalf("GetInEdgesByNodeIDs[c] missing edge from %q", want)
		}
	}
	if got := inMap["missing"]; len(got) != 0 {
		t.Fatalf("GetInEdgesByNodeIDs[missing] = %v, want empty", got)
	}

	// Empty / nil / empty-string inputs are no-ops.
	if got := readOutEdgesByNodeIDs(s, nil); len(got) != 0 {
		t.Fatalf("GetOutEdgesByNodeIDs(nil) returned %d entries", len(got))
	}
	if got := readInEdgesByNodeIDs(s, nil); len(got) != 0 {
		t.Fatalf("GetInEdgesByNodeIDs(nil) returned %d entries", len(got))
	}
	if got := readOutEdgesByNodeIDs(s, []string{}); len(got) != 0 {
		t.Fatalf("GetOutEdgesByNodeIDs([]) returned %d entries", len(got))
	}
	if got := readInEdgesByNodeIDs(s, []string{""}); len(got) != 0 {
		t.Fatalf("GetInEdgesByNodeIDs([\"\"]) returned %d entries", len(got))
	}
}

// testSymbolBundleSearcher exercises the optional
// graph_store.ContextSymbolBundleSearcher capability. The interface is opt-in
// (today only the disk backend implements it; the in-memory
// *Graph deliberately leaves it unimplemented so the engine's
// fallback path stays exercised) �?backends without the capability
// skip the subtest cleanly.
//
// Coverage:
//   - SymbolSearcher.BulkUpsertSymbolFTS + BuildSymbolIndex must be
//     called first so the FTS index is populated.
//   - SearchSymbolBundles returns a bundle per matched id with the
//     correct in/out edges attached.
//   - Empty / no-match query returns an empty bundle slice.
//
// idsOf is a small helper for the bundle assertions above.
func idsOf(bs []graph_store.SymbolBundle) []string {
	out := make([]string, 0, len(bs))
	for _, b := range bs {
		if b.Node != nil {
			out = append(out, b.Node.ID)
		}
	}
	sort.Strings(out)
	return out
}

// edgeSlicesMatch reports whether two edge slices contain the same
// (from, to, kind) tuples regardless of order. Used by the bundle
// assertions to ignore back-end-imposed ordering differences.
func edgeSlicesMatch(want, got []*basetypes.Edge) bool {
	if len(want) != len(got) {
		return false
	}
	wantKeys := edgeKeys(want)
	gotKeys := edgeKeys(got)
	sort.Strings(wantKeys)
	sort.Strings(gotKeys)
	for i := range wantKeys {
		if wantKeys[i] != gotKeys[i] {
			return false
		}
	}
	return true
}

// edgeKeys flattens a slice of edges into deterministic (from→to:kind)
// strings for ordered diffing.
func edgeKeys(es []*basetypes.Edge) []string {
	out := make([]string, 0, len(es))
	for _, e := range es {
		if e == nil {
			continue
		}
		out = append(out, fmt.Sprintf("%s->%s:%s", e.From, e.To, e.Kind))
	}
	return out
}

// testDeadCodeCandidator exercises the optional
// graph_store.ContextDeadCodeCandidator capability. Builds a small graph with
// nodes that fall into each filter case the analyzer cares about:
//
//   - zero in-edges (dead).
//   - in-edges of disallowed kind only (dead).
//   - in-edges of allowed kind (alive).
//   - mixed kinds across the candidate set (per-row allowlist must apply).
//
// The in-memory *graph_store.Graph implements this; the disk backend overrides
// with a server-side query. Both must return the same candidate set.
func testDeadCodeCandidator(t *testing.T, factory Factory) {
	t.Helper()
	s := newConformanceStore(t, factory)
	dc, ok := s.ConformanceStore.(graph_store.ContextDeadCodeCandidator)
	if !ok {
		t.Skip("backend does not implement graph_store.ContextDeadCodeCandidator")
	}

	// Functions: AliveFunc (called), DeadFunc (no in-edges),
	// ReadOnlyFunc (only EdgeReads �?disallowed for KindFunction).
	s.AddNodeContext(conformanceContext, mkNode("AliveFunc", "AliveFunc", "a.go", basetypes.KindFunction))
	s.AddNodeContext(conformanceContext, mkNode("DeadFunc", "DeadFunc", "a.go", basetypes.KindFunction))
	s.AddNodeContext(conformanceContext, mkNode("ReadOnlyFunc", "ReadOnlyFunc", "a.go", basetypes.KindFunction))
	s.AddNodeContext(conformanceContext, mkNode("Caller", "Caller", "a.go", basetypes.KindFunction))
	// Types: AliveType (referenced), DeadType (no in-edges).
	s.AddNodeContext(conformanceContext, mkNode("AliveType", "AliveType", "b.go", basetypes.KindType))
	s.AddNodeContext(conformanceContext, mkNode("DeadType", "DeadType", "b.go", basetypes.KindType))
	// Methods: AliveMethod (called), DeadMethod (no in-edges).
	s.AddNodeContext(conformanceContext, mkNode("AliveMethod", "AliveMethod", "c.go", basetypes.KindMethod))
	s.AddNodeContext(conformanceContext, mkNode("DeadMethod", "DeadMethod", "c.go", basetypes.KindMethod))

	// Edges that exercise the per-kind allowlist.
	e1 := mkEdge("Caller", "AliveFunc", basetypes.EdgeCalls)
	e1.Line = 1
	e2 := mkEdge("Caller", "ReadOnlyFunc", basetypes.EdgeReads)
	e2.Line = 2
	e3 := mkEdge("Caller", "AliveMethod", basetypes.EdgeCalls)
	e3.Line = 3
	e4 := mkEdge("Caller", "AliveType", basetypes.EdgeReferences)
	e4.Line = 4
	s.AddEdgeContext(conformanceContext, e1)
	s.AddEdgeContext(conformanceContext, e2)
	s.AddEdgeContext(conformanceContext, e3)
	s.AddEdgeContext(conformanceContext, e4)

	// Per-kind allowlist mirrors other.incomingUsageKinds for the
	// three kinds under test. Functions are alive on Calls/References;
	// methods on Calls/Implements; types on References/Instantiates.
	allowedKinds := []basetypes.NodeKind{
		basetypes.KindFunction,
		basetypes.KindMethod,
		basetypes.KindType,
	}
	allowedInEdges := map[basetypes.NodeKind][]basetypes.EdgeKind{
		basetypes.KindFunction: {basetypes.EdgeCalls, basetypes.EdgeReferences},
		basetypes.KindMethod:   {basetypes.EdgeCalls, basetypes.EdgeImplements},
		basetypes.KindType:     {basetypes.EdgeReferences, basetypes.EdgeInstantiates},
	}

	got, err := dc.DeadCodeCandidatesContext(conformanceContext, allowedKinds, allowedInEdges)
	if err != nil {
		t.Fatalf("DeadCodeCandidates: %v", err)
	}
	gotIDs := sortNodeIDs(got)
	// Caller has zero in-edges of any kind, so it surfaces too �?the
	// analyzer's per-kind allowlist would also flag it as a candidate
	// here. The backend's job is just the candidate set; post-filters
	// (exported / test / entry-point) run in Go.
	want := []string{"Caller", "DeadFunc", "DeadMethod", "DeadType", "ReadOnlyFunc"}
	if fmt.Sprint(gotIDs) != fmt.Sprint(want) {
		t.Fatalf("DeadCodeCandidates = %v\nwant %v", gotIDs, want)
	}

	// Empty kind list returns nothing �?never the whole graph_store.
	if got, err := dc.DeadCodeCandidatesContext(conformanceContext, nil, allowedInEdges); err != nil {
		t.Fatalf("DeadCodeCandidates(nil): %v", err)
	} else if len(got) != 0 {
		t.Fatalf("DeadCodeCandidates(nil) = %d, want 0", len(got))
	}

	// Empty per-kind allowlist means "any incoming edge counts as
	// usage" �?AliveFunc and ReadOnlyFunc (both have *some* in-edge)
	// drop out; only DeadFunc + Caller remain among functions.
	anyKind := map[basetypes.NodeKind][]basetypes.EdgeKind{
		basetypes.KindFunction: nil,
	}
	gotAny, err := dc.DeadCodeCandidatesContext(conformanceContext, []basetypes.NodeKind{basetypes.KindFunction}, anyKind)
	if err != nil {
		t.Fatalf("DeadCodeCandidates(any-kind): %v", err)
	}
	gotAnyIDs := sortNodeIDs(gotAny)
	wantAny := []string{"Caller", "DeadFunc"}
	if fmt.Sprint(gotAnyIDs) != fmt.Sprint(wantAny) {
		t.Fatalf("DeadCodeCandidates(any-kind) = %v\nwant %v", gotAnyIDs, wantAny)
	}
}

// testIfaceImplementsScanner exercises the optional
// graph_store.IfaceImplementsScanner capability. Seeds two interfaces (one
// with methods Meta, one without) plus a type that implements each;
// the row set must include only the (type, iface) tuple whose target
// has a Meta[basetypes.MetaMethods] payload �?the no-meta interface drops out.
// testNodeDegreeAggregator exercises the optional
// basetypes.NodeDegreeAggregator capability. Builds a small graph with
// nodes that cover every classification branch
// graph_store.GraphConnectivity / graph_store.ClassifyZeroEdge care about:
//
//   - isolated (zero edges).
//   - leaf (exactly one edge in either direction).
//   - usage-edge in-bound only (alive �?at least one EdgeCalls in).
//   - non-usage-edge in-bound only (no EdgeCalls / EdgeReferences /
//     etc �?counts as "likely unused").
//   - usage-edge mixed with non-usage in-edges (still alive).
//   - unknown id (must be elided).
//
// testNodeFanAggregator exercises the optional
// graph_store.ContextNodeFanAggregator capability. Builds a small graph that
// exercises the per-direction kind filter independently:
//
//   - Hub: high fan-in (Calls + References) AND high fan-out (Calls).
//   - Leaf: zero fan in either direction.
//   - ReadHeavy: incoming Reads only �?fan-in must be 0 when the
//     filter is Calls+References.
//   - CallerOnly: outgoing Calls only �?fan-out non-zero, fan-in 0.
//   - Unknown id elided.
func testNodeFanAggregator(t *testing.T, factory Factory) {
	t.Helper()
	s := newConformanceStore(t, factory)
	fa, ok := s.ConformanceStore.(graph_store.ContextNodeFanAggregator)
	if !ok {
		t.Skip("backend does not implement graph_store.ContextNodeFanAggregator")
	}

	s.AddNodeContext(conformanceContext, mkNode("Hub", "Hub", "a.go", basetypes.KindFunction))
	s.AddNodeContext(conformanceContext, mkNode("Leaf", "Leaf", "a.go", basetypes.KindFunction))
	s.AddNodeContext(conformanceContext, mkNode("ReadHeavy", "ReadHeavy", "a.go", basetypes.KindFunction))
	s.AddNodeContext(conformanceContext, mkNode("CallerOnly", "CallerOnly", "a.go", basetypes.KindFunction))
	s.AddNodeContext(conformanceContext, mkNode("Target1", "Target1", "a.go", basetypes.KindFunction))
	s.AddNodeContext(conformanceContext, mkNode("Target2", "Target2", "a.go", basetypes.KindFunction))
	s.AddNodeContext(conformanceContext, mkNode("Src1", "Src1", "a.go", basetypes.KindFunction))
	s.AddNodeContext(conformanceContext, mkNode("Src2", "Src2", "a.go", basetypes.KindFunction))

	// Hub: 2 incoming Calls + 1 incoming Reference + 2 outgoing
	// Calls + 1 outgoing Reference. With fan-in=Calls+Refs and
	// fan-out=Calls: fan_in=3, fan_out=2.
	add := func(from, to string, kind basetypes.EdgeKind, line int) {
		e := mkEdge(from, to, kind)
		e.Line = line
		s.AddEdgeContext(conformanceContext, e)
	}
	add("Src1", "Hub", basetypes.EdgeCalls, 1)
	add("Src2", "Hub", basetypes.EdgeCalls, 2)
	add("Src1", "Hub", basetypes.EdgeReferences, 3)
	add("Hub", "Target1", basetypes.EdgeCalls, 4)
	add("Hub", "Target2", basetypes.EdgeCalls, 5)
	add("Hub", "Target1", basetypes.EdgeReferences, 6)

	// ReadHeavy: incoming Reads only.
	add("Src1", "ReadHeavy", basetypes.EdgeReads, 7)
	add("Src2", "ReadHeavy", basetypes.EdgeReads, 8)

	// CallerOnly: outgoing Calls only.
	add("CallerOnly", "Target1", basetypes.EdgeCalls, 9)

	ids := []string{"Hub", "Leaf", "ReadHeavy", "CallerOnly", "unknown::id"}
	rows, err := fa.NodeFanCountsContext(conformanceContext, ids,
		[]basetypes.EdgeKind{basetypes.EdgeCalls, basetypes.EdgeReferences},
		[]basetypes.EdgeKind{basetypes.EdgeCalls},
	)
	if err != nil {
		t.Fatalf("NodeFanCounts: %v", err)
	}

	byID := make(map[string]graph_store.NodeFanRow, len(rows))
	for _, r := range rows {
		byID[r.NodeID] = r
	}
	if _, ok := byID["unknown::id"]; ok {
		t.Fatalf("NodeFanCounts must elide unknown ids, got row")
	}

	type want struct{ in, out int }
	cases := map[string]want{
		"Hub":        {3, 2},
		"Leaf":       {0, 0},
		"ReadHeavy":  {0, 0},
		"CallerOnly": {0, 1},
	}
	for id, w := range cases {
		got, ok := byID[id]
		if !ok {
			t.Errorf("missing row for %s", id)
			continue
		}
		if got.FanIn != w.in || got.FanOut != w.out {
			t.Errorf("row %s = in=%d out=%d, want in=%d out=%d",
				id, got.FanIn, got.FanOut, w.in, w.out)
		}
	}

	// Empty ids returns nil.
	if got, err := fa.NodeFanCountsContext(conformanceContext, nil, []basetypes.EdgeKind{basetypes.EdgeCalls}, nil); err != nil {
		t.Fatalf("NodeFanCounts(nil): %v", err)
	} else if len(got) != 0 {
		t.Fatalf("NodeFanCounts(nil) = %d, want 0", len(got))
	}

	// Empty kind sets �?all-zero rows for known ids only.
	zeros, err := fa.NodeFanCountsContext(conformanceContext, []string{"Hub", "unknown::id"}, nil, nil)
	if err != nil {
		t.Fatalf("NodeFanCounts(empty kinds): %v", err)
	}
	if len(zeros) != 1 {
		t.Fatalf("NodeFanCounts(empty kinds) = %d rows, want 1 (Hub only)", len(zeros))
	}
	if zeros[0].NodeID != "Hub" || zeros[0].FanIn != 0 || zeros[0].FanOut != 0 {
		t.Fatalf("NodeFanCounts(empty kinds) = %+v, want Hub/0/0", zeros[0])
	}
}

// testFileImporters exercises the optional graph_store.FileImporters
// capability. Seeds two importing files (one production, one test)
// plus an unrelated import edge that targets a different file. The
// returned rows must include exactly the importers of the target
// file �?both via the file-node ID and via the FilePath-on-symbol
// shape �?and must not surface the unrelated edge.
// testInEdgeCounter exercises the optional graph_store.InEdgeCounter
// capability. Seeds a small graph and asserts the per-To fan-in
// count matches what an AllEdges-bucketing loop would compute for
// the same edge-kind set.
// testNodesInFilesByKindFinder exercises the optional
// basetypes.NodesInFilesByKindFinder capability. Seeds a graph spanning
// three files and three kinds; the result must include only the
// requested-kind nodes whose FilePath sits in the requested file
// set.
// testEdgesByKindsScanner exercises the optional
// basetypes.EdgesByKindsScanner capability. Builds a small graph with a
// mix of edge kinds, then verifies the streaming filter returns
// exactly the union of the requested kinds in any order. Covers the
// edge cases that the edge-driven analyzers rely on: zero-match (no
// edge matches the requested kinds), empty filter (yields nothing �?// never a whole-table scan), and early stop honouring the iterator
// contract.
// testNodesByKindsScanner exercises the optional basetypes.NodesByKindsScanner
// capability. Seeds nodes of several kinds, including ones whose Meta
// holds the keys the metadata analyzers read, and asserts:
//   - the IN-list returns exactly the union of the requested kinds
//     (with nodes' Meta intact so post-filtering still works);
//   - kinds the caller did not request never surface;
//   - empty / nil kinds returns nil without scanning;
//   - duplicate kinds in the input never duplicate the output.
//
// The Meta-preservation assertion is the load-bearing one: every
// downstream handler still runs its meta gate in Go after the kind
// pushdown, so the capability is worthless if Meta doesn't round-trip
// through the backend.
// testEdgeKindCounter exercises the optional basetypes.EdgeKindCounter
// capability. Seeds a graph with several kinds in different
// frequencies and asserts the per-kind tally matches what an
// AllEdges()+map[kind]++ loop would compute.
// testCrossRepoEdgeAggregator exercises the optional
// graph_store.CrossRepoEdgeAggregator capability. Seeds a two-repo graph
// with one cross_repo_calls + one cross_repo_implements and two
// same-repo edges of other kinds. Asserts the per-triple counts and
// that single-repo edges drop out.
// testFileImportAggregator exercises the optional
// graph_store.FileImportAggregator capability. Seeds a graph with several
// import edges and asserts the per-target-file counts. Covers both
// the unscoped and the scope-bound paths plus the file-node-by-ID
// vs symbol-FilePath import shapes.
// testInDegreeForNodes exercises the optional graph_store.InDegreeForNodes
// capability. Seeds a tiny graph with three targets carrying 0 / 1 / 3
// incoming edges (of mixed kinds) and asserts the counter returns the
// per-target count restricted to the caller's id set.
// testReachableForwardByKinds exercises the optional
// graph_store.ReachableForwardByKinds capability. Seeds a small directed
// graph mixing allowed and disallowed edge kinds, then asserts the
// closure from the seed set is the transitive subset reachable
// through only the allowed kinds.
// testThrowerErrorSurfacer exercises the optional
// graph_store.ThrowerErrorSurfacer capability. Seeds throwers with mixed
// error targets and EdgeEmits→KindString attachments, asserts the
// per-thrower row dedup + path-prefix filter both fire.
// testEdgeAdjacencyForKinds exercises the optional
// basetypes.EdgeAdjacencyForKinds capability. Seeds a graph mixing
// function/method/type nodes joined by Calls / References / Writes
// edges and asserts the iterator yields only (from, to) pairs whose
// edge kind is in the allowed set AND whose endpoints both fall in
// the allowed node-kind set.
// testCommunityCrossingsByKind exercises the optional
// graph_store.CommunityCrossingsByKind capability. Seeds a small graph
// with a known community partition and asserts per-source crossing
// counts match for: no edges, all-same-community, all-cross, mixed.
// testNodeIDsByKinds exercises the optional basetypes.NodeIDsByKinds
// capability. Seeds nodes of several kinds and asserts the
// projection returns just the IDs of the requested kinds, with
// duplicates collapsed and empty input returning nil.
// testMemberMethodsByType exercises the optional
// graph_store.MemberMethodsByType capability. Seeds a graph with multiple
// types, their methods, and a non-method EdgeMemberOf edge to verify
// the kind gate.
// testStructuralParentEdges exercises the optional
// graph_store.StructuralParentEdges capability. Seeds a mix of extends /
// implements / composes edges with varying endpoint kinds.
// testCrossRepoCandidates exercises the optional
// graph_store.CrossRepoCandidates capability. Seeds same-repo and
// cross-repo edges and asserts only the distinct, non-empty
// repo-prefix pairs survive.
// testExtractCandidates exercises the optional
// graph_store.ExtractCandidatesScanner capability. Builds a graph with
// three functions:
//   - Long+Hot:   long body, 3 distinct callers, 6 distinct callees
//     (passes every threshold).
//   - Long+Cold:  long body, 1 caller, 6 callees (fails minCallers).
//   - Short+Hot:  short body, 3 callers, 6 callees (fails minLines).
//
// testFileSymbolNamesByPaths exercises the optional
// graph_store.FileSymbolNamesByPaths capability.
// testClassHierarchyTraverser exercises the optional
// graph_store.ClassHierarchyTraverser capability.
// testFileEditingContext exercises the optional
// graph_store.FileEditingContext capability.
// testNodeDegreeByKinds exercises the optional
// basetypes.NodeDegreeByKinds capability.
// testChurnEnrichmentSidecar verifies the churn enrichment sidecar
// conformance for the churn enrichment capability (change A): write,
// read-all vs read-by-prefix, idempotent overwrite, per-repo isolation,
// and delete.
func testChurnEnrichmentSidecar(t *testing.T, factory Factory) {
	t.Helper()
	s := newConformanceStore(t, factory)
	scopeA, scopeB := registerConformanceSidecarScopes(t, s.ConformanceStore)
	w, ok := s.ConformanceStore.(graphsidecar.ChurnWriter)
	if !ok {
		t.Skip("backend does not implement enrichment.ChurnWriter")
	}
	r, ok := s.ConformanceStore.(graphsidecar.ChurnReader)
	if !ok {
		t.Skip("backend implements enrichment.ChurnWriter but not ChurnReader")
	}

	// Empty store + empty input are no-ops.
	if got := r.ChurnRows(scopeA); len(got) != 0 {
		t.Fatalf("ChurnRows(empty store) = %v, want empty", got)
	}
	if err := w.BulkSetChurn(scopeA, nil); err != nil {
		t.Fatalf("BulkSetChurn(nil): %v", err)
	}

	rowsA := []graphsidecar.Churn{
		{NodeID: "a.go", CommitCount: 5, AgeDays: 30, ChurnRate: 1.5, LastAuthor: "x@y", LastCommitAt: "2026-01-01T00:00:00Z", HeadSHA: "abc", Branch: "main", ComputedAt: "2026-06-01T00:00:00Z"},
		{NodeID: "a.go::Foo", CommitCount: 2, AgeDays: 10, ChurnRate: 0.2, LastAuthor: "z@y", LastCommitAt: "2026-02-01T00:00:00Z"},
	}
	rowsB := []graphsidecar.Churn{
		{NodeID: "b.go::Bar", CommitCount: 9, AgeDays: 90, ChurnRate: 0.1, LastAuthor: "q@y"},
	}
	if err := w.BulkSetChurn(scopeA, rowsA); err != nil {
		t.Fatalf("BulkSetChurn(repoA): %v", err)
	}
	if err := w.BulkSetChurn(scopeB, rowsB); err != nil {
		t.Fatalf("BulkSetChurn(repoB): %v", err)
	}

	// Per-repo read isolation.
	if got := r.ChurnRows(scopeA); len(got) != 2 {
		t.Fatalf("ChurnRows(repoA) len = %d, want 2", len(got))
	}
	if got := r.ChurnRows(scopeB); len(got) != 1 {
		t.Fatalf("ChurnRows(repoB) len = %d, want 1", len(got))
	}
	// Empty prefix returns ALL rows across repos.
	all := r.ChurnRows("")
	if len(all) != 3 {
		t.Fatalf("ChurnRows(\"\") len = %d, want 3 (all repos)", len(all))
	}

	// Field round-trip + scope_id stamping.
	byID := map[string]graphsidecar.Churn{}
	for _, e := range all {
		byID[e.NodeID] = e
	}
	foo := byID["a.go"]
	if foo.ScopeID != scopeA || foo.CommitCount != 5 || foo.ChurnRate != 1.5 ||
		foo.LastAuthor != "x@y" || foo.LastCommitAt != "2026-01-01T00:00:00Z" ||
		foo.HeadSHA != "abc" || foo.Branch != "main" {
		t.Fatalf("round-trip mismatch for a.go: %+v", foo)
	}

	// Idempotent overwrite (INSERT OR REPLACE on node_id).
	rowsA[0].CommitCount = 99
	if err := w.BulkSetChurn(scopeA, rowsA[:1]); err != nil {
		t.Fatalf("BulkSetChurn(overwrite): %v", err)
	}
	for _, e := range r.ChurnRows(scopeA) {
		if e.NodeID == "a.go" && e.CommitCount != 99 {
			t.Fatalf("overwrite failed: a.go commit_count = %d, want 99", e.CommitCount)
		}
	}

	// Delete.
	if err := w.DeleteChurn(scopeA, []string{"a.go", "a.go::Foo"}); err != nil {
		t.Fatalf("DeleteChurn: %v", err)
	}
	if got := r.ChurnRows(scopeA); len(got) != 0 {
		t.Fatalf("ChurnRows(repoA) after delete = %d, want 0", len(got))
	}
	if got := r.ChurnRows(scopeB); len(got) != 1 {
		t.Fatalf("DeleteChurn must not touch repoB: len = %d, want 1", len(got))
	}
}

// testCoverageEnrichmentSidecar mirrors the churn sidecar conformance.
func testCoverageEnrichmentSidecar(t *testing.T, factory Factory) {
	t.Helper()
	s := newConformanceStore(t, factory)
	scopeA, scopeB := registerConformanceSidecarScopes(t, s.ConformanceStore)
	w, ok := s.ConformanceStore.(graphsidecar.CoverageWriter)
	if !ok {
		t.Skip("backend does not implement enrichment.CoverageWriter")
	}
	r, ok := s.ConformanceStore.(graphsidecar.CoverageReader)
	if !ok {
		t.Skip("backend implements enrichment.CoverageWriter but not CoverageReader")
	}
	if got := r.CoverageRows(scopeA); len(got) != 0 {
		t.Fatalf("CoverageRows(empty) = %v, want empty", got)
	}
	if err := w.BulkSetCoverage(scopeA, nil); err != nil {
		t.Fatalf("BulkSetCoverage(nil): %v", err)
	}
	rowsA := []graphsidecar.Coverage{
		{NodeID: "a.go::Foo", CoveragePct: 87.5, NumStmt: 8, Hit: 7},
		{NodeID: "a.go::Bar", CoveragePct: 0, NumStmt: 3, Hit: 0},
	}
	rowsB := []graphsidecar.Coverage{{NodeID: "b.go::Baz", CoveragePct: 100, NumStmt: 1, Hit: 1}}
	if err := w.BulkSetCoverage(scopeA, rowsA); err != nil {
		t.Fatalf("BulkSetCoverage(repoA): %v", err)
	}
	if err := w.BulkSetCoverage(scopeB, rowsB); err != nil {
		t.Fatalf("BulkSetCoverage(repoB): %v", err)
	}
	if got := r.CoverageRows(scopeA); len(got) != 2 {
		t.Fatalf("CoverageRows(repoA) = %d, want 2", len(got))
	}
	if got := r.CoverageRows(""); len(got) != 3 {
		t.Fatalf("CoverageRows(all) = %d, want 3", len(got))
	}
	byID := map[string]graphsidecar.Coverage{}
	for _, e := range r.CoverageRows("") {
		byID[e.NodeID] = e
	}
	foo := byID["a.go::Foo"]
	if foo.ScopeID != scopeA || foo.CoveragePct != 87.5 || foo.NumStmt != 8 || foo.Hit != 7 {
		t.Fatalf("round-trip mismatch: %+v", foo)
	}
	rowsA[0].CoveragePct = 12.0
	if err := w.BulkSetCoverage(scopeA, rowsA[:1]); err != nil {
		t.Fatalf("overwrite: %v", err)
	}
	for _, e := range r.CoverageRows(scopeA) {
		if e.NodeID == "a.go::Foo" && e.CoveragePct != 12.0 {
			t.Fatalf("overwrite failed: %v", e.CoveragePct)
		}
	}
	if err := w.DeleteCoverage(scopeA, []string{"a.go::Foo", "a.go::Bar"}); err != nil {
		t.Fatalf("DeleteCoverage: %v", err)
	}
	if got := r.CoverageRows(scopeA); len(got) != 0 {
		t.Fatalf("after delete repoA = %d, want 0", len(got))
	}
	if got := r.CoverageRows(scopeB); len(got) != 1 {
		t.Fatalf("delete must not touch repoB: %d", len(got))
	}
}

// testReleaseEnrichmentSidecar mirrors the churn/coverage sidecar conformance.
func testReleaseEnrichmentSidecar(t *testing.T, factory Factory) {
	t.Helper()
	s := newConformanceStore(t, factory)
	scopeA, scopeB := registerConformanceSidecarScopes(t, s.ConformanceStore)
	w, ok := s.ConformanceStore.(graphsidecar.ReleaseWriter)
	if !ok {
		t.Skip("backend does not implement enrichment.ReleaseWriter")
	}
	r := s.ConformanceStore.(graphsidecar.ReleaseReader)
	if err := w.BulkSetReleases(scopeA, nil); err != nil {
		t.Fatalf("BulkSetReleases(nil): %v", err)
	}
	if err := w.BulkSetReleases(scopeA, []graphsidecar.Release{
		{NodeID: "a.go", AddedIn: "v1.0.0"},
		{NodeID: "b.go", AddedIn: "v1.2.0"},
	}); err != nil {
		t.Fatalf("BulkSetReleases(repoA): %v", err)
	}
	if err := w.BulkSetReleases(scopeB, []graphsidecar.Release{{NodeID: "c.go", AddedIn: "v2.0.0"}}); err != nil {
		t.Fatalf("BulkSetReleases(repoB): %v", err)
	}
	if got := r.ReleaseRows(scopeA); len(got) != 2 {
		t.Fatalf("ReleaseRows(repoA) = %d, want 2", len(got))
	}
	if got := r.ReleaseRows(""); len(got) != 3 {
		t.Fatalf("ReleaseRows(all) = %d, want 3", len(got))
	}
	byID := map[string]graphsidecar.Release{}
	for _, e := range r.ReleaseRows("") {
		byID[e.NodeID] = e
	}
	if byID["a.go"].AddedIn != "v1.0.0" || byID["a.go"].ScopeID != scopeA {
		t.Fatalf("round-trip mismatch: %+v", byID["a.go"])
	}
	if err := w.DeleteReleases(scopeA, []string{"a.go", "b.go"}); err != nil {
		t.Fatalf("DeleteReleases: %v", err)
	}
	if got := r.ReleaseRows(scopeA); len(got) != 0 {
		t.Fatalf("after delete repoA = %d, want 0", len(got))
	}
	if got := r.ReleaseRows(scopeB); len(got) != 1 {
		t.Fatalf("delete must not touch repoB: %d", len(got))
	}
}

// testBlameEnrichmentSidecar mirrors the other enrichment sidecars.
func testBlameEnrichmentSidecar(t *testing.T, factory Factory) {
	t.Helper()
	s := newConformanceStore(t, factory)
	scopeA, scopeB := registerConformanceSidecarScopes(t, s.ConformanceStore)
	w, ok := s.ConformanceStore.(graphsidecar.BlameWriter)
	if !ok {
		t.Skip("backend does not implement enrichment.BlameWriter")
	}
	r := s.ConformanceStore.(graphsidecar.BlameReader)
	if err := w.BulkSetBlame(scopeA, nil); err != nil {
		t.Fatalf("BulkSetBlame(nil): %v", err)
	}
	if err := w.BulkSetBlame(scopeA, []graphsidecar.Blame{
		{NodeID: "a.go::Foo", Commit: "abc", Email: "x@y", Timestamp: 1700000000},
		{NodeID: "a.go::Bar", Commit: "def", Email: "z@y", Timestamp: 1700001000},
	}); err != nil {
		t.Fatalf("BulkSetBlame(repoA): %v", err)
	}
	if err := w.BulkSetBlame(scopeB, []graphsidecar.Blame{{NodeID: "b.go::Baz", Commit: "ghi", Email: "q@y", Timestamp: 1700002000}}); err != nil {
		t.Fatalf("BulkSetBlame(repoB): %v", err)
	}
	if got := r.BlameRows(scopeA); len(got) != 2 {
		t.Fatalf("BlameRows(repoA) = %d, want 2", len(got))
	}
	if got := r.BlameRows(""); len(got) != 3 {
		t.Fatalf("BlameRows(all) = %d, want 3", len(got))
	}
	byID := map[string]graphsidecar.Blame{}
	for _, e := range r.BlameRows("") {
		byID[e.NodeID] = e
	}
	foo := byID["a.go::Foo"]
	if foo.ScopeID != scopeA || foo.Commit != "abc" || foo.Email != "x@y" || foo.Timestamp != 1700000000 {
		t.Fatalf("round-trip mismatch: %+v", foo)
	}
	if err := w.DeleteBlame(scopeA, []string{"a.go::Foo", "a.go::Bar"}); err != nil {
		t.Fatalf("DeleteBlame: %v", err)
	}
	if got := r.BlameRows(scopeA); len(got) != 0 {
		t.Fatalf("after delete repoA = %d, want 0", len(got))
	}
	if got := r.BlameRows(scopeB); len(got) != 1 {
		t.Fatalf("delete must not touch repoB: %d", len(got))
	}
}

// testContractBridgeRoundTrip verifies the contract-bridge subgraph
// survives the backend: a KindContractBridge node with its grouped
// Meta (incl. a []string repo spread), EdgeBridges edges carrying
// Meta[basetypes.MetaSide], kind-filtered retrieval, and the EvictFile path the
// bridge re-materialisation pass uses to drop the prior generation.
func testContractBridgeRoundTrip(t *testing.T, factory Factory) {
	t.Helper()
	s := newConformanceStore(t, factory)

	const bridgeFile = "contracts://bridges"
	s.AddNodeContext(conformanceContext, &basetypes.Node{
		ID: "http::GET::/v1/users", Kind: basetypes.KindContract,
		Name: "http::GET::/v1/users", FilePath: "svc-a/routes.go",
		RepoPrefix: "svc-a",
	})
	s.AddNodeContext(conformanceContext, &basetypes.Node{
		ID: "grpc::Users::GetUser", Kind: basetypes.KindContract,
		Name: "grpc::Users::GetUser", FilePath: "svc-b/client.go",
		RepoPrefix: "svc-b",
	})
	s.AddNodeContext(conformanceContext, &basetypes.Node{
		ID: "bridge::http::GET::/v1/users", Kind: basetypes.KindContractBridge,
		Name: "GET /v1/users", FilePath: bridgeFile,
		RepoPrefix: "svc-a",
		Meta: map[string]any{
			basetypes.MetaContractType:  "http",
			basetypes.MetaCanonicalKey:  "GET /v1/users",
			basetypes.MetaRepos:         []string{"svc-a", "svc-b"},
			basetypes.MetaProviderCount: 1,
			basetypes.MetaConsumerCount: 2,
			basetypes.MetaCrossRepo:     true,
		},
	})
	s.AddEdgeContext(conformanceContext, &basetypes.Edge{
		From: "bridge::http::GET::/v1/users", To: "http::GET::/v1/users",
		Kind: basetypes.EdgeBridges, SourceFile: bridgeFile,
		Meta: map[string]any{basetypes.MetaSide: "both"},
	})
	s.AddEdgeContext(conformanceContext, &basetypes.Edge{
		From: "bridge::http::GET::/v1/users", To: "grpc::Users::GetUser",
		Kind: basetypes.EdgeBridges, SourceFile: bridgeFile,
		Meta: map[string]any{basetypes.MetaSide: "consumer"},
	})

	got := readNode(s, "bridge::http::GET::/v1/users")
	if got == nil {
		t.Fatalf("bridge node did not round-trip")
	}
	if got.Kind != basetypes.KindContractBridge {
		t.Fatalf("bridge kind = %q, want %q", got.Kind, basetypes.KindContractBridge)
	}
	if got.Meta == nil {
		t.Fatalf("bridge Meta not preserved")
	}
	if got.Meta[basetypes.MetaCanonicalKey] != "GET /v1/users" {
		t.Fatalf("Meta[canonical_key] = %v", got.Meta[basetypes.MetaCanonicalKey])
	}
	switch repos := got.Meta[basetypes.MetaRepos].(type) {
	case []string:
		if len(repos) != 2 || repos[0] != "svc-a" || repos[1] != "svc-b" {
			t.Fatalf("Meta[repos] = %v", repos)
		}
	case []any:
		if len(repos) != 2 || repos[0] != "svc-a" || repos[1] != "svc-b" {
			t.Fatalf("Meta[repos] = %v", repos)
		}
	default:
		t.Fatalf("Meta[repos] has unexpected type %T (%v)", got.Meta[basetypes.MetaRepos], got.Meta[basetypes.MetaRepos])
	}

	var byKind []*basetypes.Node
	for _, n := range readNodesByKind(s, basetypes.KindContractBridge) {
		byKind = append(byKind, n)
	}
	if len(byKind) != 1 || byKind[0].ID != "bridge::http::GET::/v1/users" {
		t.Fatalf("NodesByKind(contract_bridge) = %v", byKind)
	}

	out := readOutEdges(s, "bridge::http::GET::/v1/users")
	sides := map[string]string{}
	for _, e := range out {
		if e.Kind != basetypes.EdgeBridges {
			t.Fatalf("unexpected out-edge kind %q", e.Kind)
		}
		side, _ := e.Meta[basetypes.MetaSide].(string)
		sides[e.To] = side
	}
	if sides["http::GET::/v1/users"] != "both" || sides["grpc::Users::GetUser"] != "consumer" {
		t.Fatalf("EdgeBridges side meta did not round-trip: %v", sides)
	}

	// The reverse direction the impact query walks.
	var inKinds []basetypes.EdgeKind
	for _, e := range readInEdges(s, "http::GET::/v1/users") {
		inKinds = append(inKinds, e.Kind)
	}
	if len(inKinds) != 1 || inKinds[0] != basetypes.EdgeBridges {
		t.Fatalf("GetInEdges(contract) = %v, want one bridges edge", inKinds)
	}

	// Evicting the synthetic bridge file must drop the bridge node and
	// its edges while leaving the contract nodes untouched �?this is
	// the idempotency mechanism the materialisation pass relies on.
	nodesRemoved, edgesRemoved, err := s.EvictFileContext(conformanceContext, bridgeFile)
	if err != nil {
		t.Fatalf("EvictFile: %v", err)
	}
	if nodesRemoved != 1 {
		t.Fatalf("EvictFile removed %d nodes, want 1", nodesRemoved)
	}
	if edgesRemoved != 2 {
		t.Fatalf("EvictFile removed %d edges, want 2", edgesRemoved)
	}
	if readNode(s, "bridge::http::GET::/v1/users") != nil {
		t.Fatalf("bridge node survived EvictFile")
	}
	if readNode(s, "http::GET::/v1/users") == nil || readNode(s, "grpc::Users::GetUser") == nil {
		t.Fatalf("contract nodes must survive bridge eviction")
	}
	if got := readInEdges(s, "http::GET::/v1/users"); len(got) != 0 {
		t.Fatalf("stale bridge in-edges survived eviction: %v", got)
	}
}
