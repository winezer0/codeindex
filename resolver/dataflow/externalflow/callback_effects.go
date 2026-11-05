package externalflow

import (
	"context"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// callbackCapturedEffects retains possible captured payloads in the actual external invocation's mutable outputs.
func (pass *materializer) callbackCapturedEffects(ctx context.Context, invocation Invocation, target string) error {
	if err := pass.loadOutputs(ctx); err != nil {
		return err
	}
	captures, err := graph_store.ReadOutEdgesStrict(ctx, pass.graph, target)
	if err != nil {
		return err
	}
	fact := basetypes.DataflowFactFromEdge(invocation.Call)
	outputs := pass.outputs[outputSite{invocation.Call.From, fact.CallSiteID, fact.OccurrenceID}]
	for _, capture := range captures {
		if capture.Kind != basetypes.EdgeCaptures {
			continue
		}
		for _, output := range outputs {
			if err := pass.bindCapturedOutput(ctx, invocation.Call, capture.To, output); err != nil {
				return err
			}
		}
	}
	return nil
}

// bindCapturedOutput adds an uncertain effect without asserting callback execution or return-slot semantics.
func (pass *materializer) bindCapturedOutput(ctx context.Context, call *basetypes.Edge, source string, output *basetypes.Node) error {
	valid, err := pass.validValues(ctx, call.From, source, output.ID)
	if err != nil || !valid {
		return err
	}
	if err := pass.admit(call.From); err != nil {
		return err
	}
	edge := &basetypes.Edge{From: source, To: output.ID, Kind: basetypes.EdgeValueFlow,
		SourceFile: call.SourceFile, Line: call.Line, SourceCol: call.SourceCol, Origin: basetypes.OriginASTInferred,
		Meta: callbackMetadata(output.Meta, call.To)}
	if err := pass.graph.AddEdgeContext(ctx, edge); err != nil {
		return err
	}
	return AddOpaqueDiagnostic(ctx, pass.graph, call, output.ID)
}
