package traverse_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/winezer0/codeindex/analysiscontract"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_sqlite"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/graph/graphquery"
	querypolicy "github.com/winezer0/codeindex/graph/graphquery/policy"
	"github.com/winezer0/codeindex/graph/graphquery/traverse"
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/parser/basetypes"
)

// BenchmarkDispatchProjectionScale measures complete Dispatch index builds and
// cached queries. Set MGC_GRAPH_BENCH_SIZES=100000,1000000 for large runs.
func BenchmarkDispatchProjectionScale(b *testing.B) {
	for _, size := range graphBenchmarkSizes() {
		for _, backend := range []string{"memory", "sqlite"} {
			b.Run(fmt.Sprintf("%s/nodes_%d", backend, size), func(b *testing.B) {
				reader, closeStore := benchmarkDispatchStore(b, backend, size)
				defer closeStore()
				b.Run("construct", func(b *testing.B) {
					b.ReportAllocs()
					for b.Loop() {
						if _, err := traverse.NewEngine(context.Background(), reader); err != nil {
							b.Fatal(err)
						}
					}
				})
				engine, err := traverse.NewEngine(context.Background(), reader)
				if err != nil {
					b.Fatal(err)
				}
				request := graphquery.QueryRequest{
					Starts: []string{"interface.Run"}, Direction: querypolicy.DirectionForward,
					Policy: querypolicy.Policy{Budget: querypolicy.Budget{MaxDepth: 1, MaxPaths: 1, MaxFanout: 64, MaxStates: 128}, Profile: basetypes.FlowCall},
				}
				b.Run("cold_dispatch_query", func(b *testing.B) {
					b.ReportAllocs()
					for b.Loop() {
						cold, buildErr := traverse.NewEngine(context.Background(), reader)
						if buildErr != nil {
							b.Fatal(buildErr)
						}
						if _, queryErr := cold.QueryContext(context.Background(), request); queryErr != nil {
							b.Fatal(queryErr)
						}
					}
				})
				if _, err := engine.QueryContext(context.Background(), request); err != nil {
					b.Fatal(err)
				}
				b.Run("cached_query", func(b *testing.B) {
					b.ReportAllocs()
					for b.Loop() {
						if _, err := engine.QueryContext(context.Background(), request); err != nil {
							b.Fatal(err)
						}
					}
				})
			})
		}
	}
}
func graphBenchmarkSizes() []int {
	raw := strings.TrimSpace(os.Getenv("MGC_GRAPH_BENCH_SIZES"))
	if raw == "" {
		return []int{10_000, 100_000}
	}
	var sizes []int
	for _, value := range strings.Split(raw, ",") {
		size, err := strconv.Atoi(strings.TrimSpace(value))
		if err == nil && size >= 4 {
			sizes = append(sizes, size)
		}
	}
	if len(sizes) == 0 {
		return []int{10_000}
	}
	return sizes
}
func benchmarkDispatchStore(b *testing.B, backend string, size int) (graph_store.ContextReader, func()) {
	b.Helper()
	ctx := context.Background()
	nodes, edges := benchmarkDispatchFacts(size)
	if backend == "memory" {
		store := graph_memory.New()
		if err := store.AddBatchContext(ctx, nodes, edges); err != nil {
			b.Fatal(err)
		}
		return store, func() {}
	}
	store, err := graph_sqlite.Open(filepath.Join(b.TempDir(), "graph.sqlite"))
	if err != nil {
		b.Fatal(err)
	}
	if err := store.AddBatchContext(ctx, nodes, edges); err != nil {
		_ = store.Close()
		b.Fatal(err)
	}
	scopeID, err := scope.BuildScopeID("benchmark", "repo", ".")
	if err != nil {
		_ = store.Close()
		b.Fatal(err)
	}
	if err := store.SetRepoIndexStateContext(ctx, graph_store.RepoIndexState{
		ScopeID: scopeID, WorkspaceID: "benchmark", RepoPrefix: "repo", ProjectID: ".",
		AnalysisContractSnapshot: analysiscontract.ContractSnapshot(),
	}); err != nil {
		_ = store.Close()
		b.Fatal(err)
	}
	return store, func() { _ = store.Close() }
}
func benchmarkDispatchFacts(size int) ([]*basetypes.Node, []*basetypes.Edge) {
	implementations := max(1, (size-2)/20)
	nodes := make([]*basetypes.Node, 0, size)
	edges := make([]*basetypes.Edge, 0, implementations*2+1)
	nodes = append(nodes,
		&basetypes.Node{ID: "interface", Kind: basetypes.KindType, Name: "Runner"},
		&basetypes.Node{ID: "interface.Run", Kind: basetypes.KindMethod, Name: "Run", TypeName: "Runner"},
	)
	edges = append(edges, &basetypes.Edge{From: "interface.Run", To: "interface", Kind: basetypes.EdgeMemberOf})
	for index := 0; index < implementations; index++ {
		typeID := fmt.Sprintf("impl.%d", index)
		methodID := typeID + ".Run"
		nodes = append(nodes,
			&basetypes.Node{ID: typeID, Kind: basetypes.KindType, Name: typeID},
			&basetypes.Node{ID: methodID, Kind: basetypes.KindMethod, Name: "Run", TypeName: typeID},
		)
		edges = append(edges,
			&basetypes.Edge{From: typeID, To: "interface", Kind: basetypes.EdgeImplements},
			&basetypes.Edge{From: methodID, To: typeID, Kind: basetypes.EdgeMemberOf},
		)
	}
	for index := len(nodes); index < size; index++ {
		nodes = append(nodes, &basetypes.Node{ID: fmt.Sprintf("function.%d", index), Kind: basetypes.KindFunction, Name: "Work"})
	}
	return nodes, edges
}
