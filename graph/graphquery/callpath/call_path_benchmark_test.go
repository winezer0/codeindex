package callpath

import (
	"context"
	"strconv"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graphquery/traverse"
	"github.com/winezer0/parser/basetypes"
)

func BenchmarkBidirectionalTracer(b *testing.B) {
	graph := benchmarkCallPathGraph()
	tracer := NewTracer(traverse.NewGraphView(graph))
	var result CallPathResult
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		var err error
		result, err = tracer.Trace(context.Background(), "node-0", "node-255", CallPathPolicy{Budget: Budget{MaxDepth: 256, MaxPaths: 1, MaxEdges: 1000}})
		if err != nil || len(result.Paths) != 1 {
			b.Fatalf("Trace() = %+v, %v", result, err)
		}
	}
	b.ReportMetric(float64(result.Stats.VisitedStates), "scanned_nodes/op")
	b.ReportMetric(float64(result.Stats.TraversedEdges), "scanned_edges/op")
}
func BenchmarkUnidirectionalCallPath(b *testing.B) {
	graph := benchmarkCallPathGraph()
	view := traverse.NewGraphView(graph)
	var scannedNodes, scannedEdges int
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		var found bool
		scannedNodes, scannedEdges, found = benchmarkUnidirectional(view, "node-0", "node-255", 256, 1000)
		if !found {
			b.Fatal("unidirectional traversal did not find target")
		}
	}
	b.ReportMetric(float64(scannedNodes), "scanned_nodes/op")
	b.ReportMetric(float64(scannedEdges), "scanned_edges/op")
}
func BenchmarkCallPathShapes(b *testing.B) {
	scenarios := []struct {
		name   string
		build  func() *graph_memory.Graph
		source string
		target string
		depth  int
	}{
		{name: "high_fanout_reachable", build: benchmarkHighFanoutGraph, source: "source", target: "target", depth: 2},
		{name: "high_fanout_unreachable", build: benchmarkHighFanoutUnreachableGraph, source: "source", target: "target", depth: 2},
		{name: "unbalanced_frontiers", build: benchmarkUnbalancedGraph, source: "source", target: "target", depth: 2},
	}
	for _, scenario := range scenarios {
		scenario := scenario
		b.Run(scenario.name+"/bidirectional", func(b *testing.B) {
			graph := scenario.build()
			tracer := NewTracer(traverse.NewGraphView(graph))
			var result CallPathResult
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				result, _ = tracer.Trace(context.Background(), scenario.source, scenario.target, CallPathPolicy{Budget: Budget{MaxDepth: scenario.depth, MaxPaths: 1, MaxEdges: 10000}})
			}
			b.ReportMetric(float64(result.Stats.VisitedStates), "scanned_nodes/op")
			b.ReportMetric(float64(result.Stats.TraversedEdges), "scanned_edges/op")
		})
		b.Run(scenario.name+"/unidirectional", func(b *testing.B) {
			view := traverse.NewGraphView(scenario.build())
			var scannedNodes, scannedEdges int
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				scannedNodes, scannedEdges, _ = benchmarkUnidirectional(view, scenario.source, scenario.target, scenario.depth, 10000)
			}
			b.ReportMetric(float64(scannedNodes), "scanned_nodes/op")
			b.ReportMetric(float64(scannedEdges), "scanned_edges/op")
		})
	}
}
func BenchmarkCandidateCallPath(b *testing.B) {
	graph, unresolved := benchmarkCandidateCallPathGraph()
	tracer := NewTracer(traverse.NewGraphView(graph))
	policy := CallPathPolicy{Budget: Budget{MaxDepth: 4, MaxPaths: 4, MaxEdges: 100, MaxStates: 100, MaxCandidates: 8}, Confidence: ConfidenceFilter{States: []ResolutionState{StateResolved, StateCandidate}}}
	var result CallPathResult
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		var err error
		result, err = tracer.Trace(context.Background(), "source", "sink", policy)
		if err != nil || len(result.PotentialPaths) == 0 {
			b.Fatalf("Trace(%s) = %+v, %v", unresolved, result, err)
		}
	}
	b.ReportMetric(float64(result.Stats.VisitedStates), "states/op")
	b.ReportMetric(float64(result.Stats.TraversedEdges), "edges/op")
	b.ReportMetric(float64(result.Stats.CandidateBranches), "candidates/op")
}
func TestCallPathScanBaselines(t *testing.T) {
	tests := []struct {
		name      string
		build     func() *graph_memory.Graph
		source    string
		target    string
		maxDepth  int
		wantPaths int
		wantNodes int
		wantEdges int
	}{
		{name: "chain", build: benchmarkCallPathGraph, source: "node-0", target: "node-255", maxDepth: 256, wantPaths: 1, wantNodes: 256, wantEdges: 255},
		{name: "high fanout reachable", build: benchmarkHighFanoutGraph, source: "source", target: "target", maxDepth: 2, wantPaths: 1, wantNodes: 258, wantEdges: 257},
		{name: "high fanout unreachable", build: benchmarkHighFanoutUnreachableGraph, source: "source", target: "target", maxDepth: 2, wantPaths: 0, wantNodes: 258, wantEdges: 256},
		{name: "unbalanced frontiers", build: benchmarkUnbalancedGraph, source: "source", target: "target", maxDepth: 2, wantPaths: 1, wantNodes: 3, wantEdges: 2},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			result, err := NewTracer(traverse.NewGraphView(test.build())).Trace(context.Background(), test.source, test.target, CallPathPolicy{Budget: Budget{MaxDepth: test.maxDepth, MaxPaths: 1, MaxEdges: 10000}})
			if err != nil {
				t.Fatalf("Trace: %v", err)
			}
			if len(result.Paths) != test.wantPaths || result.Stats.VisitedStates != test.wantNodes || result.Stats.TraversedEdges != test.wantEdges {
				t.Fatalf("result = %+v, want paths=%d nodes=%d edges=%d", result, test.wantPaths, test.wantNodes, test.wantEdges)
			}
		})
	}
}
func TestCandidateCallPathBaseline(t *testing.T) {
	graph, _ := benchmarkCandidateCallPathGraph()
	result, err := NewTracer(traverse.NewGraphView(graph)).Trace(context.Background(), "source", "sink", CallPathPolicy{Budget: Budget{MaxDepth: 4, MaxPaths: 4, MaxEdges: 100, MaxStates: 100, MaxCandidates: 8}, IncludeDynamicCandidates: true,
		Confidence: ConfidenceFilter{States: []ResolutionState{StateResolved, StateCandidate}},
	})
	if err != nil {
		t.Fatalf("Trace: %v", err)
	}
	confirmed := 0
	for _, path := range result.Paths {
		if path.State == StateResolved {
			confirmed++
		}
	}
	if confirmed != 0 || len(result.PotentialPaths) != 1 {
		t.Fatalf("confirmed=%d potential=%d, want 0/1", confirmed, len(result.PotentialPaths))
	}
	if result.Stats.CandidateBranches != 1 || result.Stats.VisitedStates != 3 || result.Stats.TraversedEdges != 3 {
		t.Fatalf("stats = %+v, want one candidate branch, three states, and three traversed edges", result.Stats)
	}
}
func benchmarkCandidateCallPathGraph() (*graph_memory.Graph, string) {
	graph := graph_memory.New()
	unresolved := (basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "candidate", ScopeID: "source"}).ToNodeID()
	graph.AddBatchContext(context.Background(), []*basetypes.Node{
		{ID: "source", Kind: basetypes.KindFunction},
		{ID: "candidate", Kind: basetypes.KindFunction},
		{ID: "sink", Kind: basetypes.KindFunction},
	}, []*basetypes.Edge{
		{
			From: "source", To: unresolved, Kind: basetypes.EdgeCalls, Origin: basetypes.OriginTextMatched,
			Meta: map[string]any{basetypes.MetaCandidateEvidence: []basetypes.CandidateEvidence{{CandidateID: "candidate", MatchType: "import_path", Reason: "baseline"}}},
		},
		{From: "candidate", To: "sink", Kind: basetypes.EdgeCalls, Origin: basetypes.OriginASTResolved},
	})
	return graph, unresolved
}
func benchmarkHighFanoutGraph() *graph_memory.Graph {
	graph := graph_memory.New()
	graph.AddBatchContext(context.Background(), []*basetypes.Node{{ID: "source"}, {ID: "target"}}, nil)
	for i := 0; i < 256; i++ {
		branch := "branch-" + strconv.Itoa(i)
		graph.AddNodeContext(context.Background(), &basetypes.Node{ID: branch, Kind: basetypes.KindFunction})
		graph.AddEdgeContext(context.Background(), &basetypes.Edge{From: "source", To: branch, Kind: basetypes.EdgeCalls})
	}
	graph.AddEdgeContext(context.Background(), &basetypes.Edge{From: "branch-0", To: "target", Kind: basetypes.EdgeCalls})
	return graph
}
func benchmarkHighFanoutUnreachableGraph() *graph_memory.Graph {
	graph := benchmarkHighFanoutGraph()
	graph.RemoveEdgeContext(context.Background(), "branch-0", "target", basetypes.EdgeCalls)
	return graph
}
func benchmarkUnbalancedGraph() *graph_memory.Graph {
	graph := graph_memory.New()
	graph.AddBatchContext(context.Background(), []*basetypes.Node{{ID: "source"}, {ID: "middle"}, {ID: "target"}}, []*basetypes.Edge{
		{From: "source", To: "middle", Kind: basetypes.EdgeCalls},
		{From: "middle", To: "target", Kind: basetypes.EdgeCalls},
	})
	for i := 0; i < 256; i++ {
		id := "noise-" + strconv.Itoa(i)
		graph.AddNodeContext(context.Background(), &basetypes.Node{ID: id, Kind: basetypes.KindFunction})
		graph.AddEdgeContext(context.Background(), &basetypes.Edge{From: id, To: "target", Kind: basetypes.EdgeCalls})
	}
	return graph
}
func benchmarkCallPathGraph() *graph_memory.Graph {
	graph := graph_memory.New()
	for i := 0; i < 256; i++ {
		id := "node-" + strconv.Itoa(i)
		graph.AddNodeContext(context.Background(), &basetypes.Node{ID: id, Kind: basetypes.KindFunction})
		if i > 0 {
			graph.AddEdgeContext(context.Background(), &basetypes.Edge{From: "node-" + strconv.Itoa(i-1), To: id, Kind: basetypes.EdgeCalls})
		}
	}
	return graph
}
func benchmarkUnidirectional(view *traverse.GraphView, sourceID, targetID string, maxDepth, scanBudget int) (int, int, bool) {
	type state struct {
		id    string
		depth int
	}
	queue := []state{{id: sourceID}}
	visited := map[string]struct{}{sourceID: {}}
	scannedEdges := 0
	for head := 0; head < len(queue); head++ {
		current := queue[head]
		if current.depth >= maxDepth {
			continue
		}
		edges, _ := view.OutgoingEvidenceContext(context.Background(), current.id, Policy{})
		for _, edge := range edges {
			if scannedEdges >= scanBudget {
				return len(visited), scannedEdges, false
			}
			scannedEdges++
			if edge == nil || edge.Kind != basetypes.EdgeCalls {
				continue
			}
			if edge.To == targetID {
				return len(visited) + 1, scannedEdges, true
			}
			if _, ok := visited[edge.To]; ok {
				continue
			}
			visited[edge.To] = struct{}{}
			queue = append(queue, state{id: edge.To, depth: current.depth + 1})
		}
	}
	return len(visited), scannedEdges, false
}
