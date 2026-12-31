package externalflow

import (
	"context"
	"slices"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// requiredOrigins checks bounded actual result provenance before any model can suppress fallback.
func (pass *materializer) requiredOrigins(ctx context.Context, use Invocation, conditions []basetypes.ContentOrigin, depth int) (bool, error) {
	return pass.requiredOriginsAt(ctx, use, conditions, originHorizon{call: use.Call, depth: depth})
}

type originHorizon struct {
	call  *basetypes.Edge
	depth int
}

// requiredOriginsAt retains the final consumption horizon through recursive producer conditions.
func (pass *materializer) requiredOriginsAt(ctx context.Context, use Invocation, conditions []basetypes.ContentOrigin, horizon originHorizon) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	if len(conditions) != 0 && horizon.depth > basetypes.MaxContentOriginDepth {
		return false, nil
	}
	for _, condition := range conditions {
		if len(condition.AnyOf) > 0 {
			next := horizon
			next.depth++
			known, err := pass.anyRequiredOrigin(ctx, use, condition.AnyOf, next)
			if err != nil || !known {
				return false, err
			}
			continue
		}
		input, known, err := pass.actualOriginInput(ctx, use, condition)
		if err != nil || !known {
			return false, err
		}
		origin, known, err := pass.requiredOrigin(ctx, use, condition, input)
		if err != nil || !known {
			return false, err
		}
		if condition.ResultField != "" {
			known, err := pass.producerFieldKnown(ctx, origin, condition.ResultField, horizon)
			if err != nil || !known {
				return false, err
			}
			clean, err := pass.originHorizonUnchanged(ctx, horizon.call, origin.Call, input.object)
			if err != nil || !clean {
				return false, err
			}
			for _, value := range input.values {
				clean, err := pass.originHorizonUnchanged(ctx, horizon.call, input.field, value)
				if err != nil || !clean {
					return false, err
				}
			}
		}
		if condition.RequiresDefaultReceiver {
			for _, value := range basetypes.CallReceiverValues(origin.Call.Meta) {
				clean, err := pass.originHorizonUnchanged(ctx, horizon.call, origin.Call, value)
				if err != nil || !clean {
					return false, err
				}
			}
		}
		for _, value := range identitySources(use, condition.Port) {
			clean, err := pass.originHorizonUnchanged(ctx, horizon.call, use.Call, value)
			if err != nil || !clean {
				return false, err
			}
		}
		next := horizon
		next.depth++
		known, err = pass.requiredOriginsAt(ctx, origin, condition.Inputs, next)
		if err != nil || !known {
			return false, err
		}
	}
	return true, nil
}

// anyRequiredOrigin accepts one proved finite alternative while retaining strict authority errors.
func (pass *materializer) anyRequiredOrigin(ctx context.Context, use Invocation, alternatives []basetypes.ContentOrigin, horizon originHorizon) (bool, error) {
	for _, condition := range alternatives {
		known, err := pass.requiredOriginsAt(ctx, use, []basetypes.ContentOrigin{condition}, horizon)
		if err != nil || known {
			return known, err
		}
	}
	return false, nil
}

// requiredOrigin selects one owned value with one earlier, exactly identified actual producer.
func (pass *materializer) requiredOrigin(ctx context.Context, use Invocation, condition basetypes.ContentOrigin, input actualOriginInput) (Invocation, bool, error) {
	if use.Call == nil {
		return Invocation{}, false, nil
	}
	value := input.object
	origins := pass.stateOrigins[value]
	inline := inlineArgumentResult(use, condition.Port, value)
	if len(origins) != 1 || !contentOriginMatches(use, origins[0], condition, inline) || !contentOriginResult(origins[0], value) {
		return Invocation{}, false, nil
	}
	origin := origins[0]
	if !actualResultProjection(origin, condition.ResultProjection) {
		return Invocation{}, false, nil
	}
	if input.field != nil && !beforePosition(origin.Call.Line, origin.Call.SourceCol, input.field.Line, input.field.SourceCol) {
		return Invocation{}, false, nil
	}
	if err := pass.admit(use.Call.From); err != nil {
		return Invocation{}, false, err
	}
	valid, err := pass.invocationValuesValid(ctx, origin)
	if err != nil || !valid {
		return Invocation{}, false, err
	}
	clean, err := pass.contentOriginUnchanged(ctx, use.Call, value, origin.Call)
	if err != nil || !clean {
		return Invocation{}, false, err
	}
	if condition.RequiresDefaultReceiver {
		known, err := pass.defaultReceiver(ctx, origin)
		if err != nil || !known {
			return Invocation{}, false, err
		}
	}
	return origin, true, nil
}

// contentOriginResult requires an actual slot-zero binding from the same source occurrence.
func contentOriginResult(origin Invocation, value string) bool {
	call := basetypes.DataflowFactFromEdge(origin.Call)
	count := 0
	for _, result := range origin.Results {
		fact := basetypes.DataflowFactFromEdge(result)
		if result.To != value || !fact.HasReturnIndex || fact.ReturnIndex != 0 {
			continue
		}
		if result.Kind != basetypes.EdgeReturnsTo || result.From != origin.Call.To || result.SourceFile != origin.Call.SourceFile || fact.CallSiteID != call.CallSiteID || fact.OccurrenceID != call.OccurrenceID || result.Meta[basetypes.MetaReturnsToCall] != true {
			return false
		}
		count++
	}
	return count == 1
}

// contentOriginMatches requires exact library identity, arity, call occurrence and temporal order.
func contentOriginMatches(consumer, origin Invocation, condition basetypes.ContentOrigin, inline bool) bool {
	call, use := origin.Call, consumer.Call
	if call == nil || use == nil || call.From != use.From || call.SourceFile == "" || call.SourceFile != use.SourceFile || call.Line <= 0 || call.SourceCol <= 0 || use.Line <= 0 || use.SourceCol <= 0 || !inline && !beforePosition(call.Line, call.SourceCol, use.Line, use.SourceCol) {
		return false
	}
	target := origin.calleeIdentity()
	nameMatches := condition.Name != "" && target.Name == condition.Name || condition.Name == "" && slices.Contains(condition.Names, target.Name)
	if !target.IsResolved || target.Language != consumer.calleeIdentity().Language || target.PkgName != condition.Package || target.TypeName != condition.Receiver || !nameMatches || condition.Arity == nil || call.ArgCount == nil || !call.ArgCount.IsExact() || call.ArgCount.Min != *condition.Arity {
		return false
	}
	method := condition.Receiver != ""
	if method && target.NodeKind != basetypes.KindMethod || !method && target.NodeKind != basetypes.KindFunction {
		return false
	}
	if target.SystemLayer != basetypes.SystemLayerStdlib && call.TargetModuleClass != basetypes.ModuleStandardLibrary && call.TargetModuleClass != basetypes.ModuleDependency {
		return false
	}
	fact := basetypes.DataflowFactFromEdge(call)
	return fact.CallSiteID != "" && fact.OccurrenceID != ""
}

// inlineArgumentResult trusts only an actual argument edge explicitly emitted for a direct nested call result.
func inlineArgumentResult(use Invocation, port basetypes.ContentPort, value string) bool {
	if port.Kind != basetypes.ContentPortArgument || port.Position <= 0 {
		return false
	}
	call := basetypes.DataflowFactFromEdge(use.Call)
	for _, edge := range use.Arguments {
		fact := basetypes.DataflowFactFromEdge(edge)
		if edge.Kind == basetypes.EdgeArgOf && edge.From == value && edge.To == use.Call.To && edge.SourceFile == use.Call.SourceFile && edge.Line == use.Call.Line && edge.SourceCol == use.Call.SourceCol && fact.HasArgIndex && fact.ArgIndex == port.Position && fact.InlineCallResult && fact.CallerCallable == use.Call.From && fact.CallSiteID != "" && fact.CallSiteID == call.CallSiteID && fact.OccurrenceID != "" && fact.OccurrenceID == call.OccurrenceID {
			return true
		}
	}
	return false
}

// contentOriginUnchanged rejects mutable aliases and competing assignments rather than guessing a producer.
func (pass *materializer) contentOriginUnchanged(ctx context.Context, use *basetypes.Edge, value string, origin *basetypes.Edge) (bool, error) {
	clean, err := pass.defaultWrites(ctx, use, value)
	if err != nil || !clean {
		return false, err
	}
	node, err := graph_store.ReadNodeStrict(ctx, pass.graph, value)
	if err != nil || node == nil || node.Kind == basetypes.KindParam || len(basetypes.ValuePossibleObjects(node.Meta)) > 1 {
		return false, err
	}
	if object, ok := node.Meta[basetypes.MetaMemoryLocation].(string); ok && object != value {
		return false, nil
	}
	incoming, err := graph_store.ReadInEdgesStrict(ctx, pass.graph, value)
	if err != nil {
		return false, err
	}
	for _, edge := range incoming {
		if edge.Kind == basetypes.EdgeValueFlow && !contentOriginDependency(edge, origin) {
			return false, nil
		}
	}
	return true, nil
}

// contentOriginDependency recognizes only the existing conservative effect of this same actual producer.
func contentOriginDependency(edge, call *basetypes.Edge) bool {
	assumption := edge.Meta[basetypes.MetaValueAssumption]
	async := assumption == basetypes.ValueAssumptionAsync && edge.Meta[basetypes.MetaCalleeTarget] == call.To && slices.Contains(basetypes.CallReceiverValues(call.Meta), edge.From)
	if assumption != basetypes.ValueAssumptionOpaqueCall && !async || edge.SourceFile != call.SourceFile || edge.Line != call.Line || edge.SourceCol != call.SourceCol {
		return false
	}
	fact, producer := basetypes.DataflowFactFromEdge(edge), basetypes.DataflowFactFromEdge(call)
	return fact.CallSiteID == producer.CallSiteID && fact.OccurrenceID == producer.OccurrenceID && fact.CallerCallable == call.From && fact.HasReturnIndex && fact.ReturnIndex == 0
}
