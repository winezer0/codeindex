package callpath

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graphquery/traverse"
	"github.com/winezer0/parser/basetypes"
)

func TestTracerFindsMultipleShortestPaths(t *testing.T) {
	graph := graph_memory.New()
	graph.AddBatchContext(context.Background(), []*basetypes.Node{
		callPathNode("source"), callPathNode("left"), callPathNode("right"), callPathNode("target"),
	}, []*basetypes.Edge{
		callPathEdge("source", "left"), callPathEdge("left", "target"),
		callPathEdge("source", "right"), callPathEdge("right", "target"),
	})
	result, err := NewTracer(traverse.NewGraphView(graph)).Trace(context.Background(), "source", "target", CallPathPolicy{Budget: Budget{MaxDepth: 4, MaxPaths: 4, MaxEdges: 100}})
	if err != nil {
		t.Fatalf("Trace: %v", err)
	}
	if result.Truncated || result.LowerBound == nil || *result.LowerBound != 2 || len(result.Paths) != 2 {
		t.Fatalf("result = %+v, want two complete shortest paths", result)
	}
	if got := result.Paths[0].Nodes; len(got) != 3 || got[0] != "source" || got[2] != "target" {
		t.Fatalf("first path = %v", got)
	}
}

func TestTracerHonorsCancellation(t *testing.T) {
	graph := graph_memory.New()
	graph.AddNodeContext(context.Background(), &basetypes.Node{ID: "source", Kind: basetypes.KindFunction})
	graph.AddNodeContext(context.Background(), &basetypes.Node{ID: "target", Kind: basetypes.KindFunction})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := NewTracer(traverse.NewGraphView(graph)).Trace(ctx, "source", "target", CallPathPolicy{})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("Trace() error = %v, want context.Canceled", err)
	}
}
func TestTracerReportsBoundaryGaps(t *testing.T) {
	graph := graph_memory.New()
	graph.AddNodeContext(context.Background(), callPathNode("source"))
	graph.AddEdgeContext(context.Background(), callPathEdge("source", "external"))
	result, err := NewTracer(traverse.NewGraphView(graph)).Trace(context.Background(), "source", "missing", CallPathPolicy{Budget: Budget{MaxDepth: 2, MaxPaths: 2, MaxEdges: 10}})
	if err != nil {
		t.Fatalf("Trace: %v", err)
	}
	if len(result.Gaps) != 1 || result.Gaps[0].Code != "target_not_found" {
		t.Fatalf("target gaps = %+v", result.Gaps)
	}
	result, err = NewTracer(traverse.NewGraphView(graph)).Trace(context.Background(), "source", "source", CallPathPolicy{})
	if err != nil || len(result.Paths) != 1 || len(result.Paths[0].Nodes) != 1 {
		t.Fatalf("self path = %+v, err=%v", result, err)
	}
}

func TestTracerFiltersByRelationLayer(t *testing.T) {
	graph := graph_memory.New()
	graph.AddBatchContext(context.Background(), []*basetypes.Node{
		callPathNode("source"), callPathNode("contract"), callPathNode("call"),
	}, []*basetypes.Edge{
		{From: "source", To: "contract", Kind: basetypes.EdgeProvides},
		{From: "source", To: "call", Kind: basetypes.EdgeCalls},
	})
	policy := CallPathPolicy{Budget: Budget{MaxDepth: 2, MaxPaths: 1, MaxEdges: 10}, AllowedKinds: []basetypes.EdgeKind{basetypes.EdgeProvides, basetypes.EdgeCalls},
		AllowedLayers: []basetypes.RelationLayer{basetypes.RelationLayerContract},
	}
	result := mustTraceCallPath(t, graph, "source", "contract", policy)
	if len(result.Paths) != 1 || result.Paths[0].Edges[0].Kind != basetypes.EdgeProvides {
		t.Fatalf("contract-layer path = %+v, want provides path", result.Paths)
	}
	result = mustTraceCallPath(t, graph, "source", "call", policy)
	if len(result.Paths) != 0 {
		t.Fatalf("fact-layer path = %+v, want no path", result.Paths)
	}
}
func TestTracerPreservesUnresolvedCandidateAsPotentialPath(t *testing.T) {
	graph := graph_memory.New()
	unknownID := (basetypes.ToNode{
		NodeKind: basetypes.KindFunction,
		Name:     "Ping",
		ScopeID:  "source",
	}).ToNodeID()
	graph.AddBatchContext(context.Background(), []*basetypes.Node{
		callPathNode("source"), callPathNode("target"),
	}, []*basetypes.Edge{{
		From: "source", To: unknownID, Kind: basetypes.EdgeCalls,
		Origin: basetypes.OriginASTInferred,
		Meta: map[string]any{
			basetypes.MetaResolverReason: basetypes.ResolverReasonCrossFileOrDynamic,
			basetypes.MetaCandidateEvidence: []basetypes.CandidateEvidence{{
				CandidateID: "target", MatchType: "import_path",
				Reason: "import binding identifies one possible target",
			}},
		},
	}})
	result := mustTraceCallPath(t, graph, "source", "target", CallPathPolicy{Budget: Budget{MaxDepth: 2, MaxPaths: 2, MaxEdges: 10}})
	if len(result.Paths) != 0 {
		t.Fatalf("result = %+v, unresolved target must not become a confirmed path", result)
	}
	gap := findCallPathGap(result, "dynamic_dispatch_boundary")
	if gap == nil || gap.DispatchReason != "unresolved_symbol" || len(gap.CandidateNodeIDs) != 1 || gap.CandidateNodeIDs[0] != "target" {
		t.Fatalf("result = %+v, want structured unresolved candidate evidence", result)
	}
	if len(gap.CandidateEvidence) != 1 || gap.BoundaryEdge == nil {
		t.Fatalf("gap = %+v, want candidate evidence and boundary edge", gap)
	}
	if len(result.PotentialPaths) != 1 {
		t.Fatalf("potential paths = %+v, want one unresolved boundary", result.PotentialPaths)
	}
	potential := result.PotentialPaths[0]
	if potential.Status != "unresolved" || len(potential.PrefixNodes) != 1 || potential.PrefixNodes[0] != "source" || potential.BoundaryEdge.To != unknownID {
		t.Fatalf("potential path = %+v, want source prefix and unresolved boundary", potential)
	}
}
func TestCandidateEvidenceFromEdgeDecodesPersistedMetadata(t *testing.T) {
	edge := &basetypes.Edge{Meta: map[string]any{
		basetypes.MetaCandidateEvidence: []any{map[string]any{
			"candidate_id": "target",
			"match_type":   "import_path",
			"reason":       "decoded from JSON",
		}},
		basetypes.MetaCandidateIDs: []any{"target"},
	}}
	evidence := traverse.CandidateEvidenceFromEdge(edge)
	if len(evidence) != 1 || evidence[0].CandidateID != "target" {
		t.Fatalf("evidence = %+v, want decoded candidate", evidence)
	}
	ids := traverse.CandidateNodeIDsFromEdge(edge)
	if len(ids) != 1 || ids[0] != "target" {
		t.Fatalf("candidate IDs = %v, want target", ids)
	}
	explicitIDs := traverse.ExplicitCandidateNodeIDsFromEdge(edge)
	if len(explicitIDs) != 1 || explicitIDs[0] != "target" {
		t.Fatalf("explicit candidate IDs = %v, want target", explicitIDs)
	}
	if got := traverse.ExplicitCandidateNodeIDsFromEdge(&basetypes.Edge{To: "unresolved-endpoint"}); len(got) != 0 {
		t.Fatalf("explicit candidate IDs = %v, want no endpoint fallback", got)
	}
}
func TestRelationContextExposesUnresolvedCandidates(t *testing.T) {
	unresolvedID := (basetypes.ToNode{
		NodeKind: basetypes.KindModule, PkgName: "example.com/missing", Language: basetypes.LanguageGo,
	}).ToNodeID()
	edge := &basetypes.Edge{
		From: "import", To: unresolvedID, Kind: basetypes.EdgeDependsOnModule,
		Meta: map[string]any{basetypes.MetaCandidateIDs: []string{"module-a", "module-b"}},
	}
	context := relationContext(edge)
	if context.ResolutionState != StateUnresolved || !context.IsUnresolved {
		t.Fatalf("relation context = %+v, want unresolved relation with candidates", context)
	}
	if len(context.CandidateNodeIDs) != 2 {
		t.Fatalf("candidate IDs = %v, want two explicit candidates", context.CandidateNodeIDs)
	}
}
func TestTracerProjectsDispatchAndPreservesEvidence(t *testing.T) {
	graph := graph_memory.New()
	for _, node := range []*basetypes.Node{
		{ID: "caller", Kind: basetypes.KindFunction},
		{ID: "iface-type", Kind: basetypes.KindType, Name: "Runner"},
		{ID: "impl-type", Kind: basetypes.KindType, Name: "ConcreteRunner"},
		{ID: "iface-method", Kind: basetypes.KindMethod, Name: "Run", TypeName: "Runner"},
		{ID: "impl-method", Kind: basetypes.KindMethod, Name: "Run", TypeName: "ConcreteRunner"},
	} {
		graph.AddNodeContext(context.Background(), node)
	}
	graph.AddEdgeContext(context.Background(), &basetypes.Edge{From: "caller", To: "iface-method", Kind: basetypes.EdgeCalls, Origin: basetypes.OriginLSPResolved, Meta: map[string]any{basetypes.MetaSemanticSource: "java-lsp", basetypes.MetaResolverReason: "semantic_confirmed"}})
	graph.AddEdgeContext(context.Background(), &basetypes.Edge{From: "impl-type", To: "iface-type", Kind: basetypes.EdgeImplements})
	graph.AddEdgeContext(context.Background(), &basetypes.Edge{From: "impl-method", To: "impl-type", Kind: basetypes.EdgeMemberOf})
	graph.AddEdgeContext(context.Background(), &basetypes.Edge{From: "iface-method", To: "iface-type", Kind: basetypes.EdgeMemberOf})
	dispatch, err := traverse.NewMethodDispatchProjector(context.Background(), graph)
	if err != nil {
		t.Fatalf("traverse.NewMethodDispatchProjector: %v", err)
	}
	result, err := NewTracer(traverse.NewGraphView(graph, dispatch)).Trace(context.Background(), "caller", "impl-method", CallPathPolicy{Budget: Budget{MaxDepth: 3, MaxPaths: 4, MaxEdges: 20}, IncludeMethodDispatch: true, AllowedKinds: []basetypes.EdgeKind{basetypes.EdgeCalls, basetypes.EdgeMethodDispatchTo}})
	if err != nil {
		t.Fatalf("Trace: %v", err)
	}
	if len(result.Paths) != 1 || len(result.Paths[0].Edges) != 2 || result.Paths[0].Edges[1].Kind != basetypes.EdgeMethodDispatchTo {
		t.Fatalf("result = %+v, want call plus projected dispatch path", result)
	}
	if len(result.Paths[0].RelationContexts) != 2 || result.Paths[0].RelationContexts[0].SemanticSource != "java-lsp" || result.Paths[0].RelationContexts[0].ResolverReason != "semantic_confirmed" {
		t.Fatalf("relation contexts = %+v, want semantic provenance", result.Paths[0].RelationContexts)
	}
}
func TestTracerReportsTierAndCandidateEvidence(t *testing.T) {
	graph := graph_memory.New()
	graph.AddBatchContext(context.Background(), []*basetypes.Node{callPathNode("source"), callPathNode("target")}, []*basetypes.Edge{
		{From: "source", To: "target", Kind: basetypes.EdgeReferences, Origin: basetypes.OriginTextMatched},
	})
	result, err := NewTracer(traverse.NewGraphView(graph)).Trace(context.Background(), "source", "target", CallPathPolicy{Budget: Budget{MaxDepth: 2, MaxPaths: 2, MaxEdges: 10}, Confidence: ConfidenceFilter{Origins: []string{basetypes.OriginLSPResolved}}, IncludeEvidenceEdges: true})
	if err != nil {
		t.Fatalf("Trace: %v", err)
	}
	if len(result.Gaps) == 0 || result.Gaps[0].Code != "low_confidence_filtered" || len(result.Gaps[0].EvidenceEdges) != 1 {
		t.Fatalf("result = %+v, want low-confidence evidence gap", result)
	}
}
func TestQueryContextPropagatesCandidateBranchWithoutPersistedRetarget(t *testing.T) {
	graph := graph_memory.New()
	ctx := context.Background()
	graph.AddBatchContext(ctx,
		[]*basetypes.Node{callPathNode("source"), callPathNode("candidate"), callPathNode("sink")},
		[]*basetypes.Edge{
			{From: "source", To: basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "Unknown", IsResolved: false}.ToNodeID(), Kind: basetypes.EdgeCalls, Origin: basetypes.OriginASTInferred,
				Meta: map[string]any{basetypes.MetaCandidateEvidence: []basetypes.CandidateEvidence{{CandidateID: "candidate", MatchType: "import_path", Reason: "test"}}}},
			{From: "candidate", To: "sink", Kind: basetypes.EdgeCalls, Origin: basetypes.OriginASTResolved},
		})
	engine, err := traverse.NewEngine(ctx, graph)
	if err != nil {
		t.Fatalf("traverse.NewEngine: %v", err)
	}
	result, err := engine.QueryContext(ctx, QueryRequest{
		Starts: []string{"source"}, Targets: []string{"sink"}, Direction: DirectionForward,
		Policy: Policy{Budget: Budget{MaxDepth: 4, MaxPaths: 4, MaxStates: 20}, AllowedKinds: []basetypes.EdgeKind{basetypes.EdgeCalls}, ReturnMode: ReturnTopPaths,
			IncludeDynamicCandidates: true,
			Confidence:               ConfidenceFilter{States: []ResolutionState{StateResolved, StateCandidate}}},
	})
	if err != nil {
		t.Fatalf("QueryContext: %v", err)
	}
	if len(result.Paths) != 1 {
		t.Fatalf("paths = %+v, want one candidate path", result.Paths)
	}
	path := result.Paths[0]
	if path.State != StateCandidate || len(path.Edges) != 2 || path.Edges[0].To != "candidate" {
		t.Fatalf("path = %+v, want potential candidate path", path)
	}
	if path.Edges[0].Meta[traverse.QueryCandidateBranchMeta] != true || resolutionStateOf(path.Edges[0]) != StateCandidate {
		t.Fatalf("candidate edge = %+v, want non-confirmed query branch", path.Edges[0])
	}
	stored, _ := graph.GetOutEdgesContext(ctx, "source")
	if len(stored) != 1 || stored[0].To == "candidate" {
		t.Fatalf("persisted edge was retargeted: %+v", stored)
	}
}
func TestTracerPropagatesCandidateBranch(t *testing.T) {
	ctx := context.Background()
	graph := graph_memory.New()
	unknown := basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "Unknown", IsResolved: false}.ToNodeID()
	graph.AddBatchContext(ctx,
		[]*basetypes.Node{callPathNode("source"), callPathNode("candidate"), callPathNode("middle"), callPathNode("sink")},
		[]*basetypes.Edge{
			{From: "source", To: unknown, Kind: basetypes.EdgeCalls, Origin: basetypes.OriginASTInferred,
				Meta: map[string]any{basetypes.MetaCandidateEvidence: []basetypes.CandidateEvidence{{CandidateID: "candidate", MatchType: "import_path", Reason: "test"}}}},
			{From: "candidate", To: "middle", Kind: basetypes.EdgeCalls, Origin: basetypes.OriginASTResolved},
			{From: "middle", To: "sink", Kind: basetypes.EdgeCalls, Origin: basetypes.OriginASTResolved},
		})
	result, err := NewTracer(traverse.NewGraphView(graph)).Trace(ctx, "source", "sink", CallPathPolicy{Budget: Budget{MaxDepth: 4, MaxPaths: 4, MaxEdges: 20, MaxCandidates: 1}, IncludeDynamicCandidates: true,
		Confidence: ConfidenceFilter{States: []ResolutionState{StateResolved, StateCandidate}},
	})
	if err != nil {
		t.Fatalf("Trace: %v", err)
	}
	if len(result.Paths) != 1 || result.Paths[0].State != StateCandidate || !reflect.DeepEqual(result.Paths[0].Nodes, []string{"source", "candidate", "middle", "sink"}) {
		t.Fatalf("paths = %+v, want one potential candidate path", result.Paths)
	}
	if got, want := result.Paths[0].Confidence, basetypes.OriginScore(basetypes.OriginASTInferred); got != want {
		t.Fatalf("path confidence = %v, want weakest candidate score %v", got, want)
	}
}
func TestTracerTraceToTargetsSharesTraversalAndKeepsBoundaries(t *testing.T) {
	ctx := context.Background()
	graph := graph_memory.New()
	unknown := basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "Unknown", IsResolved: false}.ToNodeID()
	graph.AddBatchContext(ctx,
		[]*basetypes.Node{
			callPathNode("source"), callPathNode("middle"), callPathNode("sink-a"), callPathNode("sink-b"), callPathNode("candidate"), callPathNode("sink-c"),
		}, []*basetypes.Edge{
			{From: "source", To: "middle", Kind: basetypes.EdgeCalls, Origin: basetypes.OriginASTResolved},
			{From: "middle", To: "sink-a", Kind: basetypes.EdgeCalls, Origin: basetypes.OriginASTResolved},
			{From: "middle", To: "sink-b", Kind: basetypes.EdgeCalls, Origin: basetypes.OriginASTResolved},
			{From: "source", To: unknown, Kind: basetypes.EdgeCalls, Origin: basetypes.OriginASTInferred,
				Meta: map[string]any{basetypes.MetaCandidateEvidence: []basetypes.CandidateEvidence{{CandidateID: "candidate", MatchType: "import_path", Reason: "test"}}}},
			{From: "candidate", To: "sink-c", Kind: basetypes.EdgeCalls, Origin: basetypes.OriginASTResolved},
		})
	tracer := NewTracer(traverse.NewGraphView(graph))
	result, err := tracer.TraceToTargets(ctx, "source", []string{"sink-a", "sink-b", "sink-c"}, CallPathPolicy{Budget: Budget{MaxDepth: 4, MaxPaths: 1, MaxEdges: 20, MaxCandidates: 1}, IncludeDynamicCandidates: true,
		Confidence: ConfidenceFilter{States: []ResolutionState{StateResolved, StateCandidate, StateUnresolved}},
	})
	if err != nil {
		t.Fatalf("TraceToTargets: %v", err)
	}
	if len(result.Paths["sink-a"]) != 1 || len(result.Paths["sink-b"]) != 1 || len(result.Paths["sink-c"]) != 1 {
		t.Fatalf("paths = %+v, want all three targets", result.Paths)
	}
	if result.Paths["sink-c"][0].State != StateCandidate {
		t.Fatalf("candidate path = %+v, want potential state", result.Paths["sink-c"][0])
	}
	if len(result.PotentialPaths) != 1 || result.PotentialPaths[0].BoundaryEdge == nil {
		t.Fatalf("potential paths = %+v, want one unresolved boundary", result.PotentialPaths)
	}
	if result.Stats.VisitedStates == 0 || result.Stats.TraversedEdges == 0 {
		t.Fatalf("stats = %+v, want one bounded traversal", result.Stats)
	}
}
func TestTracerCandidateBranchLimitPreservesBoundary(t *testing.T) {
	ctx := context.Background()
	graph := graph_memory.New()
	unknown := basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "Unknown", IsResolved: false}.ToNodeID()
	graph.AddBatchContext(ctx,
		[]*basetypes.Node{callPathNode("source"), callPathNode("candidate-a"), callPathNode("candidate-b"), callPathNode("sink")},
		[]*basetypes.Edge{
			{From: "source", To: unknown, Kind: basetypes.EdgeCalls, Origin: basetypes.OriginASTInferred,
				Meta: map[string]any{basetypes.MetaCandidateEvidence: []basetypes.CandidateEvidence{
					{CandidateID: "candidate-a", MatchType: "import_path", Reason: "first"},
					{CandidateID: "candidate-b", MatchType: "import_path", Reason: "second"},
				}}},
			{From: "candidate-b", To: "sink", Kind: basetypes.EdgeCalls, Origin: basetypes.OriginASTResolved},
		})
	result, err := NewTracer(traverse.NewGraphView(graph)).Trace(ctx, "source", "sink", CallPathPolicy{Budget: Budget{MaxDepth: 4, MaxPaths: 4, MaxEdges: 20, MaxCandidates: 1}, IncludeDynamicCandidates: true,
		Confidence: ConfidenceFilter{States: []ResolutionState{StateResolved, StateCandidate}},
	})
	if err != nil {
		t.Fatalf("Trace: %v", err)
	}
	if len(result.Paths) != 0 {
		t.Fatalf("paths = %+v, want candidate limit to retain boundary instead of selecting the second candidate", result.Paths)
	}
	gap := findCallPathGap(result, "dynamic_dispatch_boundary")
	if gap == nil || len(gap.CandidateNodeIDs) != 2 {
		t.Fatalf("result = %+v, want unresolved evidence for both candidates", result)
	}
	if budgetGap := findCallPathGap(result, "candidate_budget"); budgetGap == nil || !budgetGap.Truncated {
		t.Fatalf("result = %+v, want candidate-budget diagnostic", result)
	}
	if result.Stats.CandidateBranches != 1 {
		t.Fatalf("candidate branches = %d, want one materialized branch", result.Stats.CandidateBranches)
	}
}
func TestTracerGapMatrix(t *testing.T) {
	t.Run("source has no outgoing edges", func(t *testing.T) {
		graph := graph_memory.New()
		graph.AddBatchContext(context.Background(), []*basetypes.Node{callPathNode("source"), callPathNode("target")}, nil)
		result := mustTraceCallPath(t, graph, "source", "target", CallPathPolicy{})
		assertCallPathGap(t, result, "source_no_out_edges")
	})
	t.Run("target has no incoming edges", func(t *testing.T) {
		graph := graph_memory.New()
		graph.AddBatchContext(context.Background(), []*basetypes.Node{callPathNode("source"), callPathNode("branch"), callPathNode("target")}, []*basetypes.Edge{
			callPathEdge("source", "branch"),
		})
		result := mustTraceCallPath(t, graph, "source", "target", CallPathPolicy{})
		assertCallPathGap(t, result, "target_no_in_edges")
	})
	t.Run("complete search reports no path", func(t *testing.T) {
		graph := graph_memory.New()
		graph.AddBatchContext(context.Background(), []*basetypes.Node{callPathNode("source"), callPathNode("left"), callPathNode("right"), callPathNode("target")}, []*basetypes.Edge{
			callPathEdge("source", "left"), callPathEdge("right", "target"),
		})
		result := mustTraceCallPath(t, graph, "source", "target", CallPathPolicy{})
		assertCallPathGap(t, result, "no_path_within_bounds")
		if result.Truncated {
			t.Fatalf("result = %+v, want complete no-path evidence", result)
		}
	})
	t.Run("external boundary preserves edge evidence", func(t *testing.T) {
		graph := graph_memory.New()
		graph.AddBatchContext(context.Background(), []*basetypes.Node{callPathNode("source"), callPathNode("target")}, []*basetypes.Edge{
			callPathEdge("source", "external"),
		})
		result := mustTraceCallPath(t, graph, "source", "target", CallPathPolicy{IncludeEvidenceEdges: true})
		gap := findCallPathGap(result, "external_boundary")
		if gap == nil || len(gap.EvidenceEdges) != 1 {
			t.Fatalf("result = %+v, want external boundary evidence", result)
		}
		wantConfidence := EffectiveCallEdgeConfidence(gap.EvidenceEdges[0])
		if neutral := basetypes.OriginScore(""); wantConfidence > neutral {
			wantConfidence = neutral
		}
		if gap.Confidence != wantConfidence {
			t.Fatalf("gap confidence = %v, want unresolved-boundary score %v", gap.Confidence, wantConfidence)
		}
	})
	t.Run("depth limit reports a lower bound", func(t *testing.T) {
		graph := graph_memory.New()
		graph.AddBatchContext(context.Background(), []*basetypes.Node{callPathNode("source"), callPathNode("middle"), callPathNode("target")}, []*basetypes.Edge{
			callPathEdge("source", "middle"), callPathEdge("middle", "target"),
		})
		result := mustTraceCallPath(t, graph, "source", "target", CallPathPolicy{Budget: Budget{MaxDepth: 1}})
		gap := findCallPathGap(result, "max_depth")
		if gap == nil || !gap.Truncated || gap.LowerBound == nil || *gap.LowerBound != 2 {
			t.Fatalf("result = %+v, want max-depth lower bound 2", result)
		}
	})
	t.Run("scan budget reports a frontier lower bound", func(t *testing.T) {
		graph := graph_memory.New()
		graph.AddBatchContext(context.Background(), []*basetypes.Node{callPathNode("source"), callPathNode("middle"), callPathNode("target")}, []*basetypes.Edge{
			callPathEdge("source", "middle"), callPathEdge("middle", "target"),
		})
		result := mustTraceCallPath(t, graph, "source", "target", CallPathPolicy{Budget: Budget{MaxEdges: 1}})
		gap := findCallPathGap(result, "scan_budget")
		if gap == nil || !gap.Truncated || gap.LowerBound == nil || *gap.LowerBound != 1 {
			t.Fatalf("result = %+v, want scan-budget lower bound 1", result)
		}
	})
	t.Run("path limit preserves shortest path and reports more evidence", func(t *testing.T) {
		graph := graph_memory.New()
		graph.AddBatchContext(context.Background(), []*basetypes.Node{callPathNode("source"), callPathNode("left"), callPathNode("right"), callPathNode("target")}, []*basetypes.Edge{
			callPathEdge("source", "left"), callPathEdge("left", "target"),
			callPathEdge("source", "right"), callPathEdge("right", "target"),
		})
		result := mustTraceCallPath(t, graph, "source", "target", CallPathPolicy{Budget: Budget{MaxPaths: 1}})
		gap := findCallPathGap(result, "result_limit")
		if len(result.Paths) != 1 || gap == nil || gap.LowerBound == nil || *gap.LowerBound != 2 {
			t.Fatalf("result = %+v, want one shortest path and result-limit gap", result)
		}
	})
}
func TestTracerProjectsRoutes(t *testing.T) {
	graph := graph_memory.New()
	route := &basetypes.Node{ID: "route", Kind: basetypes.KindContract, Meta: map[string]any{basetypes.MetaContractType: "http"}}
	graph.AddBatchContext(context.Background(), []*basetypes.Node{route, callPathNode("handler"), callPathNode("sink")}, []*basetypes.Edge{
		{From: "handler", To: "route", Kind: basetypes.EdgeProvides},
		callPathEdge("handler", "sink"),
	})
	result := mustTraceCallPathWithView(t, traverse.NewGraphView(graph, traverse.NewRouteHandlerProjector(graph)), "route", "sink", CallPathPolicy{Budget: Budget{MaxDepth: 3}, IncludeRouteHandlers: true, AllowedKinds: []basetypes.EdgeKind{basetypes.EdgeRouteToHandler, basetypes.EdgeCalls}})
	if len(result.Paths) != 1 || len(result.Paths[0].Edges) != 2 || result.Paths[0].Edges[0].Kind != basetypes.EdgeRouteToHandler {
		t.Fatalf("result = %+v, want route projection path", result)
	}
}
func TestTracerSeparatesFilteredAndDynamicEvidence(t *testing.T) {
	t.Run("ordinary relation is filtered", func(t *testing.T) {
		graph := graph_memory.New()
		graph.AddBatchContext(context.Background(), []*basetypes.Node{callPathNode("source"), callPathNode("target")}, []*basetypes.Edge{
			{From: "source", To: "target", Kind: basetypes.EdgeDefines},
		})
		result := mustTraceCallPath(t, graph, "source", "target", CallPathPolicy{IncludeEvidenceEdges: true})
		gap := findCallPathGap(result, "filtered_edge")
		if gap == nil || gap.Kind != basetypes.EdgeDefines || len(gap.EvidenceEdges) != 1 {
			t.Fatalf("result = %+v, want filtered edge evidence", result)
		}
		if len(result.Paths) != 0 {
			t.Fatalf("result = %+v, references must not become path hops", result)
		}
	})
	for _, kind := range []basetypes.EdgeKind{basetypes.EdgeReferences, basetypes.EdgeMatches} {
		kind := kind
		t.Run(string(kind)+" is dynamic evidence", func(t *testing.T) {
			graph := graph_memory.New()
			graph.AddBatchContext(context.Background(), []*basetypes.Node{callPathNode("source"), callPathNode("target")}, []*basetypes.Edge{
				{From: "source", To: "target", Kind: kind, Origin: basetypes.OriginTextMatched},
			})
			result := mustTraceCallPath(t, graph, "source", "target", CallPathPolicy{IncludeEvidenceEdges: true})
			gap := findCallPathGap(result, "dynamic_dispatch_boundary")
			if gap == nil || gap.DispatchReason == "" || len(gap.CandidateNodeIDs) != 1 || gap.CandidateNodeIDs[0] != "target" || len(gap.EvidenceEdges) != 1 {
				t.Fatalf("result = %+v, want dynamic evidence for %s", result, kind)
			}
			if len(result.Paths) != 0 {
				t.Fatalf("result = %+v, evidence edge must not become path hop", result)
			}
		})
	}
}
func mustTraceCallPath(t *testing.T, graph *graph_memory.Graph, source, target string, policy CallPathPolicy) CallPathResult {
	t.Helper()
	return mustTraceCallPathWithView(t, traverse.NewGraphView(graph), source, target, policy)
}
func mustTraceCallPathWithView(t *testing.T, view *traverse.GraphView, source, target string, policy CallPathPolicy) CallPathResult {
	t.Helper()
	result, err := NewTracer(view).Trace(context.Background(), source, target, policy)
	if err != nil {
		t.Fatalf("Trace: %v", err)
	}
	return result
}
func assertCallPathGap(t *testing.T, result CallPathResult, code string) {
	t.Helper()
	if findCallPathGap(result, code) == nil {
		t.Fatalf("result = %+v, want %q gap", result, code)
	}
}
func findCallPathGap(result CallPathResult, code string) *CallPathGap {
	for i := range result.Gaps {
		if result.Gaps[i].Code == code {
			return &result.Gaps[i]
		}
	}
	return nil
}
func callPathNode(id string) *basetypes.Node {
	return &basetypes.Node{ID: id, Name: id, Kind: basetypes.KindFunction, FilePath: "main.go"}
}
func callPathEdge(from, to string) *basetypes.Edge {
	return &basetypes.Edge{From: from, To: to, Kind: basetypes.EdgeCalls, SourceFile: "main.go"}
}
