package queryserv_test

import (
	"os"
	"strconv"
	"testing"

	querypolicy "github.com/winezer0/codeindex/graph/graphquery/policy"
	"github.com/winezer0/codeindex/graph/graphquery/traverse"
	"github.com/winezer0/parser/basetypes"
)

// BenchmarkRecursiveSourceQuery compares identical graph work before and after the default limit.
func BenchmarkRecursiveSourceQuery(b *testing.B) {
	depth := 1024
	if value := os.Getenv("CODEINDEX_RECURSION_BENCH_DEPTH"); value != "" {
		parsed, err := strconv.Atoi(value)
		if err != nil || parsed < 1 {
			b.Fatal("CODEINDEX_RECURSION_BENCH_DEPTH must be a positive integer")
		}
		depth = parsed
	}
	store, ids := recursiveFixture(b, false)
	for _, entry := range []string{"DirectEntry", "MutualEntry", "PlainEntry"} {
		b.Run(entry, func(b *testing.B) {
			engine, err := traverse.NewEngine(b.Context(), store)
			if err != nil {
				b.Fatal(err)
			}
			request := traverse.QueryRequest{Starts: []string{ids[entry]}, Targets: []string{ids["Sink"]}, Policy: traverse.Policy{
				Profile: basetypes.FlowCall, ReturnMode: querypolicy.ReturnTopPaths,
				Budget: traverse.Budget{MaxDepth: depth, MaxPaths: 2000, MaxStates: 10000, MaxEdges: 10000}}}
			if _, err := engine.QueryContext(b.Context(), request); err != nil {
				b.Fatal(err)
			}
			b.ReportAllocs()
			b.ResetTimer()
			for index := 0; index < b.N; index++ {
				result, err := engine.QueryContext(b.Context(), request)
				if err != nil {
					b.Fatal(err)
				}
				b.ReportMetric(float64(len(result.Paths)), "paths/query")
				b.ReportMetric(float64(result.Stats.TraversedEdges), "edges/query")
			}
		})
	}
}
