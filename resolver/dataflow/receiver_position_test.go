package dataflow

import (
	"context"
	"strconv"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// TestReceiverCallPositions verifies exact column matching and unknown convention rejection.
func TestReceiverCallPositions(t *testing.T) {
	for _, test := range []struct {
		name, mode, want string
		position, column int
	}{
		{"bound", basetypes.CallReceiverBound, "formal", 1, 4},
		{"explicit receiver", basetypes.CallReceiverExplicit, "receiver", 1, 4},
		{"explicit ordinary", basetypes.CallReceiverExplicit, "formal", 2, 4},
		{"unknown", "", "", 1, 4},
		{"wrong occurrence", basetypes.CallReceiverExplicit, "", 2, 8},
	} {
		t.Run(test.name, func(t *testing.T) {
			graph := graph_memory.New()
			nodes := []*basetypes.Node{{ID: "caller", Kind: basetypes.KindFunction}, {ID: "callee", Kind: basetypes.KindMethod}, {ID: "receiver", Kind: basetypes.KindParam, Meta: map[string]any{basetypes.MetaParameterKind: basetypes.ParameterReceiver, basetypes.MetaPosition: 0}}, {ID: "formal", Kind: basetypes.KindParam, Meta: map[string]any{basetypes.MetaPosition: 1}}}
			edges := []*basetypes.Edge{{From: "receiver", To: "callee", Kind: basetypes.EdgeParamOf}, {From: "formal", To: "callee", Kind: basetypes.EdgeParamOf}, {From: "caller", To: "callee", Kind: basetypes.EdgeCalls, SourceFile: "call.go", Line: 3, SourceCol: test.column, Meta: map[string]any{basetypes.MetaCallReceiverMode: test.mode}}}
			if err := graph.AddBatchContext(t.Context(), nodes, edges); err != nil {
				t.Fatal(err)
			}
			argument := &basetypes.Edge{To: "callee", SourceFile: "call.go", Line: 3, SourceCol: 4, Meta: map[string]any{basetypes.MetaCallerCallable: "caller"}}
			got, err := positionalArgumentTarget(t.Context(), graph, argument, test.position)
			if err != nil || got != test.want {
				t.Fatalf("got %q error=%v want %q", got, err, test.want)
			}
		})
	}
}

type bindingReadCountingGraph struct {
	graph_store.ContextGraphWriter
	inEdgeReads map[string]int
	nodeReads   map[string]int
}

func (graph *bindingReadCountingGraph) GetInEdgesContext(ctx context.Context, ownerID string) ([]*basetypes.Edge, error) {
	graph.inEdgeReads[ownerID]++
	return graph.ContextGraphWriter.GetInEdgesContext(ctx, ownerID)
}

func (graph *bindingReadCountingGraph) GetNodeContext(ctx context.Context, nodeID string) (*basetypes.Node, error) {
	graph.nodeReads[nodeID]++
	return graph.ContextGraphWriter.GetNodeContext(ctx, nodeID)
}

func TestMaterializeBindingsReusesParameterReadsWithinPass(t *testing.T) {
	base := graph_memory.New()
	graph := &bindingReadCountingGraph{ContextGraphWriter: base, inEdgeReads: make(map[string]int), nodeReads: make(map[string]int)}
	const argumentCount = 4
	nodes := []*basetypes.Node{{ID: "callee", Kind: basetypes.KindFunction, Name: "callee"}}
	edges := make([]*basetypes.Edge, 0, argumentCount*2)
	want := make(map[string]string, argumentCount)
	for position := 1; position <= argumentCount; position++ {
		sourceID := "source-" + strconv.Itoa(position)
		parameterID := "parameter-" + strconv.Itoa(position)
		nodes = append(nodes,
			&basetypes.Node{ID: sourceID, Kind: basetypes.KindLocal, Name: sourceID},
			&basetypes.Node{ID: parameterID, Kind: basetypes.KindParam, Name: parameterID, Meta: map[string]any{basetypes.MetaPosition: position}},
		)
		edges = append(edges,
			&basetypes.Edge{From: sourceID, To: "callee", Kind: basetypes.EdgeArgOf, Origin: basetypes.OriginASTInferred, SourceFile: "call.go", Line: 10, SourceCol: 3, Meta: map[string]any{basetypes.MetaArgIndex: position}},
			&basetypes.Edge{From: parameterID, To: "callee", Kind: basetypes.EdgeParamOf, Origin: basetypes.OriginASTInferred},
		)
		want[sourceID] = parameterID
	}
	if err := graph.AddBatchContext(t.Context(), nodes, edges); err != nil {
		t.Fatal(err)
	}
	if err := MaterializeBindingsWithPolicy(t.Context(), graph, MaterializationPolicy{}); err != nil {
		t.Fatal(err)
	}
	for sourceID, parameterID := range want {
		out, err := graph.GetOutEdgesContext(t.Context(), sourceID)
		if err != nil {
			t.Fatal(err)
		}
		if len(out) != 1 || out[0].To != parameterID {
			t.Fatalf("argument from %q = %#v, want target %q", sourceID, out, parameterID)
		}
	}
	if got := graph.inEdgeReads["callee"]; got != 1 {
		t.Fatalf("callee incoming reads = %d, want one read across duplicate detection and rewrites", got)
	}
	if got := graph.nodeReads["callee"]; got != 1 {
		t.Fatalf("callee node reads = %d, want one read across duplicate detection and rewrites", got)
	}
	for position := 1; position <= argumentCount; position++ {
		parameterID := "parameter-" + strconv.Itoa(position)
		if got := graph.nodeReads[parameterID]; got != 1 {
			t.Fatalf("parameter node %q reads = %d, want one read across duplicate detection and rewrites", parameterID, got)
		}
	}
}

func TestMaterializeBindingsRefreshesParameterReadsBetweenPasses(t *testing.T) {
	base := graph_memory.New()
	graph := &bindingReadCountingGraph{ContextGraphWriter: base, inEdgeReads: make(map[string]int), nodeReads: make(map[string]int)}
	callee := &basetypes.Node{ID: "callee", Kind: basetypes.KindFunction, Name: "callee"}
	source := &basetypes.Node{ID: "source", Kind: basetypes.KindLocal, Name: "source"}
	argument := &basetypes.Edge{From: source.ID, To: callee.ID, Kind: basetypes.EdgeArgOf, Origin: basetypes.OriginASTInferred, SourceFile: "call.go", Line: 10, SourceCol: 3, Meta: map[string]any{basetypes.MetaArgIndex: 1}}
	if err := graph.AddBatchContext(t.Context(), []*basetypes.Node{callee, source}, []*basetypes.Edge{argument}); err != nil {
		t.Fatal(err)
	}
	if err := MaterializeBindingsWithPolicy(t.Context(), graph, MaterializationPolicy{}); err != nil {
		t.Fatal(err)
	}
	first, err := graph.GetOutEdgesContext(t.Context(), source.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(first) != 1 || first[0].To != callee.ID || graph.inEdgeReads[callee.ID] != 1 {
		t.Fatalf("first pass edges=%#v reads=%d, want unresolved target and one read", first, graph.inEdgeReads[callee.ID])
	}
	parameter := &basetypes.Node{ID: "parameter", Kind: basetypes.KindParam, Name: "parameter", Meta: map[string]any{basetypes.MetaPosition: 1}}
	if err := graph.AddBatchContext(t.Context(), []*basetypes.Node{parameter}, []*basetypes.Edge{{From: parameter.ID, To: callee.ID, Kind: basetypes.EdgeParamOf, Origin: basetypes.OriginASTInferred}}); err != nil {
		t.Fatal(err)
	}
	if err := MaterializeBindingsWithPolicy(t.Context(), graph, MaterializationPolicy{}); err != nil {
		t.Fatal(err)
	}
	second, err := graph.GetOutEdgesContext(t.Context(), source.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(second) != 1 || second[0].To != parameter.ID || graph.inEdgeReads[callee.ID] != 2 {
		t.Fatalf("second pass edges=%#v reads=%d, want refreshed parameter and second read", second, graph.inEdgeReads[callee.ID])
	}
}

func TestBindingParameterReaderChecksCanceledContextOnCacheHit(t *testing.T) {
	base := graph_memory.New()
	if err := base.AddBatchContext(t.Context(), []*basetypes.Node{{ID: "callee", Kind: basetypes.KindFunction, Name: "callee"}}, nil); err != nil {
		t.Fatal(err)
	}
	graph := newBindingParameterReader(base)
	if _, err := graph.GetInEdgesContext(t.Context(), "callee"); err != nil {
		t.Fatal(err)
	}
	if _, err := graph.GetNodeContext(t.Context(), "callee"); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := graph.GetInEdgesContext(ctx, "callee"); err != context.Canceled {
		t.Fatalf("cached incoming read error = %v, want %v", err, context.Canceled)
	}
	if _, err := graph.GetNodeContext(ctx, "callee"); err != context.Canceled {
		t.Fatalf("cached node read error = %v, want %v", err, context.Canceled)
	}
}
