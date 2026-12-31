package passes

import (
	"context"
	"strconv"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/resolver/callfilter"
	"github.com/winezer0/parser/basetypes"
)

func BenchmarkSynthesizeExternalCallsFilter(b *testing.B) {
	ctx := context.Background()
	filter, err := callfilter.LoadEmbedded()
	if err != nil {
		b.Fatal(err)
	}
	empty := callfilter.NewFilter(nil)
	for _, test := range []struct {
		name   string
		filter *callfilter.Filter
	}{
		{name: "filtering_enabled", filter: filter},
		{name: "filtering_disabled", filter: empty},
	} {
		test := test
		b.Run(test.name, func(b *testing.B) {
			b.ReportAllocs()
			filtered := 0
			remaining := 0
			for i := 0; i < b.N; i++ {
				g := benchmarkCallGraph(b)
				b.StartTimer()
				_, stats, err := SynthesizeExternalCallsWithFilter(ctx, g, test.filter)
				b.StopTimer()
				if err != nil {
					b.Fatal(err)
				}
				filtered += stats.FilteredCallsTotal
				count, err := g.EdgeCountContext(ctx)
				if err != nil {
					b.Fatal(err)
				}
				remaining += count
			}
			b.ReportMetric(float64(filtered)/float64(b.N), "filtered_calls/iter")
			b.ReportMetric(float64(remaining)/float64(b.N), "remaining_edges/iter")
		})
	}
}
func benchmarkCallGraph(b *testing.B) *graph_memory.Graph {
	b.Helper()
	ctx := context.Background()
	g := graph_memory.New()
	for i := 0; i < 100; i++ {
		caller := "caller-" + strconv.Itoa(i)
		if err := g.AddNodeContext(ctx, &basetypes.Node{ID: caller, Kind: basetypes.KindFunction, Name: caller, Language: basetypes.LanguageGo}); err != nil {
			b.Fatal(err)
		}
		packageName := "fmt"
		symbol := "Printf"
		if i%2 == 1 {
			packageName = "os"
			symbol = "Open"
		}
		target := basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: symbol, PkgName: packageName, Language: basetypes.LanguageGo, IsResolved: true}.InitToNodeID()
		if err := g.AddEdgeContext(ctx, &basetypes.Edge{
			From: caller, To: target, Kind: basetypes.EdgeCalls, TargetModuleClass: basetypes.ModuleStandardLibrary, ResolutionState: basetypes.ResolutionExternal,
			SourceFile: "bench.go", Line: i + 1,
		}); err != nil {
			b.Fatal(err)
		}
	}
	return g
}
