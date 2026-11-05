package externalflow

import (
	"context"

	"github.com/winezer0/parser/basetypes"
)

// boundFieldInputEdge recognizes a result reference and its explicitly bound allocation at one read.
func (pass *materializer) boundFieldInputEdge(ctx context.Context, use *basetypes.Edge, edges []*basetypes.Edge) (*basetypes.Edge, bool, error) {
	if len(edges) != 2 {
		return nil, false, nil
	}
	result, allocation := edges[0], edges[1]
	if len(pass.stateOrigins[result.From]) != 1 {
		result, allocation = allocation, result
	}
	origins := pass.stateOrigins[result.From]
	field, _ := result.Meta[basetypes.MetaFieldPath].(string)
	if len(origins) != 1 || len(pass.stateOrigins[allocation.From]) != 0 || field == "" ||
		!originFieldRead(use, result, field) || !originFieldRead(use, allocation, field) ||
		result.To != allocation.To || result.SourceFile != allocation.SourceFile || result.Line != allocation.Line || result.SourceCol != allocation.SourceCol {
		return nil, false, nil
	}
	valid, err := pass.validValues(ctx, use.From, result.From, allocation.From)
	if err != nil || !valid {
		return nil, false, err
	}
	nodes, ok := pass.files[use.SourceFile]
	if !ok {
		nodes, err = pass.graph.GetFileNodesContext(ctx, use.SourceFile)
		if err != nil {
			return nil, false, err
		}
		pass.files[use.SourceFile] = nodes
	}
	var binding *basetypes.Node
	for _, node := range nodes {
		if err := ctx.Err(); err != nil {
			return nil, false, err
		}
		if node.Meta[basetypes.MetaValueBindingTarget] != result.From || node.Meta[basetypes.MetaCallerCallable] != use.From {
			continue
		}
		if err := pass.admit(use.From); err != nil {
			return nil, false, err
		}
		if binding != nil || !originResultObjectBinding(node, origins[0], allocation.From) {
			return nil, false, nil
		}
		binding = node
	}
	if binding == nil {
		return nil, false, nil
	}
	clean, err := pass.originHorizonUnchanged(ctx, use, origins[0].Call, allocation.From)
	return result, clean, err
}

// originResultObjectBinding requires a source-anchored unique allocation binding around the actual result call.
func originResultObjectBinding(node *basetypes.Node, origin Invocation, object string) bool {
	call := origin.Call
	return call != nil && node.Kind == basetypes.KindLocal && node.Meta[basetypes.MetaValueAccess] == basetypes.ValueAccessBind &&
		node.Meta[basetypes.MetaMemoryLocation] == object && len(basetypes.ValuePossibleObjects(node.Meta)) <= 1 &&
		node.Meta[basetypes.MetaValueAssumption] == nil && node.Meta[basetypes.MetaCandidate] != true &&
		node.FilePath == call.SourceFile && node.StartLine == call.Line && node.EndLine == call.Line &&
		node.StartCol > 0 && call.SourceCol >= node.StartCol && call.SourceCol < node.EndCol
}
