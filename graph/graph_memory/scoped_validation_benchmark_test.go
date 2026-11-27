package graph_memory

import (
	"context"
	"fmt"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/parser/basetypes"
)

func BenchmarkGraph_AddEdgeScopedValidation(b *testing.B) {
	ctx := context.Background()
	const label = "scoped-validation-benchmark"
	repository := memoryTestRepositoryScope(label)
	scopeID, err := scope.BuildScopeID(repository.WorkspaceID, repository.RepoPrefix, ".")
	if err != nil {
		b.Fatal(err)
	}
	graph := New()
	if err := graph.RegisterScopeContext(ctx, scope.CodeScope{
		ScopeID: scopeID, WorkspaceID: repository.WorkspaceID,
		RepoPrefix: repository.RepoPrefix, ProjectID: ".", IdentityVersion: scope.IdentityVersion,
	}); err != nil {
		b.Fatal(err)
	}
	var fromID, toID string
	for i := range 10000 {
		node := canonicalMemoryTestNode(stampMemoryTestNode(&basetypes.Node{
			Kind: basetypes.KindFunction, Name: fmt.Sprintf("function-%d", i),
			FilePath: fmt.Sprintf("pkg-%d/file.go", i/100), StartLine: i + 1, ScopeID: scopeID,
		}, label))
		if err := graph.AddNodeContext(ctx, node); err != nil {
			b.Fatal(err)
		}
		if i == 0 {
			fromID = node.ID
		} else if i == 1 {
			toID = node.ID
		}
	}
	edge := &basetypes.Edge{From: fromID, To: toID, Kind: basetypes.EdgeCalls}
	for _, benchmark := range []struct {
		name  string
		check func() error
	}{
		{name: "full-snapshot-baseline", check: func() error { return validateEndpointsWithFullSnapshot(graph, nil, []*basetypes.Edge{edge}) }},
		{name: "targeted-endpoint-lookup", check: func() error { return graph.validateEdgeEndpoints(nil, []*basetypes.Edge{edge}) }},
	} {
		b.Run(benchmark.name, func(b *testing.B) {
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				if err := benchmark.check(); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

func validateEndpointsWithFullSnapshot(graph *Graph, batchNodes []*basetypes.Node, edges []*basetypes.Edge) error {
	nodes := make(map[string]*basetypes.Node)
	for _, node := range graph.allNodes() {
		if node != nil {
			nodes[node.ID] = node
		}
	}
	for _, node := range batchNodes {
		if node != nil {
			nodes[node.ID] = node
		}
	}
	return graph_store.ValidateScopedEdgeEndpoints(nodes, edges)
}
