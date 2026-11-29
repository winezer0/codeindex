package graph_memory

import (
	"context"
	"fmt"
	"runtime"
	"testing"

	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/parser/basetypes"
)

// BenchmarkPersistedDedupClone measures the complete snapshot, batch validation,
// metadata copying, persisted-edge deduplication, and adjacency-index rebuild.
// The historical Parser implementation is selected with a Go source overlay;
// freezing only snapshotStructure would use the new deduplicator in both runs.
func BenchmarkPersistedDedupClone(b *testing.B) {
	for _, fixture := range []struct {
		name         string
		nodes, edges int
	}{
		{name: "empty"},
		{name: "small", nodes: 16, edges: 32},
		{name: "spread", nodes: 4096, edges: 4096},
		{name: "node-heavy", nodes: 8192, edges: 64},
		{name: "edge-dense", nodes: 64, edges: 8192},
	} {
		b.Run(fixture.name, func(b *testing.B) {
			b.StopTimer()
			graph := persistedDedupCloneGraph(b, fixture.name, fixture.nodes, fixture.edges)
			ctx := context.Background()
			b.ReportAllocs()
			b.ResetTimer()
			b.StartTimer()
			for range b.N {
				clone, err := graph.CloneContext(ctx)
				if err != nil {
					b.Fatal(err)
				}
				runtime.KeepAlive(clone)
			}
			b.StopTimer()
			runtime.KeepAlive(graph)
		})
	}
}

// persistedDedupCloneGraph prepares canonical scoped facts outside the timer.
func persistedDedupCloneGraph(b *testing.B, name string, nodeCount, edgeCount int) *Graph {
	b.Helper()
	graph := New()
	if nodeCount == 0 {
		return graph
	}
	const project = "."
	label := "persisted-dedup-clone-" + name
	repository := memoryTestRepositoryScope(label)
	scopeID, err := scope.BuildScopeID(repository.WorkspaceID, repository.RepoPrefix, project)
	if err != nil {
		b.Fatal(err)
	}
	ctx := context.Background()
	if err := graph.RegisterScopeContext(ctx, scope.CodeScope{
		ScopeID: scopeID, WorkspaceID: repository.WorkspaceID,
		RepoPrefix: repository.RepoPrefix, ProjectID: project, IdentityVersion: scope.IdentityVersion,
	}); err != nil {
		b.Fatal(err)
	}
	nodes := make([]*basetypes.Node, nodeCount)
	for index := range nodes {
		nodes[index] = canonicalMemoryTestNode(stampMemoryTestNode(&basetypes.Node{
			Kind: basetypes.KindFunction, Name: fmt.Sprintf("Function%d", index),
			FilePath:  fmt.Sprintf("package%d/file%d.go", index/32, index%32),
			StartLine: index + 1, StartCol: 1, ScopeID: scopeID, Language: basetypes.LanguageGo,
			Meta: map[string]any{
				"label":  fmt.Sprintf("node-%d", index),
				"nested": map[string]any{"flags": []string{"source", "typed"}},
			},
		}, label))
	}
	edges := make([]*basetypes.Edge, edgeCount)
	for index := range edges {
		from, to := nodes[index%len(nodes)], nodes[(index*17+1)%len(nodes)]
		edges[index] = &basetypes.Edge{
			From: from.ID, To: to.ID, Kind: basetypes.EdgeCalls,
			SourceFile: from.FilePath, Line: index/16 + 1, SourceCol: index%16 + 1,
			Origin: basetypes.OriginTextMatched,
			Meta: map[string]any{
				"label":  fmt.Sprintf("edge-%d", index),
				"nested": map[string]any{"flags": []string{"call", "retained"}, "slot": index % 4},
			},
		}
	}
	if err := graph.AddBatchContext(ctx, nodes, edges); err != nil {
		b.Fatal(err)
	}
	// Distinct source positions must survive construction, including dense pairs.
	if got := len(graph.allNodes()); got != nodeCount {
		b.Fatalf("fixture node count = %d, want %d", got, nodeCount)
	}
	if got := len(graph.allEdges()); got != edgeCount {
		b.Fatalf("fixture edge count = %d, want %d", got, edgeCount)
	}
	return graph
}
