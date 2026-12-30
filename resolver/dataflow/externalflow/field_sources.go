package externalflow

import (
	"context"

	"github.com/winezer0/parser/basetypes"
)

// modelInputsAvailable retains fallback unless every declared input has actual owned evidence.
func (pass *materializer) modelInputsAvailable(ctx context.Context, invocation Invocation, model *basetypes.ContentModel) (bool, error) {
	for _, effect := range model.Effects {
		if effect.From.Kind == basetypes.ContentPortExternal {
			continue
		}
		sources, err := pass.effectSources(ctx, invocation, effect.From)
		if err != nil {
			return false, err
		}
		if len(sources) == 0 {
			if literalContentInput(invocation.Call, effect.From) {
				continue
			}
			return false, nil
		}
		for _, source := range sources {
			valid, err := pass.validValues(ctx, invocation.Call.From, source, source)
			if err != nil || !valid {
				return false, err
			}
		}
	}
	return true, nil
}

// literalContentInput admits a field-free constant input or an exactly known empty/all-literal argument set.
// An unknown argument count cannot prove an empty variadic set; receivers and fields still require values.
func literalContentInput(call *basetypes.Edge, port basetypes.ContentPort) bool {
	if call == nil || port.Kind != basetypes.ContentPortArgument || port.Field != "" {
		return false
	}
	if !port.AllArguments {
		return basetypes.CallArgumentIsLiteral(call.Meta, port.Position)
	}
	if call.ArgCount == nil || !call.ArgCount.IsExact() {
		return false
	}
	for position := 1; position <= call.ArgCount.Min; position++ {
		if !basetypes.CallArgumentIsLiteral(call.Meta, position) {
			return false
		}
	}
	return true
}

// effectSources selects actual content values and never manufactures a field definition.
func (pass *materializer) effectSources(ctx context.Context, invocation Invocation, port basetypes.ContentPort) ([]string, error) {
	if port.Kind == basetypes.ContentPortExternal {
		if invocation.Call == nil || invocation.Call.To == "" {
			return nil, nil
		}
		return []string{invocation.Call.To}, nil
	}
	sources := contentSources(invocation, port)
	if port.Field == "" {
		return sources, nil
	}
	if len(sources) != 1 {
		return nil, nil
	}
	call := invocation.Call
	nodes, ok := pass.files[call.SourceFile]
	if !ok {
		var err error
		nodes, err = pass.graph.GetFileNodesContext(ctx, call.SourceFile)
		if err != nil {
			return nil, err
		}
		pass.files[call.SourceFile] = nodes
	}
	var latest *basetypes.Node
	for _, node := range nodes {
		if !fieldInputNode(node, call, sources[0], port.Field) {
			continue
		}
		if latest != nil && latest.StartLine == node.StartLine && latest.StartCol == node.StartCol && latest.ID != node.ID {
			return nil, nil
		}
		if latest == nil || beforePosition(latest.StartLine, latest.StartCol, node.StartLine, node.StartCol) {
			latest = node
		}
	}
	if latest == nil || latest.Meta[basetypes.MetaValueAccess] != basetypes.ValueAccessRead || len(basetypes.ValuePossibleObjects(latest.Meta)) > 1 {
		return nil, nil
	}
	return []string{latest.ID}, nil
}

// fieldInputNode restricts reads and invalidating writes to one object, owner and pre-call position.
func fieldInputNode(node *basetypes.Node, call *basetypes.Edge, object, field string) bool {
	if node.Kind != basetypes.KindLocal || node.Meta[basetypes.MetaCallerCallable] != call.From || node.Meta[basetypes.MetaMemoryLocation] != object {
		return false
	}
	path := node.Meta[basetypes.MetaFieldPath]
	if !contentFieldMatches(node.Meta, field) && !(path == basetypes.ContentStorageField && node.Meta[basetypes.MetaValueAccess] == basetypes.ValueAccessWrite) {
		return false
	}
	return node.StartLine > 0 && node.StartCol > 0 && call.Line > 0 && call.SourceCol > 0 && beforePosition(node.StartLine, node.StartCol, call.Line, call.SourceCol)
}

// beforePosition compares known source positions without converting public coordinates.
func beforePosition(line, column, otherLine, otherColumn int) bool {
	return line < otherLine || line == otherLine && column > 0 && column < otherColumn
}
