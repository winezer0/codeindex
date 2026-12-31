package externalflow

import (
	"context"

	"github.com/winezer0/parser/basetypes"
)

// originHorizonUnchanged rejects ancestor mutations after extraction and before final consumption.
func (pass *materializer) originHorizonUnchanged(ctx context.Context, final, extracted *basetypes.Edge, object string) (bool, error) {
	if final == nil || extracted == nil || final == extracted {
		return true, nil
	}
	clean := true
	for _, invocation := range pass.stateReceivers[object] {
		if err := ctx.Err(); err != nil {
			return false, err
		}
		call := invocation.Call
		if call.From != final.From || call.SourceFile != "" && call.SourceFile != final.SourceFile {
			continue
		}
		if call.SourceFile != "" && !originHorizonContains(extracted, final, call.Line, call.SourceCol, call.Meta) {
			continue
		}
		if err := pass.admit(final.From); err != nil {
			return false, err
		}
		model := pass.modelForCall(call)
		if call.SourceFile != "" && call.Line > 0 && call.SourceCol > 0 && model != nil && model.PreservesReceiverState {
			preserved, err := pass.provenReceiverPreservation(ctx, invocation, model)
			if err != nil {
				return false, err
			}
			if preserved {
				continue
			}
		}
		clean = false
		if err := pass.noteReceiverMutation(final, invocation, object, invocationSources(invocation)); err != nil {
			return false, err
		}
	}
	nodes, ok := pass.files[final.SourceFile]
	if !ok {
		var err error
		nodes, err = pass.graph.GetFileNodesContext(ctx, final.SourceFile)
		if err != nil {
			return false, err
		}
		pass.files[final.SourceFile] = nodes
	}
	for _, node := range nodes {
		if err := ctx.Err(); err != nil {
			return false, err
		}
		if node.Meta[basetypes.MetaMemoryLocation] != object || node.Meta[basetypes.MetaCallerCallable] != final.From || node.Meta[basetypes.MetaValueAccess] != basetypes.ValueAccessWrite || !originHorizonContains(extracted, final, node.StartLine, node.StartCol, node.Meta) {
			continue
		}
		if !pass.preservesState(node) {
			clean = false
			if err := pass.noteStateDependency(final, node.ID); err != nil {
				return false, err
			}
		}
	}
	return clean, nil
}

// provenReceiverPreservation proves conditional state preservation at the actual operation's own horizon.
func (pass *materializer) provenReceiverPreservation(ctx context.Context, invocation Invocation, model *basetypes.ContentModel) (bool, error) {
	if !actualResultProjection(invocation, model.ResultProjection) {
		return false, nil
	}
	known, err := pass.requiredOrigins(ctx, invocation, model.RequiredOrigins, 1)
	if err != nil || !known || !model.RequiresDefaultReceiver {
		return known, err
	}
	return pass.defaultReceiver(ctx, invocation)
}

// originHorizonContains includes unknown positions and loop-carried mutations conservatively.
func originHorizonContains(extracted, final *basetypes.Edge, line, column int, meta map[string]any) bool {
	if line <= 0 || column <= 0 || final.Line <= 0 || final.SourceCol <= 0 || extracted.Line <= 0 || extracted.SourceCol <= 0 {
		return true
	}
	if line == extracted.Line && column == extracted.SourceCol {
		return false
	}
	return meta[basetypes.MetaLoopDepth] != nil || beforePosition(extracted.Line, extracted.SourceCol, line, column) && beforePosition(line, column, final.Line, final.SourceCol)
}
