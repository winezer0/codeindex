package traverse

import (
	"context"
	"testing"

	"github.com/winezer0/codeindex/analysiscontract"
	"github.com/winezer0/codeindex/graph/graph_memory"
	querypolicy "github.com/winezer0/codeindex/graph/graphquery/policy"
	"github.com/winezer0/parser/basetypes"
)

type countingQueryReader struct {
	*graph_memory.Graph
	allNodes, allEdges  int
	dispatchInputs      int
	candidateInputs     int
	nodeBatch           int
	outSingle, inSingle int
	outBatch, inBatch   int
	outBatchSizes       []int
}

func (r *countingQueryReader) CandidateEdgesByTargetIDsContext(ctx context.Context, ids []string) ([]*basetypes.Edge, error) {
	r.candidateInputs++
	return r.Graph.CandidateEdgesByTargetIDsContext(ctx, ids)
}

func (r *countingQueryReader) GetNodesByIDsContext(ctx context.Context, ids []string) (map[string]*basetypes.Node, error) {
	r.nodeBatch++
	return r.Graph.GetNodesByIDsContext(ctx, ids)
}

func (r *countingQueryReader) MethodDispatchInputsContext(ctx context.Context) ([]*basetypes.Node, []*basetypes.Edge, error) {
	r.dispatchInputs++
	return r.Graph.MethodDispatchInputsContext(ctx)
}

func (r *countingQueryReader) AllNodesContext(ctx context.Context) ([]*basetypes.Node, error) {
	r.allNodes++
	return r.Graph.AllNodesContext(ctx)
}

func (r *countingQueryReader) AllEdgesContext(ctx context.Context) ([]*basetypes.Edge, error) {
	r.allEdges++
	return r.Graph.AllEdgesContext(ctx)
}

func (r *countingQueryReader) GetOutEdgesContext(ctx context.Context, id string) ([]*basetypes.Edge, error) {
	r.outSingle++
	return r.Graph.GetOutEdgesContext(ctx, id)
}

func (r *countingQueryReader) GetInEdgesContext(ctx context.Context, id string) ([]*basetypes.Edge, error) {
	r.inSingle++
	return r.Graph.GetInEdgesContext(ctx, id)
}

func (r *countingQueryReader) GetOutEdgesByNodeIDsContext(ctx context.Context, ids []string) (map[string][]*basetypes.Edge, error) {
	r.outBatch++
	r.outBatchSizes = append(r.outBatchSizes, len(ids))
	return r.Graph.GetOutEdgesByNodeIDsContext(ctx, ids)
}

func (r *countingQueryReader) GetInEdgesByNodeIDsContext(ctx context.Context, ids []string) (map[string][]*basetypes.Edge, error) {
	r.inBatch++
	return r.Graph.GetInEdgesByNodeIDsContext(ctx, ids)
}

func TestMethodDispatchProjectionBuildsLazilyOnce(t *testing.T) {
	ctx := context.Background()
	reader := &countingQueryReader{Graph: graph_memory.New()}
	for _, node := range []*basetypes.Node{
		{ID: "iface", Kind: basetypes.KindType, Name: "Iface"},
		{ID: "iface.Run", Kind: basetypes.KindMethod, Name: "Run", TypeName: "Iface"},
		{ID: "impl", Kind: basetypes.KindType, Name: "Impl"},
		{ID: "impl.Run", Kind: basetypes.KindMethod, Name: "Run", TypeName: "Impl"},
	} {
		if err := reader.AddNodeContext(ctx, node); err != nil {
			t.Fatal(err)
		}
	}
	for _, edge := range []*basetypes.Edge{
		{From: "iface.Run", To: "iface", Kind: basetypes.EdgeMemberOf},
		{From: "impl", To: "iface", Kind: basetypes.EdgeImplements},
		{From: "impl.Run", To: "impl", Kind: basetypes.EdgeMemberOf},
	} {
		if err := reader.AddEdgeContext(ctx, edge); err != nil {
			t.Fatal(err)
		}
	}
	engine := mustEngine(t, reader)
	if reader.allNodes != 0 || reader.allEdges != 0 {
		t.Fatalf("constructor read projection snapshot: nodes=%d edges=%d", reader.allNodes, reader.allEdges)
	}
	persisted := QueryRequest{Starts: []string{"iface.Run"}, Policy: Policy{
		Projection: querypolicy.ProjectionPersistedOnly, Budget: Budget{MaxDepth: 1, MaxPaths: 4, MaxStates: 8},
	}}
	if _, err := engine.QueryContext(ctx, persisted); err != nil {
		t.Fatal(err)
	}
	if reader.allNodes != 0 || reader.allEdges != 0 {
		t.Fatalf("persisted query built dispatch: nodes=%d edges=%d", reader.allNodes, reader.allEdges)
	}
	dispatch := QueryRequest{Starts: []string{"iface.Run"}, Targets: []string{"impl.Run"}, Policy: Policy{
		Profile: basetypes.FlowCall, Budget: Budget{MaxDepth: 1, MaxPaths: 4, MaxStates: 8},
	}}
	for range 2 {
		result, err := engine.QueryContext(ctx, dispatch)
		if err != nil || len(result.Paths) != 1 {
			t.Fatalf("dispatch result=%+v err=%v", result, err)
		}
	}
	if reader.dispatchInputs != 1 || reader.allNodes != 0 || reader.allEdges != 0 {
		t.Fatalf("dispatch reads: focused=%d nodes=%d edges=%d", reader.dispatchInputs, reader.allNodes, reader.allEdges)
	}
}

func TestTraversalReadsEachFrontierInBatch(t *testing.T) {
	ctx := context.Background()
	reader := &countingQueryReader{Graph: graph_memory.New()}
	for _, id := range []string{"a", "b", "a.next", "b.next"} {
		if err := reader.AddNodeContext(ctx, &basetypes.Node{ID: id, Kind: basetypes.KindFunction}); err != nil {
			t.Fatal(err)
		}
	}
	for _, edge := range []*basetypes.Edge{
		{From: "a", To: "a.next", Kind: basetypes.EdgeCalls},
		{From: "b", To: "b.next", Kind: basetypes.EdgeCalls},
	} {
		if err := reader.AddEdgeContext(ctx, edge); err != nil {
			t.Fatal(err)
		}
	}
	result, err := mustEngine(t, reader).QueryContext(ctx, QueryRequest{
		Starts: []string{"a", "b"}, Targets: []string{"a.next", "b.next"},
		Policy: Policy{Projection: querypolicy.ProjectionPersistedOnly, AllowedKinds: []basetypes.EdgeKind{basetypes.EdgeCalls}, Budget: Budget{MaxDepth: 1, MaxPaths: 4, MaxStates: 8}},
	})
	if err != nil || len(result.Paths) != 2 {
		t.Fatalf("batch traversal result=%+v err=%v", result, err)
	}
	// Nodes already at MaxDepth are terminal budget boundaries and must not
	// trigger an extra adjacency read.
	if reader.outSingle != 0 || reader.inSingle != 0 || reader.outBatch != 1 {
		t.Fatalf("adjacency reads: out-single=%d in-single=%d out-batch=%d in-batch=%d", reader.outSingle, reader.inSingle, reader.outBatch, reader.inBatch)
	}
}

func TestCandidateProjectionBatchesFrontierLookups(t *testing.T) {
	ctx := context.Background()
	reader := &countingQueryReader{Graph: graph_memory.New()}
	candidateA := (basetypes.ToNode{NodeKind: basetypes.KindMethod, Name: "RunA", IsResolved: true}).ToNodeID()
	candidateB := (basetypes.ToNode{NodeKind: basetypes.KindMethod, Name: "RunB", IsResolved: true}).ToNodeID()
	unresolvedA := (basetypes.ToNode{NodeKind: basetypes.KindMethod, Name: "A", Method: "A", IsResolved: false}).ToNodeID()
	unresolvedB := (basetypes.ToNode{NodeKind: basetypes.KindMethod, Name: "B", Method: "B", IsResolved: false}).ToNodeID()
	for _, id := range []string{"a", "b", candidateA, candidateB} {
		if err := reader.AddNodeContext(ctx, &basetypes.Node{ID: id, Kind: basetypes.KindFunction}); err != nil {
			t.Fatal(err)
		}
	}
	for _, edge := range []*basetypes.Edge{
		{From: "a", To: unresolvedA, Kind: basetypes.EdgeCalls, Meta: map[string]any{basetypes.MetaCandidateEvidence: []basetypes.CandidateEvidence{{CandidateID: candidateA, Supports: []basetypes.CandidateSupport{{MatchType: basetypes.CandidateMatchName, Reason: "test"}}}}}},
		{From: "b", To: unresolvedB, Kind: basetypes.EdgeCalls, Meta: map[string]any{basetypes.MetaCandidateEvidence: []basetypes.CandidateEvidence{{CandidateID: candidateB, Supports: []basetypes.CandidateSupport{{MatchType: basetypes.CandidateMatchName, Reason: "test"}}}}}},
	} {
		if err := reader.AddEdgeContext(ctx, edge); err != nil {
			t.Fatal(err)
		}
	}
	view := NewGraphView(reader)
	policy := Policy{IncludePotentialCandidates: true, AllowedKinds: []basetypes.EdgeKind{basetypes.EdgeCalls}, Confidence: ConfidenceFilter{States: []ResolutionState{querypolicy.StatePotential}}}
	outgoing, err := view.OutgoingContextBatch(ctx, []string{"a", "b"}, policy)
	if err != nil || len(outgoing["a"]) != 1 || len(outgoing["b"]) != 1 || reader.nodeBatch != 1 {
		t.Fatalf("outgoing=%v node-batches=%d err=%v", outgoing, reader.nodeBatch, err)
	}
	incoming, err := view.IncomingContextBatch(ctx, []string{candidateA, candidateB}, policy)
	if err != nil || len(incoming[candidateA]) != 1 || len(incoming[candidateB]) != 1 {
		t.Fatalf("incoming=%v err=%v", incoming, err)
	}
	if reader.candidateInputs != 1 || reader.allEdges != 0 || reader.nodeBatch != 2 {
		t.Fatalf("incoming candidate reads: candidates=%d all-edges=%d node-batches=%d", reader.candidateInputs, reader.allEdges, reader.nodeBatch)
	}
}

func TestQueryPolicyProjectsRouteOnlyWhenEnabled(t *testing.T) {
	graph := graph_memory.New()
	route := &basetypes.Node{ID: "route", Kind: basetypes.KindContract, Meta: map[string]any{basetypes.MetaContractType: "http"}}
	handler := &basetypes.Node{ID: "handler", Kind: basetypes.KindFunction}
	sink := &basetypes.Node{ID: "sink", Kind: basetypes.KindFunction}
	for _, node := range []*basetypes.Node{route, handler, sink} {
		graph.AddNodeContext(context.Background(), node)
	}
	graph.AddEdgeContext(context.Background(), &basetypes.Edge{From: "handler", To: "route", Kind: basetypes.EdgeProvides})
	graph.AddEdgeContext(context.Background(), &basetypes.Edge{From: "handler", To: "sink", Kind: basetypes.EdgeCalls})
	without := mustEngine(t, graph)
	result, err := without.QueryContext(context.Background(), QueryRequest{
		Starts: []string{"route"}, Targets: []string{"sink"}, Direction: querypolicy.DirectionBidirectional,
		Policy: Policy{Budget: Budget{MaxDepth: 3}, AllowedKinds: []basetypes.EdgeKind{basetypes.EdgeRouteToHandler, basetypes.EdgeCalls}},
	})
	if err != nil || len(result.Paths) != 0 {
		t.Fatalf("route-disabled result = %+v, error = %v", result, err)
	}
	result, err = without.QueryContext(context.Background(), QueryRequest{
		Starts: []string{"route"}, Targets: []string{"sink"}, Direction: querypolicy.DirectionBidirectional,
		Policy: Policy{Budget: Budget{MaxDepth: 3}, AllowedKinds: []basetypes.EdgeKind{basetypes.EdgeRouteToHandler, basetypes.EdgeCalls}, IncludeRouteHandlers: true},
	})
	if err != nil || len(result.Paths) != 1 || result.Paths[0].Edges[0].Kind != basetypes.EdgeRouteToHandler {
		t.Fatalf("route-enabled result = %+v, error = %v", result, err)
	}
}
func TestRouteProjectionRecognizesParserEventAndSynthesizedContract(t *testing.T) {
	for _, route := range []*basetypes.Node{
		{ID: "route", Kind: basetypes.KindEvent, Meta: map[string]any{basetypes.MetaEventKind: basetypes.EventKindRoute}},
		{ID: "route", Kind: basetypes.KindContract, Meta: map[string]any{basetypes.MetaContractType: basetypes.ContractHTTP}},
	} {
		graph := graph_memory.New()
		graph.AddNodeContext(context.Background(), route)
		graph.AddNodeContext(context.Background(), &basetypes.Node{ID: "handler", Kind: basetypes.KindFunction})
		graph.AddEdgeContext(context.Background(), &basetypes.Edge{From: "handler", To: "route", Kind: basetypes.EdgeProvides})
		result, err := mustEngine(t, graph).QueryContext(context.Background(), QueryRequest{
			Starts: []string{"route"}, Targets: []string{"handler"},
			Policy: Policy{Budget: Budget{MaxDepth: 1}, Profile: basetypes.FlowCall},
		})
		if err != nil || len(result.Paths) != 1 || result.Paths[0].Edges[0].Kind != basetypes.EdgeRouteToHandler {
			t.Fatalf("route kind %s result = %+v, error = %v", route.Kind, result, err)
		}
	}
}

// TestRouteProjectionDeduplicatesRepeatedProvides verifies dynamic edges are not duplicated.
func TestRouteProjectionDeduplicatesRepeatedProvides(t *testing.T) {
	edges := []*basetypes.Edge{
		{From: "handler", To: "route", Kind: basetypes.EdgeProvides},
		{From: "handler", To: "route", Kind: basetypes.EdgeProvides, Origin: basetypes.OriginASTInferred},
	}
	projected := projectRouteEdges(edges, "route")
	if len(projected) != 1 || projected[0].Kind != basetypes.EdgeRouteToHandler {
		t.Fatalf("projected edges = %#v", projected)
	}
}

// TestDerivedProjectorDeduplicatesLogicalEdges keeps one edge per projection identity.
func TestDerivedProjectorDeduplicatesLogicalEdges(t *testing.T) {
	ctx := context.Background()
	graph := graph_memory.New()
	for _, node := range []*basetypes.Node{
		{ID: "fn", Kind: basetypes.KindFunction},
		{ID: "field", Kind: basetypes.KindField},
		{ID: "callee", Kind: basetypes.KindFunction},
		{ID: "iface", Kind: basetypes.KindType},
		{ID: "test-a", Kind: basetypes.KindFunction},
		{ID: "test-b", Kind: basetypes.KindFunction},
	} {
		if err := graph.AddNodeContext(ctx, node); err != nil {
			t.Fatal(err)
		}
	}
	for _, edge := range []*basetypes.Edge{
		{From: "fn", To: "field", Kind: basetypes.EdgeReads, SourceFile: "a.go", Line: 1},
		{From: "fn", To: "field", Kind: basetypes.EdgeWrites, SourceFile: "b.go", Line: 2},
		{From: "fn", To: "callee", Kind: basetypes.EdgeCalls, CrossRepo: true, SourceFile: "a.go", Line: 3},
		{From: "fn", To: "callee", Kind: basetypes.EdgeCalls, CrossRepo: true, SourceFile: "b.go", Line: 4},
		{From: "fn", To: "iface", Kind: basetypes.EdgeImplements, CrossRepo: true, SourceFile: "a.go", Line: 5},
		{From: "fn", To: "iface", Kind: basetypes.EdgeImplements, CrossRepo: true, SourceFile: "b.go", Line: 6},
		{From: "test-a", To: "fn", Kind: basetypes.EdgeTests, SourceFile: "test_a.go", Line: 1},
		{From: "test-a", To: "fn", Kind: basetypes.EdgeTests, SourceFile: "test_b.go", Line: 1},
	} {
		if err := graph.AddEdgeContext(ctx, edge); err != nil {
			t.Fatal(err)
		}
	}
	projector := newContextDerivedProjector(graph)
	projected, err := projector.OutgoingContext(ctx, "fn", Policy{})
	if err != nil {
		t.Fatal(err)
	}
	counts := make(map[basetypes.EdgeKind]int)
	for _, edge := range projected {
		counts[edge.Kind]++
	}
	for _, kind := range []basetypes.EdgeKind{
		basetypes.EdgeAccessesField,
		basetypes.EdgeCoveredBy,
	} {
		if counts[kind] != 1 {
			t.Fatalf("projection %s count = %d, edges = %#v", kind, counts[kind], projected)
		}
	}
}

// TestRouteProjectionDoesNotPersistReverseEdges verifies query projection leaves graph facts unchanged.
func TestRouteProjectionDoesNotPersistReverseEdges(t *testing.T) {
	ctx := context.Background()
	graph := graph_memory.New()
	graph.AddNodeContext(ctx, &basetypes.Node{ID: "route", Kind: basetypes.KindContract, Meta: map[string]any{basetypes.MetaContractType: "http"}})
	graph.AddNodeContext(ctx, &basetypes.Node{ID: "handler", Kind: basetypes.KindFunction})
	graph.AddEdgeContext(ctx, &basetypes.Edge{From: "handler", To: "route", Kind: basetypes.EdgeProvides})
	_, err := mustEngine(t, graph).QueryContext(ctx, QueryRequest{
		Starts: []string{"route"}, Targets: []string{"handler"}, Policy: Policy{Budget: Budget{MaxDepth: 1}, Profile: basetypes.FlowCall},
	})
	if err != nil {
		t.Fatal(err)
	}
	allEdges, err := graph.AllEdgesContext(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, edge := range allEdges {
		if edge.Kind == basetypes.EdgeRouteToHandler {
			t.Fatalf("query persisted route-handler edge: %#v", edge)
		}
	}
}
func TestQueryPolicyProjectsInterfaceDispatchAndFiltersSpeculative(t *testing.T) {
	graph := graph_memory.New()
	ifaceType := &basetypes.Node{ID: "iface-type", Kind: basetypes.KindType, Name: "Iface"}
	implType := &basetypes.Node{ID: "impl-type", Kind: basetypes.KindType, Name: "Impl"}
	ifaceMethod := &basetypes.Node{ID: "iface-method", Kind: basetypes.KindMethod, Name: "Run", TypeName: "Iface"}
	implMethod := &basetypes.Node{ID: "impl-method", Kind: basetypes.KindMethod, Name: "Run", TypeName: "Impl"}
	for _, node := range []*basetypes.Node{ifaceType, implType, ifaceMethod, implMethod} {
		graph.AddNodeContext(context.Background(), node)
	}
	graph.AddEdgeContext(context.Background(), &basetypes.Edge{From: "impl-type", To: "iface-type", Kind: basetypes.EdgeImplements})
	graph.AddEdgeContext(context.Background(), &basetypes.Edge{From: "impl-method", To: "impl-type", Kind: basetypes.EdgeMemberOf})
	graph.AddEdgeContext(context.Background(), &basetypes.Edge{From: "iface-method", To: "iface-type", Kind: basetypes.EdgeMemberOf})
	engine := mustEngine(t, graph)
	result, err := engine.QueryContext(context.Background(), QueryRequest{
		Starts: []string{"iface-method"}, Targets: []string{"impl-method"}, Direction: querypolicy.DirectionBidirectional,
		Policy: Policy{Budget: Budget{MaxDepth: 2}, AllowedKinds: []basetypes.EdgeKind{basetypes.EdgeMethodDispatchTo}, IncludeMethodDispatch: true},
	})
	if err != nil || len(result.Paths) != 1 || result.Paths[0].Edges[0].Kind != basetypes.EdgeMethodDispatchTo {
		t.Fatalf("dispatch result = %+v, error = %v", result, err)
	}
	graph.AddEdgeContext(context.Background(), &basetypes.Edge{From: "impl-method", To: "iface-method", Kind: basetypes.EdgeCalls, Origin: basetypes.OriginSpeculative})
	result, err = engine.QueryContext(context.Background(), QueryRequest{
		Starts: []string{"impl-method"}, Targets: []string{"iface-method"}, Direction: querypolicy.DirectionBidirectional,
		Policy: Policy{Budget: Budget{MaxDepth: 1}, AllowedKinds: []basetypes.EdgeKind{basetypes.EdgeCalls}, Confidence: ConfidenceFilter{Origins: []string{basetypes.OriginASTResolved}}},
	})
	if err != nil || len(result.Paths) != 0 {
		t.Fatalf("speculative-disabled result = %+v, error = %v", result, err)
	}
	result, err = engine.QueryContext(context.Background(), QueryRequest{
		Starts: []string{"impl-method"}, Targets: []string{"iface-method"}, Direction: querypolicy.DirectionBidirectional,
		Policy: Policy{Budget: Budget{MaxDepth: 1}, AllowedKinds: []basetypes.EdgeKind{basetypes.EdgeCalls}},
	})
	if err != nil || len(result.Paths) != 1 {
		t.Fatalf("speculative-enabled result = %+v, error = %v", result, err)
	}
}
func TestCallFlowProfileEnablesDispatchProjection(t *testing.T) {
	graph := graph_memory.New()
	for _, node := range []*basetypes.Node{
		{ID: "iface-type", Kind: basetypes.KindType, Name: "Iface"},
		{ID: "impl-type", Kind: basetypes.KindType, Name: "Impl"},
		{ID: "iface-method", Kind: basetypes.KindMethod, Name: "Run", TypeName: "Iface"},
		{ID: "impl-method", Kind: basetypes.KindMethod, Name: "Run", TypeName: "Impl"},
	} {
		graph.AddNodeContext(context.Background(), node)
	}
	graph.AddEdgeContext(context.Background(), &basetypes.Edge{From: "impl-type", To: "iface-type", Kind: basetypes.EdgeImplements})
	graph.AddEdgeContext(context.Background(), &basetypes.Edge{From: "impl-method", To: "impl-type", Kind: basetypes.EdgeMemberOf})
	graph.AddEdgeContext(context.Background(), &basetypes.Edge{From: "iface-method", To: "iface-type", Kind: basetypes.EdgeMemberOf})
	engine := mustEngine(t, graph)
	result, err := engine.QueryContext(context.Background(), QueryRequest{
		Starts: []string{"iface-method"}, Targets: []string{"impl-method"},
		Policy: Policy{Budget: Budget{MaxDepth: 1}, Profile: basetypes.FlowCall},
	})
	if err != nil || len(result.Paths) != 1 || result.Paths[0].Edges[0].Kind != basetypes.EdgeMethodDispatchTo {
		t.Fatalf("call-flow result = %+v, error = %v", result, err)
	}
}
func TestDataFlowProfileNormalizesReadDirection(t *testing.T) {
	graph := graph_memory.New()
	for _, id := range []string{"reader", "value"} {
		graph.AddNodeContext(context.Background(), &basetypes.Node{ID: id, Kind: basetypes.KindVariable})
	}
	graph.AddEdgeContext(context.Background(), &basetypes.Edge{From: "reader", To: "value", Kind: basetypes.EdgeReads})
	engine := mustEngine(t, graph)
	result, err := engine.QueryContext(context.Background(), QueryRequest{
		Starts: []string{"value"}, Targets: []string{"reader"}, Direction: querypolicy.DirectionForward,
		Policy: Policy{Budget: Budget{MaxDepth: 1}, Profile: basetypes.FlowData},
	})
	if err != nil || len(result.Paths) != 1 {
		t.Fatalf("normalized read result = %+v, error = %v", result, err)
	}
	edge := result.Paths[0].Edges[0]
	if edge.From != "value" || edge.To != "reader" || edge.Kind != basetypes.EdgeReads {
		t.Fatalf("normalized read edge = %+v", edge)
	}
}

func TestTaintProfileDoesNotUseRawReadWriteAsCarrier(t *testing.T) {
	ctx := context.Background()
	graph := graph_memory.New()
	for _, id := range []string{"source", "value", "owner"} {
		if err := graph.AddNodeContext(ctx, &basetypes.Node{ID: id, Kind: basetypes.KindVariable}); err != nil {
			t.Fatal(err)
		}
	}
	if err := graph.AddEdgeContext(ctx, &basetypes.Edge{From: "source", To: "value", Kind: basetypes.EdgeValueFlow}); err != nil {
		t.Fatal(err)
	}
	if err := graph.AddEdgeContext(ctx, &basetypes.Edge{From: "owner", To: "value", Kind: basetypes.EdgeReads}); err != nil {
		t.Fatal(err)
	}
	result, err := mustEngine(t, graph).QueryContext(ctx, QueryRequest{
		Starts: []string{"source"}, Targets: []string{"owner"},
		Policy: Policy{Budget: Budget{MaxDepth: 2}, Profile: basetypes.FlowTaint},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Paths) != 0 {
		t.Fatalf("raw read edge must not establish taint path: %+v", result.Paths)
	}
}

func TestTaintProfileKeepsSharedReturnBindingsInCallerContext(t *testing.T) {
	ctx := context.Background()
	graph := graph_memory.New()
	for _, id := range []string{"source", "caller-a", "caller-b", "shared", "value-a", "value-b", "sink"} {
		if err := graph.AddNodeContext(ctx, &basetypes.Node{ID: id, Kind: basetypes.KindFunction}); err != nil {
			t.Fatal(err)
		}
	}
	for _, edge := range []*basetypes.Edge{
		{From: "source", To: "caller-a", Kind: basetypes.EdgeCalls},
		{From: "caller-a", To: "shared", Kind: basetypes.EdgeCalls},
		{From: "shared", To: "value-a", Kind: basetypes.EdgeReturnsTo},
		{From: "shared", To: "value-b", Kind: basetypes.EdgeReturnsTo},
		{From: "value-a", To: "caller-a", Kind: basetypes.EdgeMemberOf},
		{From: "value-b", To: "caller-b", Kind: basetypes.EdgeMemberOf},
		{From: "value-a", To: "sink", Kind: basetypes.EdgeArgOf},
		{From: "value-b", To: "sink", Kind: basetypes.EdgeArgOf},
	} {
		if err := graph.AddEdgeContext(ctx, edge); err != nil {
			t.Fatal(err)
		}
	}
	result, err := mustEngine(t, graph).QueryContext(ctx, QueryRequest{
		Starts: []string{"source"}, Targets: []string{"sink"},
		Policy: Policy{Budget: Budget{MaxDepth: 6}, Profile: basetypes.FlowTaint},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Paths) != 1 {
		t.Fatalf("shared return binding paths = %+v, want one caller-scoped path", result.Paths)
	}
	for _, node := range result.Paths[0].Nodes {
		if node == "value-b" {
			t.Fatalf("cross-caller return binding leaked into path: %+v", result.Paths[0].Nodes)
		}
	}
}

func TestTaintProfileRequiresBindingFromContractSource(t *testing.T) {
	ctx := context.Background()
	graph := graph_memory.New()
	source := &basetypes.Node{Kind: basetypes.KindContract, Name: "http::GET::/source"}
	source.InitNodeID()
	for _, node := range []*basetypes.Node{source, &basetypes.Node{ID: "handler", Kind: basetypes.KindFunction}, &basetypes.Node{ID: "sink", Kind: basetypes.KindFunction}} {
		if err := graph.AddNodeContext(ctx, node); err != nil {
			t.Fatal(err)
		}
	}
	for _, edge := range []*basetypes.Edge{
		{From: "handler", To: source.ID, Kind: basetypes.EdgeProvides},
		{From: "handler", To: "sink", Kind: basetypes.EdgeCalls},
		{From: "handler", To: "sink", Kind: basetypes.EdgeArgOf},
	} {
		if err := graph.AddEdgeContext(ctx, edge); err != nil {
			t.Fatal(err)
		}
	}
	result, err := mustEngine(t, graph).QueryContext(ctx, QueryRequest{
		Starts: []string{source.ID}, Targets: []string{"sink"},
		Policy: Policy{Budget: Budget{MaxDepth: 3}, Profile: basetypes.FlowTaint},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Paths) != 0 {
		t.Fatalf("contract call-only path was verified: %+v", result.Paths)
	}
}

func TestDerivedRelationProjector(t *testing.T) {
	graph := graph_memory.New()
	for _, node := range []*basetypes.Node{
		{ID: "fn", Kind: basetypes.KindFunction},
		{ID: "field", Kind: basetypes.KindField},
		{ID: "test", Kind: basetypes.KindFunction},
	} {
		graph.AddNodeContext(context.Background(), node)
	}
	for _, edge := range []*basetypes.Edge{
		{From: "fn", To: "field", Kind: basetypes.EdgeReads},
		{From: "test", To: "fn", Kind: basetypes.EdgeTests},
	} {
		graph.AddEdgeContext(context.Background(), edge)
	}
	engine := mustEngine(t, graph)
	for _, test := range []struct {
		from string
		to   string
		kind basetypes.EdgeKind
	}{
		{"fn", "field", basetypes.EdgeAccessesField},
		{"fn", "test", basetypes.EdgeCoveredBy},
	} {
		result, err := engine.QueryContext(context.Background(), QueryRequest{
			Starts: []string{test.from}, Targets: []string{test.to},
			Policy: Policy{Budget: Budget{MaxDepth: 1}, AllowedKinds: []basetypes.EdgeKind{test.kind}},
		})
		if err != nil || len(result.Paths) != 1 || result.Paths[0].Edges[0].Kind != test.kind {
			t.Fatalf("projection %s result = %+v, error = %v", test.kind, result, err)
		}
	}
}
func TestDerivedRelationProjectionRequiresPreciseTargets(t *testing.T) {
	graph := graph_memory.New()
	for _, node := range []*basetypes.Node{
		{ID: "fn", Kind: basetypes.KindFunction},
		{ID: "value", Kind: basetypes.KindVariable},
	} {
		graph.AddNodeContext(context.Background(), node)
	}
	graph.AddEdgeContext(context.Background(), &basetypes.Edge{From: "fn", To: "value", Kind: basetypes.EdgeReads})
	engine := mustEngine(t, graph)
	for _, test := range []struct {
		to   string
		kind basetypes.EdgeKind
	}{
		{"value", basetypes.EdgeAccessesField},
	} {
		result, err := engine.QueryContext(context.Background(), QueryRequest{
			Starts: []string{"fn"}, Targets: []string{test.to},
			Policy: Policy{Budget: Budget{MaxDepth: 1}, AllowedKinds: []basetypes.EdgeKind{test.kind}},
		})
		if err != nil || len(result.Paths) != 0 {
			t.Fatalf("unexpected %s projection = %+v, error = %v", test.kind, result, err)
		}
	}
}
func TestEventAndContractProfilesNormalizeReverseFacts(t *testing.T) {
	graph := graph_memory.New()
	for _, id := range []string{"listener", "topic", "handler", "route"} {
		graph.AddNodeContext(context.Background(), &basetypes.Node{ID: id, Kind: basetypes.KindFunction})
	}
	graph.AddEdgeContext(context.Background(), &basetypes.Edge{From: "listener", To: "topic", Kind: basetypes.EdgeListensOn})
	graph.AddEdgeContext(context.Background(), &basetypes.Edge{From: "handler", To: "route", Kind: basetypes.EdgeProvides})
	engine := mustEngine(t, graph)
	for _, test := range []struct {
		from    string
		to      string
		profile basetypes.FlowProfile
		kind    basetypes.EdgeKind
	}{
		{"topic", "listener", basetypes.FlowEvent, basetypes.EdgeListensOn},
		{"route", "handler", basetypes.FlowContract, basetypes.EdgeProvides},
	} {
		result, err := engine.QueryContext(context.Background(), QueryRequest{
			Starts: []string{test.from}, Targets: []string{test.to},
			Policy: Policy{Budget: Budget{MaxDepth: 1}, Profile: test.profile},
		})
		if err != nil || len(result.Paths) != 1 || result.Paths[0].Edges[0].Kind != test.kind {
			t.Fatalf("profile %s result = %+v, error = %v", test.profile, result, err)
		}
	}
}

func TestEventProfileProjectsTopicContractsWithoutHTTPLeakage(t *testing.T) {
	graph := graph_memory.New()
	for _, node := range []*basetypes.Node{
		{ID: "publisher", Kind: basetypes.KindFunction},
		{ID: "provider-contract", Kind: basetypes.KindContract},
		{ID: "consumer-contract", Kind: basetypes.KindContract},
		{ID: "subscriber", Kind: basetypes.KindFunction},
		{ID: "http-contract", Kind: basetypes.KindContract},
	} {
		graph.AddNodeContext(context.Background(), node)
	}
	topicMeta := map[string]any{basetypes.MetaType: basetypes.ContractTopic}
	graph.AddEdgeContext(context.Background(), &basetypes.Edge{From: "publisher", To: "provider-contract", Kind: basetypes.EdgeProvides, Meta: topicMeta})
	graph.AddEdgeContext(context.Background(), &basetypes.Edge{From: "consumer-contract", To: "provider-contract", Kind: basetypes.EdgeMatches, Meta: topicMeta})
	graph.AddEdgeContext(context.Background(), &basetypes.Edge{From: "subscriber", To: "consumer-contract", Kind: basetypes.EdgeConsumes, Meta: topicMeta})
	graph.AddEdgeContext(context.Background(), &basetypes.Edge{From: "publisher", To: "http-contract", Kind: basetypes.EdgeProvides, Meta: map[string]any{basetypes.MetaType: basetypes.ContractHTTP}})

	engine := mustEngine(t, graph)
	result, err := engine.QueryContext(context.Background(), QueryRequest{
		Starts: []string{"publisher"}, Targets: []string{"subscriber"},
		Policy: Policy{Budget: Budget{MaxDepth: 3}, Profile: basetypes.FlowEvent},
	})
	if err != nil || len(result.Paths) != 1 {
		t.Fatalf("topic event projection = %+v, error = %v", result, err)
	}
	for _, edge := range result.Paths[0].Edges {
		if edge.To == "http-contract" || edge.From == "http-contract" {
			t.Fatalf("HTTP contract leaked into event projection: %+v", edge)
		}
	}
}
func TestMethodDispatchIndexBindsProjectionRevision(t *testing.T) {
	graph := graph_memory.New()
	graph.AddNodeContext(context.Background(), &basetypes.Node{ID: "method", Kind: basetypes.KindMethod})
	want, err := graph.ProjectionRevisionContext(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	projector, err := newContextMethodDispatchProjector(context.Background(), graph)
	if err != nil {
		t.Fatal(err)
	}
	if projector.Revision() != want {
		t.Fatalf("revision = %d, want %d", projector.Revision(), want)
	}
	if !projector.AnalysisRevision().Equal(analysiscontract.Current(want)) {
		t.Fatalf("analysis revision = %#v, want current contract at projection %d", projector.AnalysisRevision(), want)
	}
}
func TestMethodDispatchProjectionRefreshesAfterGraphMutation(t *testing.T) {
	ctx := context.Background()
	graph := graph_memory.New()
	for _, node := range []*basetypes.Node{
		{ID: "iface-type", Kind: basetypes.KindType, Name: "Iface"},
		{ID: "iface-method", Kind: basetypes.KindMethod, Name: "Run", TypeName: "Iface"},
	} {
		graph.AddNodeContext(ctx, node)
	}
	graph.AddEdgeContext(ctx, &basetypes.Edge{From: "iface-method", To: "iface-type", Kind: basetypes.EdgeMemberOf})
	engine := mustEngine(t, graph)
	request := QueryRequest{
		Starts: []string{"iface-method"}, Targets: []string{"impl-method"},
		Policy: Policy{Profile: basetypes.FlowCall, Budget: Budget{MaxDepth: 1}},
	}
	result, err := engine.QueryContext(ctx, request)
	if err != nil || len(result.Paths) != 0 {
		t.Fatalf("path before mutation = %+v, error = %v", result.Paths, err)
	}
	graph.AddNodeContext(ctx, &basetypes.Node{ID: "impl-type", Kind: basetypes.KindType, Name: "Impl"})
	graph.AddNodeContext(ctx, &basetypes.Node{ID: "impl-method", Kind: basetypes.KindMethod, Name: "Run", TypeName: "Impl"})
	graph.AddEdgeContext(ctx, &basetypes.Edge{From: "impl-type", To: "iface-type", Kind: basetypes.EdgeImplements})
	graph.AddEdgeContext(ctx, &basetypes.Edge{From: "impl-method", To: "impl-type", Kind: basetypes.EdgeMemberOf})
	result, err = engine.QueryContext(ctx, request)
	if err != nil || len(result.Paths) != 1 || result.Paths[0].Edges[0].Kind != basetypes.EdgeMethodDispatchTo {
		t.Fatalf("path after mutation = %+v, error = %v", result.Paths, err)
	}
}

func TestQueryStatsReportActualEdgeWork(t *testing.T) {
	ctx := context.Background()
	graph := graph_memory.New()
	graph.AddNodeContext(ctx, &basetypes.Node{ID: "route", Kind: basetypes.KindContract, Meta: map[string]any{basetypes.MetaContractType: basetypes.ContractHTTP}})
	graph.AddNodeContext(ctx, &basetypes.Node{ID: "handler", Kind: basetypes.KindFunction})
	graph.AddEdgeContext(ctx, &basetypes.Edge{From: "handler", To: "route", Kind: basetypes.EdgeProvides})
	result, err := mustEngine(t, graph).QueryContext(ctx, QueryRequest{
		Starts: []string{"route"}, Targets: []string{"handler"},
		Policy: Policy{Profile: basetypes.FlowCall, Budget: Budget{MaxDepth: 1}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.Stats.ReadEdges == 0 || result.Stats.EvaluatedEdges == 0 || result.Stats.MaterializedEdges == 0 || result.Stats.TraversedEdges != 1 {
		t.Fatalf("query stats = %+v, want non-zero actual work and one traversed edge", result.Stats)
	}
}
func TestDispatchProjectionLeavesFanoutToTraversal(t *testing.T) {
	projector := &MethodDispatchProjector{forward: map[string][]string{"iface": {"impl-a", "impl-b"}}}
	edges, err := projector.OutgoingContext(context.Background(), "iface", Policy{Budget: Budget{MaxFanout: 1}, IncludeMethodDispatch: true})
	if err != nil || len(edges) != 2 {
		t.Fatalf("edges = %+v, error = %v", edges, err)
	}
}
