package typecandidate

import (
	"context"
	"fmt"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/parser/basetypes"
)

func TestResolveReceiverValueFlowDepthBoundaryAndCycle(t *testing.T) {
	graph := graph_memory.New()
	ctx := context.Background()
	typeNode := &basetypes.Node{ID: "type", Kind: basetypes.KindType, Name: "User"}
	graph.AddNodeContext(ctx, typeNode)
	for index := 0; index <= ReceiverFlowMaxDepth; index++ {
		graph.AddNodeContext(ctx, &basetypes.Node{ID: fmt.Sprintf("value-%d", index), Kind: basetypes.KindLocal})
		if index > 0 {
			graph.AddEdgeContext(ctx, &basetypes.Edge{From: fmt.Sprintf("value-%d", index), To: fmt.Sprintf("value-%d", index-1), Kind: basetypes.EdgeValueFlow})
		}
	}
	graph.AddEdgeContext(ctx, &basetypes.Edge{From: fmt.Sprintf("value-%d", ReceiverFlowMaxDepth), To: typeNode.ID, Kind: basetypes.EdgeTypedAs, Meta: map[string]any{
		basetypes.MetaTypeEvidence: string(basetypes.TypeEvidenceDeclared), basetypes.MetaTypeEvidenceSource: basetypes.TypeEvidenceSourceASTAnnotation,
	}})
	graph.AddEdgeContext(ctx, &basetypes.Edge{From: "value-0", To: fmt.Sprintf("value-%d", ReceiverFlowMaxDepth), Kind: basetypes.EdgeValueFlow})
	result, err := ResolveReceiverValueFlow(ctx, graph, "value-0")
	if err != nil || result.Truncated || result.Depth != ReceiverFlowMaxDepth || len(result.Resolution.Effective) != 1 {
		t.Fatalf("depth-boundary result = %#v, %v", result, err)
	}

	graph.AddNodeContext(ctx, &basetypes.Node{ID: "hidden", Kind: basetypes.KindLocal})
	graph.AddEdgeContext(ctx, &basetypes.Edge{From: "hidden", To: fmt.Sprintf("value-%d", ReceiverFlowMaxDepth), Kind: basetypes.EdgeValueFlow})
	result, err = ResolveReceiverValueFlow(ctx, graph, "value-0")
	if err != nil || !result.Truncated || result.Reason != basetypes.TypeDecisionValueFlowLimit || len(result.Resolution.Effective) != 1 {
		t.Fatalf("truncated result = %#v, %v", result, err)
	}
}

func TestResolveReceiverValueFlowNodeBoundary(t *testing.T) {
	graph := graph_memory.New()
	ctx := context.Background()
	graph.AddNodeContext(ctx, &basetypes.Node{ID: "receiver", Kind: basetypes.KindLocal})
	for index := 0; index < ReceiverFlowMaxNodes; index++ {
		id := fmt.Sprintf("source-%d", index)
		graph.AddNodeContext(ctx, &basetypes.Node{ID: id, Kind: basetypes.KindLocal})
		graph.AddEdgeContext(ctx, &basetypes.Edge{From: id, To: "receiver", Kind: basetypes.EdgeValueFlow})
	}
	result, err := ResolveReceiverValueFlow(ctx, graph, "receiver")
	if err != nil || !result.Truncated || result.Visited != ReceiverFlowMaxNodes || result.Reason != basetypes.TypeDecisionValueFlowLimit {
		t.Fatalf("node-boundary result = %#v, %v", result, err)
	}
}

func TestResolveReceiverValueFlowUsesReturnAndArgumentBindings(t *testing.T) {
	graph := graph_memory.New()
	ctx := context.Background()
	typeNode := &basetypes.Node{ID: "service-type", Kind: basetypes.KindType, Name: "Service"}
	factory := &basetypes.Node{ID: "factory", Kind: basetypes.KindFunction}
	resultNode := &basetypes.Node{ID: "result", Kind: basetypes.KindLocal}
	forwarded := &basetypes.Node{ID: "forwarded", Kind: basetypes.KindParam}
	for _, node := range []*basetypes.Node{typeNode, factory, resultNode, forwarded} {
		graph.AddNodeContext(ctx, node)
	}
	graph.AddEdgeContext(ctx, &basetypes.Edge{From: factory.ID, To: typeNode.ID, Kind: basetypes.EdgeReturns, Meta: map[string]any{
		basetypes.MetaTypeEvidence: string(basetypes.TypeEvidenceDeclared), basetypes.MetaTypeEvidenceSource: basetypes.TypeEvidenceSourceASTAnnotation,
	}})
	graph.AddEdgeContext(ctx, &basetypes.Edge{From: factory.ID, To: resultNode.ID, Kind: basetypes.EdgeReturnsTo})
	graph.AddEdgeContext(ctx, &basetypes.Edge{From: resultNode.ID, To: forwarded.ID, Kind: basetypes.EdgeArgOf})
	resolution, err := ResolveReceiverValueFlow(ctx, graph, forwarded.ID)
	if err != nil || resolution.Truncated || len(resolution.Resolution.Effective) != 1 || resolution.Resolution.Effective[0].TargetID() != typeNode.ID {
		t.Fatalf("return/argument flow = %#v, %v", resolution, err)
	}
}

// TestReceiverReturnDoesNotInheritArgumentType separates unknown result types from call inputs.
func TestReceiverReturnDoesNotInheritArgumentType(t *testing.T) {
	for _, kind := range []basetypes.NodeKind{basetypes.KindFunction, basetypes.KindMethod, basetypes.KindClosure} {
		t.Run(string(kind), func(t *testing.T) {
			graph := graph_memory.New()
			ctx := t.Context()
			input := &basetypes.Node{ID: "input", Kind: basetypes.KindParam}
			callee := &basetypes.Node{ID: "callee", Kind: kind}
			result := &basetypes.Node{ID: "result", Kind: basetypes.KindLocal}
			text := &basetypes.Node{ID: "text", Kind: basetypes.KindType, Name: "string"}
			graph.AddBatchContext(ctx, []*basetypes.Node{input, callee, result, text}, []*basetypes.Edge{
				{From: input.ID, To: text.ID, Kind: basetypes.EdgeTypedAs, Meta: map[string]any{basetypes.MetaTypeEvidence: string(basetypes.TypeEvidenceDeclared), basetypes.MetaTypeEvidenceSource: basetypes.TypeEvidenceSourceASTAnnotation}},
				{From: input.ID, To: callee.ID, Kind: basetypes.EdgeArgOf},
				{From: callee.ID, To: result.ID, Kind: basetypes.EdgeReturnsTo},
			})
			resolution, err := ResolveReceiverValueFlow(ctx, graph, result.ID)
			if err != nil || resolution.Truncated || len(resolution.Resolution.Effective) != 0 {
				t.Fatalf("argument type escaped into result: %+v, %v", resolution, err)
			}
		})
	}
}
