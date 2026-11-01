package traverse

import (
	"context"
	"fmt"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_memory"
	querypolicy "github.com/winezer0/codeindex/graph/graphquery/policy"
	"github.com/winezer0/parser/basetypes"
)

// BenchmarkQueryRelationSelectors compares exact-kind filtering with family expansion.
func BenchmarkQueryRelationSelectors(b *testing.B) {
	graph := benchmarkQueryGraph()
	engine := newEngine(graph)
	benchmarks := []struct {
		name   string
		policy Policy
	}{
		{
			name:   "exact_kind",
			policy: Policy{Budget: Budget{MaxDepth: 10, MaxPaths: 100, MaxFanout: 8, MaxStates: 10000}, AllowedKinds: []basetypes.EdgeKind{basetypes.EdgeCalls}},
		},
		{
			name:   "relation_family",
			policy: Policy{Budget: Budget{MaxDepth: 10, MaxPaths: 100, MaxFanout: 8, MaxStates: 10000}, AllowedFamilies: []basetypes.RelationFamily{basetypes.RelationExecution}},
		},
	}
	for _, benchmark := range benchmarks {
		b.Run(benchmark.name, func(b *testing.B) {
			b.ReportAllocs()
			ctx := context.Background()
			for i := 0; i < b.N; i++ {
				result, err := engine.QueryContext(ctx, QueryRequest{
					Starts: []string{"node-0"}, Direction: querypolicy.DirectionForward, Policy: benchmark.policy,
				})
				if err != nil {
					b.Fatal(err)
				}
				if len(result.Paths) == 0 {
					b.Fatal("query returned no path")
				}
			}
		})
	}
}

func BenchmarkQueryRelationsBatchedFrontiers(b *testing.B) {
	engine := newEngine(benchmarkQueryGraph())
	request := RelationQueryRequest{NodeID: "node-0", Profile: basetypes.FlowCall, Budget: Budget{MaxDepth: 10, MaxEdges: 10000}}
	b.ReportAllocs()
	for b.Loop() {
		result, err := engine.QueryRelations(context.Background(), request)
		if err != nil || len(result.Edges) == 0 {
			b.Fatalf("QueryRelations result=%+v err=%v", result, err)
		}
	}
}

func BenchmarkCandidateFrontierProjection(b *testing.B) {
	graph := graph_memory.New()
	starts := make([]string, 0, 256)
	for index := range 256 {
		start := fmt.Sprintf("caller-%d", index)
		candidate := (basetypes.ToNode{NodeKind: basetypes.KindMethod, Name: fmt.Sprintf("Run%d", index), IsResolved: true}).ToNodeID()
		unresolved := (basetypes.ToNode{NodeKind: basetypes.KindMethod, Name: "Run", Method: "Run", StartLine: index + 1, IsResolved: false}).ToNodeID()
		graph.AddNodeContext(context.Background(), &basetypes.Node{ID: start, Kind: basetypes.KindFunction})
		graph.AddNodeContext(context.Background(), &basetypes.Node{ID: candidate, Kind: basetypes.KindMethod})
		graph.AddEdgeContext(context.Background(), &basetypes.Edge{From: start, To: unresolved, Kind: basetypes.EdgeCalls, Meta: map[string]any{basetypes.MetaCandidateEvidence: []basetypes.CandidateEvidence{{CandidateID: candidate, Supports: []basetypes.CandidateSupport{{MatchType: basetypes.CandidateMatchName, Reason: "benchmark candidate"}}}}}})
		starts = append(starts, start)
	}
	view := newContextGraphView(graph)
	policy := Policy{AllowedKinds: []basetypes.EdgeKind{basetypes.EdgeCalls}, IncludeDynamicCandidates: true, Confidence: ConfidenceFilter{States: []ResolutionState{querypolicy.StatePotential}}}
	b.ReportAllocs()
	for b.Loop() {
		result, err := view.OutgoingContextBatch(context.Background(), starts, policy)
		if err != nil || len(result) != len(starts) {
			b.Fatalf("candidate frontier size=%d err=%v", len(result), err)
		}
	}
}
func benchmarkQueryGraph() *graph_memory.Graph {
	graph := graph_memory.New()
	for layer := 0; layer < 10; layer++ {
		for branch := 0; branch < 4; branch++ {
			id := fmt.Sprintf("node-%d-%d", layer, branch)
			if layer == 0 && branch == 0 {
				id = "node-0"
			}
			graph.AddNodeContext(context.Background(), &basetypes.Node{ID: id, Kind: basetypes.KindFunction, Name: id})
		}
	}
	for layer := 0; layer < 9; layer++ {
		for branch := 0; branch < 4; branch++ {
			from := fmt.Sprintf("node-%d-%d", layer, branch)
			if layer == 0 && branch == 0 {
				from = "node-0"
			}
			for next := 0; next < 4; next++ {
				to := fmt.Sprintf("node-%d-%d", layer+1, next)
				graph.AddEdgeContext(context.Background(), &basetypes.Edge{From: from, To: to, Kind: basetypes.EdgeCalls, Origin: basetypes.OriginASTResolved})
			}
		}
	}
	return graph
}
