package traverse

import (
	"context"
	"slices"
	"testing"

	"github.com/winezer0/codeindex/analysiscontract"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/graph/graphquery"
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

// QueryAdjacencyContext accounts for the indexed selector as one physical endpoint batch.
func (r *countingQueryReader) QueryAdjacencyContext(ctx context.Context, query graph_store.AdjacencyQuery) (map[string][]*basetypes.Edge, error) {
	if query.Incoming {
		r.inBatch++
	} else {
		r.outBatch++
		r.outBatchSizes = append(r.outBatchSizes, len(query.NodeIDs))
	}
	return r.Graph.QueryAdjacencyContext(ctx, query)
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
	view := newContextGraphView(reader)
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
	boundMeta := authoritativeRouteMeta("route", "handler")
	edges := []*basetypes.Edge{
		{From: "handler", To: "route", Kind: basetypes.EdgeProvides},
		{From: "handler", To: "route", Kind: basetypes.EdgeProvides, Origin: basetypes.OriginASTInferred, Meta: boundMeta},
	}
	projected := projectRouteEdges(edges, "route")
	if len(projected) != 1 || projected[0].Kind != basetypes.EdgeRouteToHandler {
		t.Fatalf("projected edges = %#v", projected)
	}
	binding, _ := basetypes.FrameworkBindingFromMeta(projected[0].Meta)
	if !binding.Valid() {
		t.Fatalf("projection discarded authoritative binding: %#v", projected[0])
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
		{From: "caller-a", To: "shared", Kind: basetypes.EdgeCalls, SourceFile: "a.go", Line: 10, SourceCol: 4},
		{From: "shared", To: "value-a", Kind: basetypes.EdgeReturnsTo, SourceFile: "a.go", Line: 10, SourceCol: 4},
		{From: "shared", To: "value-b", Kind: basetypes.EdgeReturnsTo, SourceFile: "b.go", Line: 20, SourceCol: 4},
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
	source := &basetypes.Node{Kind: basetypes.KindContract, Name: "http::GET::/source", Meta: map[string]any{basetypes.MetaContractType: basetypes.ContractHTTP}}
	source.ID = source.IdentityTarget().NativeNodeID()
	for _, node := range []*basetypes.Node{source, &basetypes.Node{ID: "handler", Kind: basetypes.KindFunction}, &basetypes.Node{ID: "sink", Kind: basetypes.KindFunction}} {
		if err := graph.AddNodeContext(ctx, node); err != nil {
			t.Fatal(err)
		}
	}
	for _, edge := range []*basetypes.Edge{
		{From: "handler", To: source.ID, Kind: basetypes.EdgeProvides, Meta: authoritativeRouteMeta(source.ID, "handler")},
		{From: "handler", To: "sink", Kind: basetypes.EdgeCalls},
		{From: "handler", To: "sink", Kind: basetypes.EdgeArgOf},
	} {
		if err := graph.AddEdgeContext(ctx, edge); err != nil {
			t.Fatal(err)
		}
	}
	result, err := mustEngine(t, graph).QueryContext(ctx, QueryRequest{
		Starts: []string{source.ID}, Targets: []string{"sink"},
		Policy: Policy{Budget: Budget{MaxDepth: 3}, Profile: basetypes.FlowTaint, IncludeRouteHandlers: true},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Paths) != 0 {
		t.Fatalf("contract call-only path was verified: %+v", result.Paths)
	}
	if len(result.Gaps) != 2 || result.Gaps[0].Code != gapSourceBindingMissing || result.Gaps[1].Code != graphquery.GapNoPath {
		t.Fatalf("contract call-only gaps = %+v, want source binding and no-path evidence", result.Gaps)
	}
}

func TestTaintProfileDoesNotAttachUnboundBranchGapToBoundPath(t *testing.T) {
	ctx := context.Background()
	graph := graph_memory.New()
	source := &basetypes.Node{Kind: basetypes.KindContract, Name: "http::GET::/source", Meta: map[string]any{basetypes.MetaContractType: basetypes.ContractHTTP}}
	source.InitNodeID()
	for _, node := range []*basetypes.Node{
		source,
		{ID: "handler", Kind: basetypes.KindFunction},
		{ID: "request-api", Kind: basetypes.KindMethod},
		{ID: "request-value", Kind: basetypes.KindVariable},
		{ID: "unrelated-call", Kind: basetypes.KindFunction},
		{ID: "sink", Kind: basetypes.KindFunction},
	} {
		if err := graph.AddNodeContext(ctx, node); err != nil {
			t.Fatal(err)
		}
	}
	for _, edge := range []*basetypes.Edge{
		{From: "handler", To: source.ID, Kind: basetypes.EdgeProvides, Meta: authoritativeRouteMeta(source.ID, "handler")},
		{From: "handler", To: "sink", Kind: basetypes.EdgeArgOf},
		{From: "handler", To: "request-api", Kind: basetypes.EdgeCalls, SourceFile: "handler.go", Line: 12, SourceCol: 8},
		{From: "request-api", To: "request-value", Kind: basetypes.EdgeReturnsTo, SourceFile: "handler.go", Line: 12, SourceCol: 8, Meta: map[string]any{basetypes.MetaSemanticCategory: "request_binding", basetypes.MetaCallerCallable: "handler"}},
		{From: "request-value", To: "handler", Kind: basetypes.EdgeMemberOf},
		{From: "request-value", To: "unrelated-call", Kind: basetypes.EdgeCalls},
		{From: "unrelated-call", To: "sink", Kind: basetypes.EdgeCalls},
		{From: "request-value", To: "sink", Kind: basetypes.EdgeArgOf},
	} {
		if err := graph.AddEdgeContext(ctx, edge); err != nil {
			t.Fatal(err)
		}
	}
	result, err := mustEngine(t, graph).QueryContext(ctx, QueryRequest{
		Starts: []string{source.ID}, Targets: []string{"sink"},
		Policy: Policy{Budget: Budget{MaxDepth: 5, MaxPaths: 4}, Profile: basetypes.FlowTaint, IncludeRouteHandlers: true},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Paths) != 1 {
		t.Fatalf("bound paths = %+v, want one source-bound path", result.Paths)
	}
	if len(result.Gaps) != 0 {
		t.Fatalf("bound path inherited unrelated gaps: %+v", result.Gaps)
	}
	for _, nodeID := range result.Paths[0].Nodes {
		if nodeID == "unrelated-call" {
			t.Fatalf("bound carrier followed execution-only edge: %+v", result.Paths[0].Nodes)
		}
	}
	if len(result.Diagnostics) == 0 || result.Diagnostics[len(result.Diagnostics)-1].Code != diagnosticSourceBindingBranchIgnored {
		t.Fatalf("diagnostics = %+v, want rejected branch diagnostic", result.Diagnostics)
	}
}

func authoritativeRouteMeta(routeID, handlerID string) map[string]any {
	return basetypes.ApplyFrameworkBinding(nil, basetypes.FrameworkBinding{
		Kind: basetypes.FrameworkBindingRoute, SourceContractID: routeID, RuntimeEntryID: handlerID,
		TargetCallableID: handlerID, Status: basetypes.FrameworkBindingAuthoritative,
	})
}

func TestSourceBindingIdentitySeparatesCallSitesAndRequiresReturnBinding(t *testing.T) {
	first := &basetypes.Edge{
		From: "request-api", To: "first-value", Kind: basetypes.EdgeReturnsTo,
		SourceFile: "handler.go", Line: 10, SourceCol: 4,
		Meta: map[string]any{basetypes.MetaSemanticCategory: "request_binding", basetypes.MetaReturnPosition: 0, basetypes.MetaCalleeTarget: "request.Get"},
	}
	second := &basetypes.Edge{
		From: "request-api", To: "second-value", Kind: basetypes.EdgeReturnsTo,
		SourceFile: "handler.go", Line: 11, SourceCol: 4,
		Meta: map[string]any{basetypes.MetaSemanticCategory: "request_binding", basetypes.MetaReturnPosition: 0, basetypes.MetaCalleeTarget: "request.Get"},
	}
	firstBinding, firstOK := sourceBindingFromEdge(first, "")
	secondBinding, secondOK := sourceBindingFromEdge(second, "")
	if !firstOK || !secondOK || firstBinding.ID == secondBinding.ID {
		t.Fatalf("source bindings first=%+v second=%+v", firstBinding, secondBinding)
	}
	if firstBinding.CarrierID != "first-value" || firstBinding.CallSite == "" || !firstBinding.HasReturnSlot {
		t.Fatalf("first source binding = %+v", firstBinding)
	}
	notReturn := *first
	notReturn.Kind = basetypes.EdgeArgOf
	if binding, ok := sourceBindingFromEdge(&notReturn, ""); ok {
		t.Fatalf("argument edge created source binding: %+v", binding)
	}
}

func TestTaintProfileSeedsSharedSourceAPIByReturnCallSite(t *testing.T) {
	ctx := context.Background()
	graph := graph_memory.New()
	for _, node := range []*basetypes.Node{
		{ID: "request-api", Kind: basetypes.KindMethod},
		{ID: "unsafe-handler", Kind: basetypes.KindFunction},
		{ID: "safe-handler", Kind: basetypes.KindFunction},
		{ID: "unsafe-value", Kind: basetypes.KindVariable},
		{ID: "safe-value", Kind: basetypes.KindVariable},
		{ID: "shared-transform", Kind: basetypes.KindFunction},
		{ID: "unsafe-result", Kind: basetypes.KindVariable},
		{ID: "safe-result", Kind: basetypes.KindVariable},
		{ID: "sink", Kind: basetypes.KindFunction},
	} {
		if err := graph.AddNodeContext(ctx, node); err != nil {
			t.Fatal(err)
		}
	}
	for _, edge := range []*basetypes.Edge{
		{From: "request-api", To: "unsafe-value", Kind: basetypes.EdgeReturnsTo, SourceFile: "unsafe.go", Line: 10, SourceCol: 8, Meta: map[string]any{basetypes.MetaSemanticCategory: "query_get", basetypes.MetaReturnPosition: 0}},
		{From: "request-api", To: "safe-value", Kind: basetypes.EdgeReturnsTo, SourceFile: "safe.go", Line: 20, SourceCol: 8, Meta: map[string]any{basetypes.MetaSemanticCategory: "query_get", basetypes.MetaReturnPosition: 1}},
		{From: "unsafe-value", To: "unsafe-handler", Kind: basetypes.EdgeMemberOf},
		{From: "safe-value", To: "safe-handler", Kind: basetypes.EdgeMemberOf},
		{From: "unsafe-value", To: "shared-transform", Kind: basetypes.EdgeArgOf, SourceFile: "unsafe.go", Line: 30, SourceCol: 5, Meta: map[string]any{basetypes.MetaArgIndex: 2, basetypes.MetaCalleeTarget: "shared-transform"}},
		{From: "safe-value", To: "shared-transform", Kind: basetypes.EdgeArgOf, SourceFile: "safe.go", Line: 40, SourceCol: 5, Meta: map[string]any{basetypes.MetaArgIndex: 2, basetypes.MetaCalleeTarget: "shared-transform"}},
		{From: "shared-transform", To: "unsafe-result", Kind: basetypes.EdgeReturnsTo, SourceFile: "unsafe.go", Line: 30, SourceCol: 5, Meta: map[string]any{basetypes.MetaReturnPosition: 0, basetypes.MetaCalleeTarget: "shared-transform"}},
		{From: "shared-transform", To: "safe-result", Kind: basetypes.EdgeReturnsTo, SourceFile: "safe.go", Line: 40, SourceCol: 5, Meta: map[string]any{basetypes.MetaReturnPosition: 0, basetypes.MetaCalleeTarget: "shared-transform"}},
		{From: "unsafe-result", To: "sink", Kind: basetypes.EdgeArgOf, Meta: map[string]any{basetypes.MetaArgIndex: 3}},
		{From: "safe-result", To: "sink", Kind: basetypes.EdgeArgOf, Meta: map[string]any{basetypes.MetaArgIndex: 3}},
	} {
		if err := graph.AddEdgeContext(ctx, edge); err != nil {
			t.Fatal(err)
		}
	}
	result, err := mustEngine(t, graph).QueryContext(ctx, QueryRequest{
		Starts: []string{"request-api"}, Targets: []string{"sink"},
		Policy: Policy{Budget: Budget{MaxDepth: 5, MaxPaths: 4}, Profile: basetypes.FlowTaint, SourceReturnIndexes: map[string][]int{"request-api": {0}}, TargetArgIndexes: map[string][]int{"sink": {3}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Paths) != 1 || len(result.Gaps) != 1 || result.Gaps[0].Code != basetypes.GapOpaqueValueFlow || result.Gaps[0].BreakpointNodeID != "shared-transform" {
		t.Fatalf("shared API result = %+v, want one callsite-bound path", result)
	}
	if result.Paths[0].ValueProof != basetypes.ValueProofCandidate {
		t.Fatal("structural argument-to-return path must remain a candidate")
	}
	want := []string{"request-api", "unsafe-value", "shared-transform", "unsafe-result", "sink"}
	if !slices.Equal(result.Paths[0].Nodes, want) {
		t.Fatalf("shared API path = %+v, want %+v", result.Paths[0].Nodes, want)
	}
}

func TestTaintCallContextPushesAndPopsNestedCallSites(t *testing.T) {
	state := pathState{node: "value", root: "value", path: Path{Nodes: []string{"value"}}, seen: map[string]struct{}{"value": {}}, source: taintSourceBinding{ID: "source", CarrierID: "value"}}
	edge := func(from, to string, kind basetypes.EdgeKind, line int) *basetypes.Edge {
		return &basetypes.Edge{From: from, To: to, Kind: kind, SourceFile: "main.go", Line: line, SourceCol: 4, Meta: map[string]any{basetypes.MetaCalleeTarget: to}}
	}
	step := func(current pathState, relation *basetypes.Edge) pathState {
		next := nextPathStates(current, []*basetypes.Edge{relation}, false, Policy{Profile: basetypes.FlowTaint}, &QueryResult{})
		if len(next) != 1 {
			t.Fatalf("transition %+v produced %d states", relation, len(next))
		}
		return next[0]
	}
	state = step(state, edge("value", "outer", basetypes.EdgeArgOf, 10))
	state = step(state, edge("outer", "inner", basetypes.EdgeArgOf, 20))
	if len(state.callFrames) != 2 {
		t.Fatalf("nested call context = %v, want two frames", state.callFrames)
	}
	if state.callFrames[0].Caller != "value" || state.callFrames[0].Callee != "outer" || state.callFrames[1].Callee != "inner" {
		t.Fatalf("nested call frames = %+v", state.callFrames)
	}
	innerReturn := edge("inner", "inner-result", basetypes.EdgeReturnsTo, 20)
	innerReturn.Meta[basetypes.MetaCalleeTarget] = "inner"
	state = step(state, innerReturn)
	outerReturn := edge("outer", "outer-result", basetypes.EdgeReturnsTo, 10)
	outerReturn.Meta[basetypes.MetaCalleeTarget] = "outer"
	state = step(state, outerReturn)
	if len(state.callFrames) != 0 {
		t.Fatalf("completed call context = %v, want empty stack", state.callFrames)
	}
}

func TestTaintProfileBindsGenericStructuredSourceReturn(t *testing.T) {
	ctx := context.Background()
	graph := graph_memory.New()
	for _, node := range []*basetypes.Node{
		{ID: "source-api", Kind: basetypes.KindFunction},
		{ID: "source-value", Kind: basetypes.KindLocal},
		{ID: "sink", Kind: basetypes.KindFunction},
	} {
		if err := graph.AddNodeContext(ctx, node); err != nil {
			t.Fatal(err)
		}
	}
	for _, edge := range []*basetypes.Edge{
		{From: "source-api", To: "source-value", Kind: basetypes.EdgeReturnsTo, SourceFile: "main.py", Line: 4, SourceCol: 8, Meta: map[string]any{basetypes.MetaReturnPosition: 0}},
		{From: "source-value", To: "sink", Kind: basetypes.EdgeArgOf, SourceFile: "main.py", Line: 5, SourceCol: 2, Meta: map[string]any{basetypes.MetaArgIndex: 2}},
	} {
		if err := graph.AddEdgeContext(ctx, edge); err != nil {
			t.Fatal(err)
		}
	}
	result, err := mustEngine(t, graph).QueryContext(ctx, QueryRequest{
		Starts: []string{"source-api"}, Targets: []string{"sink"},
		Policy: Policy{Profile: basetypes.FlowTaint, Budget: Budget{MaxDepth: 3}, SourceReturnIndexes: map[string][]int{"source-api": {0}}, TargetArgIndexes: map[string][]int{"sink": {2}}},
	})
	if err != nil || len(result.Paths) != 1 || len(result.Gaps) != 0 {
		t.Fatalf("generic structured source result=%+v error=%v", result, err)
	}
}

func TestTaintCarrierRejectsUnboundReadsAndWrites(t *testing.T) {
	state := pathState{source: taintSourceBinding{ID: "bound", CarrierID: "value"}}
	for _, kind := range []basetypes.EdgeKind{basetypes.EdgeReads, basetypes.EdgeWrites} {
		if taintTransitionAllowed(state, &basetypes.Edge{From: "value", To: "other", Kind: kind}, false, Policy{Profile: basetypes.FlowTaint}) {
			t.Fatalf("unbound %s was accepted as a post-binding taint carrier", kind)
		}
	}
}

// TestTaintReturnDoesNotExecuteSiblingCalls keeps returned values out of unrelated calls.
func TestTaintReturnDoesNotExecuteSiblingCalls(t *testing.T) {
	store := graph_memory.New()
	add := func(kind basetypes.NodeKind, name string) string {
		node := &basetypes.Node{Kind: kind, Name: name}
		node.ID = node.IdentityTarget().NativeNodeID()
		if err := store.AddNodeContext(t.Context(), node); err != nil {
			t.Fatal(err)
		}
		return node.ID
	}
	owner := add(basetypes.KindFunction, "owner")
	local := add(basetypes.KindLocal, "result")
	parameter := add(basetypes.KindParam, "result")
	callable := add(basetypes.KindClosure, "callback")
	call := &basetypes.Edge{From: owner, To: callable, Kind: basetypes.EdgeCalls}
	policy := Policy{Profile: basetypes.FlowTaint}
	consistency := newCallConsistency(newContextGraphView(store), policy)
	for _, test := range []struct {
		name     string
		previous *basetypes.Edge
		want     bool
	}{
		{"returned_value", &basetypes.Edge{From: local, To: owner, Kind: basetypes.EdgeValueFlow}, false},
		{"returned_parameter", &basetypes.Edge{From: parameter, To: owner, Kind: basetypes.EdgeValueFlow}, false},
		{"callable_value", &basetypes.Edge{From: callable, To: owner, Kind: basetypes.EdgeValueFlow}, true},
		{"unknown_kind", &basetypes.Edge{From: "unknown", To: owner, Kind: basetypes.EdgeValueFlow}, true},
		{"other_edge", &basetypes.Edge{From: local, To: owner, Kind: basetypes.EdgeArgOf}, true},
		{"missing_history", nil, true},
	} {
		t.Run(test.name, func(t *testing.T) {
			state := pathState{node: owner}
			if test.previous != nil {
				state.path.Edges = []*basetypes.Edge{test.previous}
			}
			edges := []*basetypes.Edge{call}
			siblingReturn, err := consistency.siblingReturn(t.Context(), state, edges, false)
			if err != nil {
				t.Fatal(err)
			}
			filtered, gaps := filterTaintBindingEdgesWithEvidence(state, edges, false, policy, siblingReturn)
			if got := len(filtered) > 0; got != test.want {
				t.Fatalf("allowed=%v, want %v", got, test.want)
			}
			if !test.want && (len(gaps) != 1 || gaps[0].Code != basetypes.GapValueDefinitionMissing) {
				t.Fatalf("missing incomplete evidence: %+v", gaps)
			}
		})
	}
}

// TestInternalSourceReturnIsCandidate retains missing caller context without verifying it.
func TestInternalSourceReturnIsCandidate(t *testing.T) {
	previous := &basetypes.Edge{From: "source", To: "callee", Kind: basetypes.EdgeReturnsTo, Meta: map[string]any{
		basetypes.MetaCallerCallable: "callee", basetypes.MetaCallSiteID: "inner", basetypes.MetaOccurrenceID: "inner.1",
	}}
	returned := &basetypes.Edge{From: "callee", To: "result", Kind: basetypes.EdgeReturnsTo, Meta: map[string]any{
		basetypes.MetaCalleeTarget: "callee", basetypes.MetaCallerCallable: "caller", basetypes.MetaCallSiteID: "outer", basetypes.MetaOccurrenceID: "outer.1",
	}}
	for _, test := range []struct {
		name     string
		previous *basetypes.Edge
		want     bool
	}{
		{"direct-return", previous, true},
		{"unrelated-return", &basetypes.Edge{From: "source", To: "callee", Kind: basetypes.EdgeReturnsTo, Meta: map[string]any{basetypes.MetaCallerCallable: "other"}}, false},
		{"other-edge", &basetypes.Edge{From: "source", To: "callee", Kind: basetypes.EdgeArgOf}, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			state := pathState{source: taintSourceBinding{ID: "source", CarrierID: "callee"}, path: Path{Edges: []*basetypes.Edge{test.previous}}}
			filtered, gaps := filterTaintBindingEdgesWithEvidence(state, []*basetypes.Edge{returned}, false, Policy{Profile: basetypes.FlowTaint}, false)
			if (len(filtered) != 0) != test.want {
				t.Fatalf("filtered=%v, want candidate=%v", filtered, test.want)
			}
			if len(gaps) != 1 || gaps[0].Code != gapCallSiteMissing {
				t.Fatalf("missing caller-context evidence: %+v", gaps)
			}
			if test.want && (filtered[0].Meta[basetypes.MetaValueProof] != basetypes.ValueProofCandidate || returned.Meta[basetypes.MetaCandidate] != nil) {
				t.Fatalf("candidate mutated persisted edge or lacks proof: %+v", filtered[0])
			}
		})
	}
}

func TestTaintProfileSeparatesKnownCallsitesFromRelevantConflicts(t *testing.T) {
	for _, test := range []struct {
		name           string
		returnCallSite string
		returnOccur    string
		wantConflict   bool
	}{
		{name: "different call site is unrelated", returnCallSite: "call-b", returnOccur: "occurrence-b"},
		{name: "same call site with different occurrence is a conflict", returnCallSite: "call-a", returnOccur: "occurrence-b", wantConflict: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			ctx := context.Background()
			graph := graph_memory.New()
			for _, id := range []string{"source", "value", "shared", "result", "sink"} {
				if err := graph.AddNodeContext(ctx, &basetypes.Node{ID: id, Kind: basetypes.KindFunction}); err != nil {
					t.Fatal(err)
				}
			}
			for _, edge := range []*basetypes.Edge{
				{From: "source", To: "value", Kind: basetypes.EdgeReturnsTo, SourceFile: "main.go", Line: 1, SourceCol: 1, Meta: map[string]any{basetypes.MetaReturnPosition: 0}},
				{From: "value", To: "shared", Kind: basetypes.EdgeArgOf, Meta: map[string]any{basetypes.MetaCallSiteID: "call-a", basetypes.MetaOccurrenceID: "occurrence-a", basetypes.MetaArgIndex: 1}},
				{From: "shared", To: "result", Kind: basetypes.EdgeReturnsTo, Meta: map[string]any{basetypes.MetaCallSiteID: test.returnCallSite, basetypes.MetaOccurrenceID: test.returnOccur, basetypes.MetaReturnPosition: 0}},
				{From: "result", To: "sink", Kind: basetypes.EdgeArgOf, Meta: map[string]any{basetypes.MetaCallSiteID: "sink-call", basetypes.MetaArgIndex: 1}},
			} {
				if err := graph.AddEdgeContext(ctx, edge); err != nil {
					t.Fatal(err)
				}
			}
			result, err := mustEngine(t, graph).QueryContext(ctx, QueryRequest{
				Starts: []string{"source"}, Targets: []string{"sink"},
				Policy: Policy{Profile: basetypes.FlowTaint, Budget: Budget{MaxDepth: 5}, SourceReturnIndexes: map[string][]int{"source": {0}}, TargetArgIndexes: map[string][]int{"sink": {0}}},
			})
			if err != nil || len(result.Paths) != 0 || hasGapCode(result.Gaps, gapCallSiteConflict) != test.wantConflict {
				t.Fatalf("callsite conflict result=%+v error=%v", result, err)
			}
		})
	}
}

// TestReverseReturnWithoutCallsiteKeepsCallerOwnership isolates incomplete return bindings.
func TestReverseReturnWithoutCallsiteKeepsCallerOwnership(t *testing.T) {
	for _, kind := range []basetypes.EdgeKind{basetypes.EdgeArgOf, basetypes.EdgeCalls} {
		t.Run(string(kind), func(t *testing.T) {
			ctx := context.Background()
			g := graph_memory.New()
			for _, id := range []string{"actual", "foreign", "shared", "result", "sink"} {
				if err := g.AddNodeContext(ctx, &basetypes.Node{ID: id, Kind: basetypes.KindFunction}); err != nil {
					t.Fatal(err)
				}
			}
			edges := []*basetypes.Edge{
				{From: "actual", To: "shared", Kind: kind, Meta: map[string]any{basetypes.MetaCallerCallable: "actual", basetypes.MetaCallSiteID: "actual-site", basetypes.MetaArgIndex: 1}},
				{From: "foreign", To: "shared", Kind: kind, Meta: map[string]any{basetypes.MetaCallerCallable: "foreign", basetypes.MetaCallSiteID: "foreign-site", basetypes.MetaArgIndex: 1}},
				{From: "shared", To: "result", Kind: basetypes.EdgeReturnsTo, Meta: map[string]any{basetypes.MetaCallerCallable: "actual", basetypes.MetaReturnPosition: 0}},
				{From: "result", To: "sink", Kind: basetypes.EdgeArgOf, Meta: map[string]any{basetypes.MetaCallerCallable: "actual", basetypes.MetaCallSiteID: "sink-site", basetypes.MetaArgIndex: 1}},
			}
			for _, edge := range edges {
				if err := g.AddEdgeContext(ctx, edge); err != nil {
					t.Fatal(err)
				}
			}
			result, err := mustEngine(t, g).QueryContext(ctx, QueryRequest{Starts: []string{"sink"}, Direction: querypolicy.DirectionReverse,
				Policy: Policy{Profile: basetypes.FlowTaint, Budget: Budget{MaxDepth: 6}, ReturnMode: querypolicy.ReturnTopPaths}})
			if err != nil {
				t.Fatal(err)
			}
			want := []string{"actual", "shared", "result", "sink"}
			if len(result.Paths) != 1 || !slices.Equal(result.Paths[0].Nodes, want) {
				t.Fatalf("paths = %+v, want caller-bound %v", result.Paths, want)
			}
		})
	}
}

func TestTaintCallFrameRejectsOccurrenceAndCalleeMismatch(t *testing.T) {
	argument := &basetypes.Edge{From: "value", To: "callee", Kind: basetypes.EdgeArgOf, Meta: map[string]any{
		basetypes.MetaCallSiteID: "call", basetypes.MetaOccurrenceID: "call-occurrence", basetypes.MetaArgIndex: 3, basetypes.MetaCallerCallable: "caller",
	}}
	fact := basetypes.DataflowFactFromEdge(argument)
	frame, ok := callFrameFromEdge("caller", argument, fact, Policy{SourceReturnIndexes: map[string][]int{"callee": {0}}})
	if !ok || frame.Caller != "caller" || frame.Callee != "callee" || !frame.HasArgumentSlot || frame.ArgumentSlot != 3 {
		t.Fatalf("call frame = %+v, ok=%t", frame, ok)
	}
	wrongOccurrence := &basetypes.Edge{From: "callee", To: "result", Kind: basetypes.EdgeReturnsTo, Meta: map[string]any{
		basetypes.MetaCallSiteID: "call", basetypes.MetaOccurrenceID: "other-occurrence", basetypes.MetaReturnPosition: 0, basetypes.MetaCallerCallable: "caller",
	}}
	if frame.matchesReturn(wrongOccurrence, basetypes.DataflowFactFromEdge(wrongOccurrence)) {
		t.Fatal("call frame accepted a different occurrence")
	}
	wrongCallee := &basetypes.Edge{From: "other-callee", To: "result", Kind: basetypes.EdgeReturnsTo, Meta: map[string]any{
		basetypes.MetaCallSiteID: "call", basetypes.MetaOccurrenceID: "call-occurrence", basetypes.MetaReturnPosition: 0, basetypes.MetaCallerCallable: "caller",
	}}
	if frame.matchesReturn(wrongCallee, basetypes.DataflowFactFromEdge(wrongCallee)) {
		t.Fatal("call frame accepted a different callee")
	}
	wrongSlot := &basetypes.Edge{From: "callee", To: "result", Kind: basetypes.EdgeReturnsTo, Meta: map[string]any{
		basetypes.MetaCallSiteID: "call", basetypes.MetaOccurrenceID: "call-occurrence", basetypes.MetaReturnPosition: 1, basetypes.MetaCallerCallable: "caller",
	}}
	if frame.matchesReturn(wrongSlot, basetypes.DataflowFactFromEdge(wrongSlot)) {
		t.Fatal("call frame accepted a different return slot")
	}
	wrongCaller := &basetypes.Edge{From: "callee", To: "result", Kind: basetypes.EdgeReturnsTo, Meta: map[string]any{
		basetypes.MetaCallSiteID: "call", basetypes.MetaOccurrenceID: "call-occurrence", basetypes.MetaReturnPosition: 0, basetypes.MetaCallerCallable: "other-caller",
	}}
	if frame.matchesReturn(wrongCaller, basetypes.DataflowFactFromEdge(wrongCaller)) {
		t.Fatal("call frame accepted a different caller callable")
	}
}

func TestTaintCallFrameDistinguishesKnownAndUnknownReturnSlots(t *testing.T) {
	frame := taintCallFrame{Caller: "caller", Callee: "callee", ReturnSlots: []int{0}}
	state := pathState{root: "sink", node: "callee", depth: 1, callFrames: []taintCallFrame{frame}}
	for _, test := range []struct {
		name    string
		meta    map[string]any
		wantGap bool
	}{
		{name: "known mismatch", meta: map[string]any{basetypes.MetaReturnPosition: 1}},
		{name: "unknown slot", wantGap: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			edge := &basetypes.Edge{From: "value", To: "callee", Kind: basetypes.EdgeValueFlow, Meta: test.meta}
			filtered, gaps := filterTaintBindingEdges(state, []*basetypes.Edge{edge}, true, Policy{Profile: basetypes.FlowTaint})
			if len(filtered) != 0 || containsString(gaps, gapSlotConflict) != test.wantGap {
				t.Fatalf("filtered=%+v gaps=%v, want slot gap=%t", filtered, gaps, test.wantGap)
			}
		})
	}
}

func TestTaintStateIdentityKeepsRecursiveFramesDistinct(t *testing.T) {
	first := taintCallFrame{Caller: "recursive", Callee: "recursive", CallSiteID: "recursive-call", OccurrenceID: "occ"}
	one := taintStateIdentity("recursive", []taintCallFrame{first}, basetypes.FrameworkBinding{})
	two := taintStateIdentity("recursive", []taintCallFrame{first, first}, basetypes.FrameworkBinding{})
	if one == two {
		t.Fatal("recursive stack depth collapsed into node-only identity")
	}
}

func TestTaintAsyncAndCallbackTransitionsBecomeGaps(t *testing.T) {
	state := pathState{source: taintSourceBinding{ID: "bound", CarrierID: "value"}}
	async := &basetypes.Edge{From: "value", To: "worker", Kind: basetypes.EdgeArgOf, Meta: map[string]any{
		basetypes.MetaMode: basetypes.MetaModeGoroutine, basetypes.MetaCallSiteID: "async-call", basetypes.MetaArgIndex: 1,
	}}
	filtered, gaps := filterTaintBindingEdges(state, []*basetypes.Edge{async}, false, Policy{Profile: basetypes.FlowTaint})
	if len(filtered) != 0 || !containsString(gaps, gapAsyncContextUnsupported) {
		t.Fatalf("async transition filtered=%v gaps=%v", filtered, gaps)
	}
	capture := &basetypes.Edge{From: "value", To: "closure", Kind: basetypes.EdgeCaptures}
	filtered, gaps = filterTaintBindingEdges(state, []*basetypes.Edge{capture}, false, Policy{Profile: basetypes.FlowTaint})
	if len(filtered) != 0 || !containsString(gaps, basetypes.GapCallbackContextUnsupported) {
		t.Fatalf("callback transition filtered=%v gaps=%v", filtered, gaps)
	}
	spawn := &basetypes.Edge{From: "value", To: "worker", Kind: basetypes.EdgeSpawns}
	filtered, gaps = filterTaintBindingEdges(state, []*basetypes.Edge{spawn}, false, Policy{Profile: basetypes.FlowTaint})
	if len(filtered) != 0 || !containsString(gaps, gapAsyncContextUnsupported) {
		t.Fatalf("spawn transition filtered=%v gaps=%v", filtered, gaps)
	}
	callback := &basetypes.Edge{From: "value", To: "callback", Kind: basetypes.EdgeArgOf, Vias: []string{basetypes.ViaCallbackCandidate}}
	filtered, gaps = filterTaintBindingEdges(state, []*basetypes.Edge{callback}, false, Policy{Profile: basetypes.FlowTaint})
	if len(filtered) != 0 || !containsString(gaps, basetypes.GapCallbackContextUnsupported) {
		t.Fatalf("callback candidate filtered=%v gaps=%v", filtered, gaps)
	}
}

func TestTaintReadsWritesRequireMemoryBinding(t *testing.T) {
	state := pathState{root: "source", node: "carrier", source: taintSourceBinding{ID: "binding", CarrierID: "carrier"}}
	for _, kind := range []basetypes.EdgeKind{basetypes.EdgeReads, basetypes.EdgeWrites} {
		edges, gaps := filterTaintBindingEdges(state, []*basetypes.Edge{{From: "carrier", To: "field", Kind: kind}}, false, Policy{Profile: basetypes.FlowTaint})
		if len(edges) != 0 || !containsString(gaps, analysiscontract.GapAccessValueFlowUnproven) {
			t.Fatalf("%s edges=%+v gaps=%v", kind, edges, gaps)
		}
	}
}

func TestBindingGapsRetainDistinctEdges(t *testing.T) {
	edges := []*basetypes.Edge{
		{From: "carrier", To: "field", Kind: basetypes.EdgeReads, SourceFile: "a.go", Line: 4, SourceCol: 2},
		{From: "carrier", To: "field", Kind: basetypes.EdgeReads, SourceFile: "a.go", Line: 4, SourceCol: 8},
	}
	_, evidence := filterTaintBindingEdgesWithEvidence(pathState{root: "source", node: "carrier"}, edges, false, Policy{Profile: basetypes.FlowTaint}, false)
	var gaps []QueryGap
	for _, item := range evidence {
		gaps = appendQueryGap(gaps, QueryGap{Code: item.Code, From: "source", BreakpointNodeID: "carrier", BoundaryEdge: item.Edge})
	}
	if len(gaps) != 2 || gaps[0].BoundaryEdge.SourceCol == gaps[1].BoundaryEdge.SourceCol {
		t.Fatalf("distinct access boundaries lost: %+v", gaps)
	}
}

func TestMultiEndpointNoPathHasQueryScope(t *testing.T) {
	ctx := context.Background()
	graph := graph_memory.New()
	for _, id := range []string{"source1", "source2", "sink"} {
		if err := graph.AddNodeContext(ctx, &basetypes.Node{ID: id}); err != nil {
			t.Fatal(err)
		}
	}
	result, err := mustEngine(t, graph).QueryContext(ctx, QueryRequest{Starts: []string{"source1", "source2"}, Targets: []string{"sink"}, Policy: Policy{Profile: basetypes.FlowTaint, Budget: Budget{MaxDepth: 3}}})
	if err != nil {
		t.Fatal(err)
	}
	for _, gap := range result.Gaps {
		if gap.Code == graphquery.GapNoPath {
			if gap.Scope != analysiscontract.GapScopeQuery || gap.From != "" || gap.To != "" {
				t.Fatalf("multi-endpoint gap has misleading scope: %+v", gap)
			}
			return
		}
	}
	t.Fatalf("no-path gap missing: %+v", result.Gaps)
}

func TestTruncationGapHasQueryScope(t *testing.T) {
	ctx := context.Background()
	graph := graph_memory.New()
	for _, id := range []string{"a", "b"} {
		if err := graph.AddNodeContext(ctx, &basetypes.Node{ID: id}); err != nil {
			t.Fatal(err)
		}
	}
	result, err := mustEngine(t, graph).QueryContext(ctx, QueryRequest{Starts: []string{"a", "b"}, Policy: Policy{Profile: basetypes.FlowTaint, Budget: Budget{MaxStates: 1, MaxDepth: 3}}})
	if err != nil || !result.Truncated {
		t.Fatalf("result=%+v error=%v", result, err)
	}
	for _, gap := range result.Gaps {
		if gap.Truncated {
			if gap.Scope != analysiscontract.GapScopeQuery || gap.From != "" || gap.To != "" {
				t.Fatalf("truncation attributed to one endpoint: %+v", gap)
			}
			return
		}
	}
	t.Fatalf("truncation gap missing: %+v", result.Gaps)
}

// TestReverseTaintMemoryBinding preserves memory gaps for sink-only queries.
func TestReverseTaintMemoryBinding(t *testing.T) {
	for _, test := range []struct {
		name string
		meta map[string]any
		want string
	}{
		{name: "memory", want: analysiscontract.GapAccessValueFlowUnproven},
		{name: "field", meta: map[string]any{basetypes.MetaMemoryLocation: "object", basetypes.MetaCallerCallable: "handler", basetypes.MetaFieldPath: ""}, want: gapFieldBindingMissing},
		{name: "container", meta: map[string]any{basetypes.MetaMemoryLocation: "object", basetypes.MetaCallerCallable: "handler", basetypes.MetaContainerKey: ""}, want: gapContainerBindingMissing},
		{name: "bound location lacks value", meta: map[string]any{basetypes.MetaMemoryLocation: "object", basetypes.MetaCallerCallable: "handler", basetypes.MetaFieldPath: "field"}, want: analysiscontract.GapAccessValueFlowUnproven},
	} {
		t.Run(test.name, func(t *testing.T) {
			edge := &basetypes.Edge{From: "value", To: "field", Kind: basetypes.EdgeReads, Meta: test.meta}
			edges, gaps := filterTaintBindingEdges(pathState{root: "sink", node: "field", depth: 1}, []*basetypes.Edge{edge}, true, Policy{Profile: basetypes.FlowTaint})
			if len(edges) != 0 || len(gaps) != 1 || gaps[0] != test.want {
				t.Fatalf("edges=%v gaps=%v, want %s", edges, gaps, test.want)
			}
		})
	}
}

func TestTaintBoundMemoryLocationDoesNotProveValue(t *testing.T) {
	state := pathState{root: "source", node: "carrier", source: taintSourceBinding{ID: "binding", CarrierID: "carrier"}}
	edge := &basetypes.Edge{From: "carrier", To: "field", Kind: basetypes.EdgeReads, Meta: map[string]any{
		basetypes.MetaMemoryLocation: "heap:object-1",
		basetypes.MetaFieldPath:      "host",
		basetypes.MetaCallerCallable: "handler",
	}}
	filtered, gaps := filterTaintBindingEdges(state, []*basetypes.Edge{edge}, false, Policy{Profile: basetypes.FlowTaint})
	if len(filtered) != 0 || len(gaps) != 1 || gaps[0] != analysiscontract.GapAccessValueFlowUnproven {
		t.Fatalf("bound memory edge=%+v gaps=%v", filtered, gaps)
	}
	if taintTransitionAllowed(state, edge, false, Policy{Profile: basetypes.FlowTaint}) {
		t.Fatal("bound memory access was accepted without a value binding")
	}
}

// TestTaintAccessWithoutValueBindingReportsGap verifies pair and one-sided traversal.
func TestTaintAccessWithoutValueBindingReportsGap(t *testing.T) {
	for _, test := range []struct {
		name      string
		direction querypolicy.Direction
		targets   []string
	}{
		{name: "pair", targets: []string{"location"}},
		{name: "forward neighborhood"},
		{name: "reverse neighborhood", direction: querypolicy.DirectionReverse},
	} {
		t.Run(test.name, func(t *testing.T) {
			ctx := context.Background()
			graph := graph_memory.New()
			for _, node := range []*basetypes.Node{{ID: "owner", Kind: basetypes.KindFunction}, {ID: "location", Kind: basetypes.KindField}} {
				if err := graph.AddNodeContext(ctx, node); err != nil {
					t.Fatal(err)
				}
			}
			edge := &basetypes.Edge{From: "owner", To: "location", Kind: basetypes.EdgeWrites, Meta: map[string]any{
				basetypes.MetaMemoryLocation: "object", basetypes.MetaCallerCallable: "owner", basetypes.MetaFieldPath: "field",
			}}
			if err := graph.AddEdgeContext(ctx, edge); err != nil {
				t.Fatal(err)
			}
			root := "owner"
			if test.direction == querypolicy.DirectionReverse {
				root = "location"
			}
			result, err := mustEngine(t, graph).QueryContext(ctx, QueryRequest{Starts: []string{root}, Targets: test.targets, Direction: test.direction, Policy: Policy{Profile: basetypes.FlowTaint, Budget: Budget{MaxDepth: 3}}})
			if err != nil || len(result.Paths) != 0 || !hasGapCode(result.Gaps, analysiscontract.GapAccessValueFlowUnproven) {
				t.Fatalf("result=%+v error=%v", result, err)
			}
		})
	}
}

// TestMemoryBindingGapPreservesOtherTarget ensures one valid pair cannot hide another pair's gap.
func TestMemoryBindingGapPreservesOtherTarget(t *testing.T) {
	gap := QueryGap{Code: gapMemoryBindingMissing, From: "source", BreakpointNodeID: "branch"}
	gaps := appendQueryGap(nil, gap)
	gaps = appendQueryGap(gaps, gap)
	gaps = appendQueryGap(gaps, QueryGap{Code: gap.Code, From: gap.From, BreakpointNodeID: "other"})
	if len(gaps) != 2 || gaps[0].To != "" || gaps[0].BreakpointNodeID != "branch" {
		t.Fatalf("gaps=%+v", gaps)
	}
}

func TestTaintMemoryFieldAndContainerGapsAreSpecific(t *testing.T) {
	state := pathState{root: "source", node: "carrier", source: taintSourceBinding{ID: "binding", CarrierID: "carrier"}}
	for _, test := range []struct {
		name string
		meta map[string]any
		want string
	}{
		{name: "field", meta: map[string]any{basetypes.MetaMemoryLocation: "heap:object-1", basetypes.MetaCallerCallable: "handler", basetypes.MetaFieldPath: ""}, want: gapFieldBindingMissing},
		{name: "container", meta: map[string]any{basetypes.MetaMemoryLocation: "heap:object-1", basetypes.MetaCallerCallable: "handler", basetypes.MetaContainerKey: ""}, want: gapContainerBindingMissing},
		{name: "malformed field", meta: map[string]any{basetypes.MetaMemoryLocation: "heap:object-1", basetypes.MetaCallerCallable: "handler", basetypes.MetaFieldPath: []string{"host"}}, want: gapFieldBindingMissing},
		{name: "malformed container", meta: map[string]any{basetypes.MetaMemoryLocation: "heap:object-1", basetypes.MetaCallerCallable: "handler", basetypes.MetaContainerKey: 1}, want: gapContainerBindingMissing},
		{name: "field and missing container", meta: map[string]any{basetypes.MetaMemoryLocation: "heap:object-1", basetypes.MetaCallerCallable: "handler", basetypes.MetaFieldPath: "host", basetypes.MetaContainerKey: ""}, want: gapContainerBindingMissing},
	} {
		t.Run(test.name, func(t *testing.T) {
			edges, gaps := filterTaintBindingEdges(state, []*basetypes.Edge{{From: "carrier", To: "field", Kind: basetypes.EdgeReads, Meta: test.meta}}, false, Policy{Profile: basetypes.FlowTaint})
			if len(edges) != 0 || !containsString(gaps, test.want) {
				t.Fatalf("edges=%+v gaps=%v, want %s", edges, gaps, test.want)
			}
		})
	}
}

func TestFrameworkSourceBindingRequiresRuntimeEntryOwnership(t *testing.T) {
	framework := basetypes.FrameworkBinding{
		Kind: basetypes.FrameworkBindingRoute, SourceContractID: "route", RuntimeEntryID: "handler",
		TargetCallableID: "handler", Status: basetypes.FrameworkBindingAuthoritative,
	}
	state := pathState{root: "route", framework: framework}
	matching := &basetypes.Edge{From: "request.Get", To: "value", Kind: basetypes.EdgeReturnsTo, Meta: map[string]any{
		basetypes.MetaSemanticCategory: "query_get", basetypes.MetaCallerCallable: "handler", basetypes.MetaCallSiteID: "get", basetypes.MetaReturnPosition: 0,
	}}
	if _, ok := sourceBindingForState(state, matching, Policy{Profile: basetypes.FlowTaint}); !ok {
		t.Fatal("matching handler request value was not bound")
	}
	matching.Meta[basetypes.MetaCallerCallable] = "other-handler"
	if _, ok := sourceBindingForState(state, matching, Policy{Profile: basetypes.FlowTaint}); ok {
		t.Fatal("request value from another handler was bound to the route")
	}
}

func TestTaintProfileExcludesKnownSourceAndSinkSlotMismatches(t *testing.T) {
	ctx := context.Background()
	graph := graph_memory.New()
	for _, id := range []string{"source", "value", "sink"} {
		if err := graph.AddNodeContext(ctx, &basetypes.Node{ID: id, Kind: basetypes.KindFunction}); err != nil {
			t.Fatal(err)
		}
	}
	for _, edge := range []*basetypes.Edge{
		{From: "source", To: "value", Kind: basetypes.EdgeReturnsTo, SourceFile: "main.go", Line: 1, Meta: map[string]any{basetypes.MetaReturnPosition: 1, basetypes.MetaCallSiteID: "source-call"}},
		{From: "value", To: "sink", Kind: basetypes.EdgeArgOf, SourceFile: "main.go", Line: 2, Meta: map[string]any{basetypes.MetaArgIndex: 1, basetypes.MetaCallSiteID: "sink-call"}},
	} {
		if err := graph.AddEdgeContext(ctx, edge); err != nil {
			t.Fatal(err)
		}
	}
	engine := mustEngine(t, graph)
	sourceConflict, err := engine.QueryContext(ctx, QueryRequest{
		Starts: []string{"source"}, Targets: []string{"sink"},
		Policy: Policy{Profile: basetypes.FlowTaint, Budget: Budget{MaxDepth: 3}, SourceReturnIndexes: map[string][]int{"source": {0}}, TargetArgIndexes: map[string][]int{"sink": {0}}},
	})
	if err != nil || len(sourceConflict.Paths) != 0 || hasGapCode(sourceConflict.Gaps, gapSlotConflict) {
		t.Fatalf("known source slot mismatch result=%+v error=%v", sourceConflict, err)
	}
	sinkConflict, err := engine.QueryContext(ctx, QueryRequest{
		Starts: []string{"source"}, Targets: []string{"sink"},
		Policy: Policy{Profile: basetypes.FlowTaint, Budget: Budget{MaxDepth: 3}, SourceReturnIndexes: map[string][]int{"source": {1}}, TargetArgIndexes: map[string][]int{"sink": {2}}},
	})
	if err != nil || len(sinkConflict.Paths) != 0 || hasGapCode(sinkConflict.Gaps, gapSlotConflict) {
		t.Fatalf("known sink slot mismatch result=%+v error=%v", sinkConflict, err)
	}
}

func TestTargetArgumentAcceptsOnlyCallsiteBoundCompatibleUnresolvedTarget(t *testing.T) {
	arity := basetypes.ExactArity(2)
	target := basetypes.ToNode{NodeKind: basetypes.KindMethod, Name: "QueryContext", PkgName: "database/sql", TypeName: "DB",
		Language: basetypes.LanguageGo, ScopeID: "scope", ArgCount: &arity, IsResolved: true}.ToNodeID()
	unresolved := basetypes.ToNode{NodeKind: basetypes.KindMethod, Name: "QueryContext", PkgName: "database/sql", TypeName: "DB",
		Language: basetypes.LanguageGo, ScopeID: "scope", ArgCount: &arity}.ToNodeID()
	base := &basetypes.Edge{From: "query", To: unresolved, Kind: basetypes.EdgeArgOf, SourceFile: "handler.go", Line: 22, SourceCol: 18,
		Meta: map[string]any{basetypes.MetaCalleeTarget: unresolved, basetypes.MetaCallerCallable: "handler", basetypes.MetaCallSiteID: "query-call",
			basetypes.MetaOccurrenceID: "query-occurrence", basetypes.MetaArgIndex: 2}}
	constraints := map[string][]int{target: {2}}

	if matches, known := targetArgumentEdgeState(base, target, constraints); !matches || !known {
		t.Fatalf("complete compatible argument = (%v, %v), want (true, true)", matches, known)
	}
	missingSite := *base
	missingSite.Meta = CloneQueryMeta(base.Meta)
	delete(missingSite.Meta, basetypes.MetaCallSiteID)
	if matches, known := targetArgumentEdgeState(&missingSite, target, constraints); matches || known || !targetArgumentCallSiteMissing(&missingSite, target) {
		t.Fatalf("missing callsite argument = (%v, %v), missing=%v; want an explicit callsite gap", matches, known, targetArgumentCallSiteMissing(&missingSite, target))
	}

	wrongTarget := *base
	wrongTarget.To = basetypes.ToNode{NodeKind: basetypes.KindMethod, Name: "QueryContext", PkgName: "example/other", TypeName: "DB",
		Language: basetypes.LanguageGo, ScopeID: "scope", ArgCount: &arity}.ToNodeID()
	if matches, known := targetArgumentEdgeState(&wrongTarget, target, constraints); matches || !known {
		t.Fatalf("incompatible target argument = (%v, %v), want (false, true)", matches, known)
	}

	wrongSlot := *base
	wrongSlot.Meta = CloneQueryMeta(base.Meta)
	wrongSlot.Meta[basetypes.MetaArgIndex] = 1
	if matches, known := targetArgumentEdgeState(&wrongSlot, target, constraints); matches || !known {
		t.Fatalf("wrong argument slot = (%v, %v), want (false, true)", matches, known)
	}
}

func TestTaintProfileReportsUnknownSourceAndSinkSlots(t *testing.T) {
	newResult := func(t *testing.T, sourceHasSlot, sinkHasSlot bool) (QueryResult, error) {
		t.Helper()
		ctx := context.Background()
		graph := graph_memory.New()
		for _, id := range []string{"source", "value", "sink"} {
			if err := graph.AddNodeContext(ctx, &basetypes.Node{ID: id, Kind: basetypes.KindFunction}); err != nil {
				return QueryResult{}, err
			}
		}
		sourceMeta := map[string]any{basetypes.MetaCallSiteID: "source-call"}
		sinkMeta := map[string]any{basetypes.MetaCallSiteID: "sink-call"}
		if sourceHasSlot {
			sourceMeta[basetypes.MetaReturnPosition] = 0
		}
		if sinkHasSlot {
			sinkMeta[basetypes.MetaArgIndex] = 0
		}
		for _, edge := range []*basetypes.Edge{
			{From: "source", To: "value", Kind: basetypes.EdgeReturnsTo, SourceFile: "main.go", Line: 1, Meta: sourceMeta},
			{From: "value", To: "sink", Kind: basetypes.EdgeArgOf, SourceFile: "main.go", Line: 2, Meta: sinkMeta},
		} {
			if err := graph.AddEdgeContext(ctx, edge); err != nil {
				return QueryResult{}, err
			}
		}
		engine := mustEngine(t, graph)
		return engine.QueryContext(ctx, QueryRequest{
			Starts: []string{"source"}, Targets: []string{"sink"},
			Policy: Policy{Profile: basetypes.FlowTaint, Budget: Budget{MaxDepth: 3}, SourceReturnIndexes: map[string][]int{"source": {0}}, TargetArgIndexes: map[string][]int{"sink": {0}}},
		})
	}
	for _, test := range []struct {
		name          string
		sourceHasSlot bool
		sinkHasSlot   bool
	}{
		{name: "source return slot missing", sinkHasSlot: true},
		{name: "sink argument slot missing", sourceHasSlot: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			result, err := newResult(t, test.sourceHasSlot, test.sinkHasSlot)
			if err != nil || len(result.Paths) != 0 || !hasGapCode(result.Gaps, gapSlotConflict) {
				t.Fatalf("unknown slot result=%+v error=%v", result, err)
			}
		})
	}
}

func TestTaintReverseUsesForwardBindingSemantics(t *testing.T) {
	ctx := context.Background()
	graph := graph_memory.New()
	for _, id := range []string{"source", "value", "sink"} {
		if err := graph.AddNodeContext(ctx, &basetypes.Node{ID: id, Kind: basetypes.KindFunction}); err != nil {
			t.Fatal(err)
		}
	}
	for _, edge := range []*basetypes.Edge{
		{From: "source", To: "value", Kind: basetypes.EdgeReturnsTo, SourceFile: "main.go", Line: 1, Meta: map[string]any{basetypes.MetaReturnPosition: 0}},
		{From: "value", To: "sink", Kind: basetypes.EdgeArgOf, SourceFile: "main.go", Line: 2, Meta: map[string]any{basetypes.MetaArgIndex: 3}},
	} {
		if err := graph.AddEdgeContext(ctx, edge); err != nil {
			t.Fatal(err)
		}
	}
	policy := Policy{Profile: basetypes.FlowTaint, Budget: Budget{MaxDepth: 3}, SourceReturnIndexes: map[string][]int{"source": {0}}, TargetArgIndexes: map[string][]int{"sink": {3}}}
	engine := mustEngine(t, graph)
	forward, err := engine.QueryContext(ctx, QueryRequest{Starts: []string{"source"}, Targets: []string{"sink"}, Policy: policy})
	if err != nil {
		t.Fatal(err)
	}
	reverse, err := engine.QueryContext(ctx, QueryRequest{Starts: []string{"sink"}, Targets: []string{"source"}, Direction: querypolicy.DirectionReverse, Policy: policy})
	if err != nil || len(forward.Paths) != 1 || len(reverse.Paths) != 1 {
		t.Fatalf("forward=%+v reverse=%+v error=%v", forward, reverse, err)
	}
	forwardKey, err := pathKey(forward.Paths[0])
	if err != nil {
		t.Fatal(err)
	}
	reverseKey, err := pathKey(reverse.Paths[0])
	if err != nil || forwardKey != reverseKey {
		t.Fatalf("forward key=%q reverse key=%q error=%v", forwardKey, reverseKey, err)
	}
}

func TestTaintReverseWithoutSourceExploresFromSink(t *testing.T) {
	ctx := context.Background()
	graph := graph_memory.New()
	for _, id := range []string{"source", "value", "sink"} {
		if err := graph.AddNodeContext(ctx, &basetypes.Node{ID: id, Kind: basetypes.KindFunction}); err != nil {
			t.Fatal(err)
		}
	}
	for _, edge := range []*basetypes.Edge{
		{From: "source", To: "value", Kind: basetypes.EdgeReturnsTo, Meta: map[string]any{basetypes.MetaReturnPosition: 0}},
		{From: "value", To: "sink", Kind: basetypes.EdgeArgOf, Meta: map[string]any{basetypes.MetaArgIndex: 3}},
	} {
		if err := graph.AddEdgeContext(ctx, edge); err != nil {
			t.Fatal(err)
		}
	}
	result, err := mustEngine(t, graph).QueryContext(ctx, QueryRequest{
		Starts: []string{"sink"}, Direction: querypolicy.DirectionReverse,
		Policy: Policy{Profile: basetypes.FlowTaint, Budget: Budget{MaxDepth: 3}, TargetArgIndexes: map[string][]int{"sink": {3}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Paths) != 1 || len(result.Paths[0].Nodes) != 3 || result.Paths[0].Nodes[0] != "source" || result.Paths[0].Nodes[1] != "value" || result.Paths[0].Nodes[2] != "sink" || len(result.Paths[0].Edges) != 2 || result.Paths[0].Edges[0].Kind != basetypes.EdgeReturnsTo || result.Paths[0].Edges[1].Kind != basetypes.EdgeArgOf {
		t.Fatalf("sink-only reverse paths = %+v", result.Paths)
	}
}

func TestTaintReversePreservesCallSiteValueChain(t *testing.T) {
	ctx := context.Background()
	graph := graph_memory.New()
	route := &basetypes.Node{Kind: basetypes.KindContract, Name: "http::GET::/unsafe/dig", QualName: "http::GET::/unsafe/dig", FilePath: "router.go", StartLine: 21, Meta: map[string]any{basetypes.MetaContractType: basetypes.ContractHTTP}}
	handler := &basetypes.Node{Kind: basetypes.KindFunction, Name: "DigHost", QualName: "unsafe.DigHost", FilePath: "handler.go", StartLine: 10}
	requestAPI := &basetypes.Node{Kind: basetypes.KindMethod, Name: "GetQuery", QualName: "gin.Context.GetQuery"}
	host := &basetypes.Node{Kind: basetypes.KindLocal, Name: "host", QualName: "unsafe.host", FilePath: "handler.go", StartLine: 11}
	format := &basetypes.Node{Kind: basetypes.KindFunction, Name: "Sprintf", QualName: "fmt.Sprintf"}
	command := &basetypes.Node{Kind: basetypes.KindLocal, Name: "cmd", QualName: "unsafe.cmd", FilePath: "handler.go", StartLine: 18}
	sink := &basetypes.Node{Kind: basetypes.KindFunction, Name: "Command", QualName: "os/exec.Command"}
	nodes := []*basetypes.Node{route, handler, requestAPI, host, format, command, sink}
	format.InitNodeID()
	// Unrelated handlers share the formatter symbol, but not its invocation.
	for _, name := range []string{"BadTemplate1", "BadTemplate2"} {
		sibling := &basetypes.Node{Kind: basetypes.KindFunction, Name: name, QualName: "unsafe." + name, FilePath: "ssti.go", StartLine: 16}
		sibling.InitNodeID()
		if err := graph.AddNodeContext(ctx, sibling); err != nil {
			t.Fatal(err)
		}
		if err := graph.AddEdgeContext(ctx, &basetypes.Edge{From: sibling.ID, To: format.ID, Kind: basetypes.EdgeCalls, SourceFile: "ssti.go", Line: 17, Meta: map[string]any{basetypes.MetaCallerCallable: sibling.ID, basetypes.MetaCallSiteID: name + "-format"}}); err != nil {
			t.Fatal(err)
		}
	}
	for _, node := range nodes {
		node.InitNodeID()
		if err := graph.AddNodeContext(ctx, node); err != nil {
			t.Fatal(err)
		}
	}
	edges := []*basetypes.Edge{
		{From: handler.ID, To: sink.ID, Kind: basetypes.EdgeCalls},
		{From: handler.ID, To: route.ID, Kind: basetypes.EdgeProvides, Meta: authoritativeRouteMeta(route.ID, handler.ID)},
		{From: handler.ID, To: requestAPI.ID, Kind: basetypes.EdgeCalls},
		{From: requestAPI.ID, To: host.ID, Kind: basetypes.EdgeReturnsTo, Meta: map[string]any{
			basetypes.MetaSemanticCategory: "query_get", basetypes.MetaReturnPosition: 0, basetypes.MetaCallerCallable: handler.ID, basetypes.MetaCallSiteID: "query-call",
		}},
		{From: host.ID, To: format.ID, Kind: basetypes.EdgeArgOf, Meta: map[string]any{
			basetypes.MetaArgIndex: 2, basetypes.MetaCallerCallable: handler.ID, basetypes.MetaCallSiteID: "format-call",
		}},
		{From: format.ID, To: command.ID, Kind: basetypes.EdgeReturnsTo, Meta: map[string]any{
			basetypes.MetaReturnPosition: 0, basetypes.MetaCallerCallable: handler.ID, basetypes.MetaCallSiteID: "format-call",
		}},
		{From: command.ID, To: sink.ID, Kind: basetypes.EdgeArgOf, Meta: map[string]any{
			basetypes.MetaArgIndex: 3, basetypes.MetaCallerCallable: handler.ID, basetypes.MetaCallSiteID: "sink-call",
		}},
	}
	for _, edge := range edges {
		if err := graph.AddEdgeContext(ctx, edge); err != nil {
			t.Fatal(err)
		}
	}
	result, err := mustEngine(t, graph).QueryContext(ctx, QueryRequest{
		Starts: []string{sink.ID}, Direction: querypolicy.DirectionReverse,
		Policy: Policy{Profile: basetypes.FlowTaint, Budget: Budget{MaxDepth: 8, MaxPaths: 8}, TargetArgIndexes: map[string][]int{sink.ID: {3}}, ReturnMode: querypolicy.ReturnTopPaths, IncludeRouteHandlers: true},
	})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{route.ID, handler.ID, requestAPI.ID, host.ID, format.ID, command.ID, sink.ID}
	if len(result.Paths) != 1 || !slices.Equal(result.Paths[0].Nodes, want) {
		t.Fatalf("sink-only reverse paths = %+v, want %v", result.Paths, want)
	}
}

func TestTaintProfileReportsScopeConflict(t *testing.T) {
	ctx := context.Background()
	graph := graph_memory.New()
	for _, node := range []*basetypes.Node{
		{ID: "source", Kind: basetypes.KindFunction, WorkspaceID: "allowed"},
		{ID: "value", Kind: basetypes.KindLocal, WorkspaceID: "allowed"},
		{ID: "foreign", Kind: basetypes.KindLocal, WorkspaceID: "foreign"},
		{ID: "sink", Kind: basetypes.KindFunction, WorkspaceID: "allowed"},
	} {
		if err := graph.AddNodeContext(ctx, node); err != nil {
			t.Fatal(err)
		}
	}
	for _, edge := range []*basetypes.Edge{
		{From: "source", To: "value", Kind: basetypes.EdgeReturnsTo, SourceFile: "main.go", Line: 1, Meta: map[string]any{basetypes.MetaReturnPosition: 0}},
		{From: "value", To: "foreign", Kind: basetypes.EdgeValueFlow},
		{From: "foreign", To: "sink", Kind: basetypes.EdgeArgOf, Meta: map[string]any{basetypes.MetaArgIndex: 1}},
	} {
		if err := graph.AddEdgeContext(ctx, edge); err != nil {
			t.Fatal(err)
		}
	}
	result, err := mustEngine(t, graph).QueryContext(ctx, QueryRequest{
		Starts: []string{"source"}, Targets: []string{"sink"},
		Policy: Policy{Profile: basetypes.FlowTaint, Scope: querypolicy.GraphScope{WorkspaceID: "allowed"}, Budget: Budget{MaxDepth: 4}, SourceReturnIndexes: map[string][]int{"source": {0}}, TargetArgIndexes: map[string][]int{"sink": {0}}},
	})
	if err != nil || len(result.Paths) != 0 || !hasGapCode(result.Gaps, gapScopeConflict) {
		t.Fatalf("scope conflict result=%+v error=%v", result, err)
	}
}

func TestTaintProfileRejectsUnprovenRouteBinding(t *testing.T) {
	state := pathState{node: "route", root: "route", path: Path{Nodes: []string{"route"}}, seen: map[string]struct{}{"route": {}}}
	edges, gaps := filterTaintBindingEdges(state, []*basetypes.Edge{{From: "route", To: "handler", Kind: basetypes.EdgeRouteToHandler}}, false, Policy{Profile: basetypes.FlowTaint})
	if len(edges) != 0 || !containsString(gaps, gapInvalidRouteBinding) {
		t.Fatalf("unproven route edges=%+v gaps=%v", edges, gaps)
	}
}

func TestTaintProfileAcceptsAuthoritativeRouteBinding(t *testing.T) {
	meta := basetypes.ApplyFrameworkBinding(map[string]any{basetypes.MetaDerivedFrom: basetypes.EdgeProvides}, basetypes.FrameworkBinding{
		Kind: basetypes.FrameworkBindingRoute, SourceContractID: "route", RuntimeEntryID: "handler",
		TargetCallableID: "handler", Status: basetypes.FrameworkBindingAuthoritative,
	})
	edge := &basetypes.Edge{From: "route", To: "handler", Kind: basetypes.EdgeRouteToHandler, Meta: meta}
	edges, gaps := filterTaintBindingEdges(pathState{node: "route", root: "route"}, []*basetypes.Edge{edge}, false, Policy{Profile: basetypes.FlowTaint})
	if len(edges) != 1 || len(gaps) != 0 {
		t.Fatalf("authoritative route edges=%+v gaps=%v", edges, gaps)
	}
}

func hasGapCode(gaps []QueryGap, code string) bool {
	for _, gap := range gaps {
		if gap.Code == code {
			return true
		}
	}
	return false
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
