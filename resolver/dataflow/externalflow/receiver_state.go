package externalflow

import (
	"context"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// indexReceiverState indexes actual creation and mutation sites once, without a second query traversal.
func (pass *materializer) indexReceiverState(calls []Invocation) {
	pass.stateOrigins = map[string][]Invocation{}
	pass.stateReceivers = map[string][]Invocation{}
	pass.stateReceiverOwners = map[string][]Invocation{}
	pass.stateSites = map[outputSite]Invocation{}
	pass.stateDependencies = map[string]map[string]bool{}
	pass.stateInvocations = append(pass.stateInvocations[:0], calls...)
	for _, invocation := range calls {
		if len(basetypes.CallReceiverValues(invocation.Call.Meta)) > 0 {
			pass.stateReceiverOwners[invocation.Call.From] = append(pass.stateReceiverOwners[invocation.Call.From], invocation)
		}
		for _, receiver := range basetypes.CallReceiverValues(invocation.Call.Meta) {
			pass.stateReceivers[receiver] = append(pass.stateReceivers[receiver], invocation)
		}
		fact := basetypes.DataflowFactFromEdge(invocation.Call)
		pass.stateSites[outputSite{invocation.Call.From, fact.CallSiteID, fact.OccurrenceID}] = invocation
		seen := map[string]bool{}
		for _, result := range invocation.Results {
			fact := basetypes.DataflowFactFromEdge(result)
			if !fact.HasReturnIndex || fact.ReturnIndex != 0 || seen[result.To] {
				continue
			}
			seen[result.To] = true
			pass.stateOrigins[result.To] = append(pass.stateOrigins[result.To], invocation)
		}
	}
}

// defaultReceiver proves catalog-declared default state over actual values, never API spellings.
func (pass *materializer) defaultReceiver(ctx context.Context, invocation Invocation) (bool, error) {
	values := basetypes.CallReceiverValues(invocation.Call.Meta)
	known := len(values) == 1
	for _, value := range values {
		valid, err := pass.defaultValue(ctx, invocation.Call, value, map[string]bool{})
		if err != nil {
			return false, err
		}
		known = known && valid
	}
	return known, nil
}

// defaultValue rejects unknown origins, cycles, ambiguous aliases and configuration writes.
func (pass *materializer) defaultValue(ctx context.Context, use *basetypes.Edge, value string, seen map[string]bool) (bool, error) {
	if seen[value] || ctx.Err() != nil {
		return false, ctx.Err()
	}
	seen[value] = true
	defer delete(seen, value)
	if err := pass.admit(use.From); err != nil {
		return false, err
	}
	node, err := graph_store.ReadNodeStrict(ctx, pass.graph, value)
	if err != nil || node == nil {
		return false, err
	}
	if objects := basetypes.ValuePossibleObjects(node.Meta); len(objects) > 1 {
		for _, object := range objects {
			if _, err := pass.defaultValue(ctx, use, object, seen); err != nil {
				return false, err
			}
		}
		return false, nil
	}
	if object, ok := node.Meta[basetypes.MetaMemoryLocation].(string); ok && object != value {
		return pass.defaultValue(ctx, use, object, seen)
	}
	clean, err := pass.defaultWrites(ctx, use, value)
	if err != nil {
		return false, err
	}
	if node.Kind == basetypes.KindParam {
		return false, nil
	}
	if model := pass.modelForCall(use); model != nil && model.AcceptsZeroReceiver && node.Meta[basetypes.MetaValueZeroInitialized] == true {
		return clean && len(basetypes.ValuePossibleObjects(node.Meta)) <= 1, nil
	}
	origins := pass.stateOrigins[value]
	if len(origins) > 1 {
		for _, origin := range origins {
			if _, err := pass.defaultOrigin(ctx, use, origin, seen); err != nil {
				return false, err
			}
		}
		return false, nil
	}
	if len(origins) == 1 {
		known, err := pass.defaultOrigin(ctx, use, origins[0], seen)
		return known && clean && len(basetypes.ValuePossibleObjects(node.Meta)) <= 1, err
	}
	incoming, err := graph_store.ReadInEdgesStrict(ctx, pass.graph, value)
	if err != nil {
		return false, err
	}
	var sources []string
	for _, edge := range incoming {
		if edge.Kind != basetypes.EdgeValueFlow {
			continue
		}
		sources = append(sources, edge.From)
	}
	known := clean && len(sources) == 1 && len(basetypes.ValuePossibleObjects(node.Meta)) <= 1
	for _, source := range sources {
		valid, err := pass.defaultValue(ctx, use, source, seen)
		if err != nil {
			return false, err
		}
		known = known && valid
	}
	if len(sources) > 0 {
		return known, nil
	}
	// Reference bindings identify storage, not factory semantics. Preserve existing
	// origin/flow proof first; this fallback only serves catalog-declared zero receivers.
	model := pass.modelForCall(use)
	if model == nil || !model.AcceptsZeroReceiver {
		return false, nil
	}
	object, bound, exact, err := pass.receiverObject(ctx, use, value)
	if err != nil || !bound || !exact || object == value {
		return false, err
	}
	owner, err := graph_store.ReadNodeStrict(ctx, pass.graph, use.From)
	if err != nil {
		return false, err
	}
	// Base extraction omits opaque mutable-argument effects. Absence of those
	// writes cannot prove a bound allocation unchanged (TestFasthttpBaseReceiverSafety).
	if owner == nil || owner.Meta[basetypes.MetaConservativeValueFlow] != true {
		return false, nil
	}
	known, err = pass.defaultValue(ctx, use, object, seen)
	return known && clean, err
}

// defaultOrigin follows only catalog-declared state-preserving creation chains in the same owner.
func (pass *materializer) defaultOrigin(ctx context.Context, use *basetypes.Edge, origin Invocation, seen map[string]bool) (bool, error) {
	if origin.Call.From != use.From || origin.Call.SourceFile != use.SourceFile {
		return false, nil
	}
	if origin.Call.Line <= 0 || origin.Call.SourceCol <= 0 || beforePosition(use.Line, use.SourceCol, origin.Call.Line, origin.Call.SourceCol) {
		return false, nil
	}
	model := modelForInvocation(origin)
	if model == nil {
		return false, nil
	}
	if model.DefaultReturnState == basetypes.ContentStateFresh {
		return true, nil
	}
	values := basetypes.CallReceiverValues(origin.Call.Meta)
	if model.DefaultReturnState != basetypes.ContentStateReceiver || len(values) != 1 {
		return false, nil
	}
	return pass.defaultValue(ctx, use, values[0], seen)
}

// defaultWrites checks pre-use mutations of this object, excluding proved configuration-preserving calls.
func (pass *materializer) defaultWrites(ctx context.Context, use *basetypes.Edge, object string) (bool, error) {
	clean, err := pass.receiverCallsPreserveState(ctx, use, object)
	if err != nil {
		return false, err
	}
	nodes, ok := pass.files[use.SourceFile]
	if !ok {
		var err error
		nodes, err = pass.graph.GetFileNodesContext(ctx, use.SourceFile)
		if err != nil {
			return false, err
		}
		pass.files[use.SourceFile] = nodes
	}
	for _, node := range nodes {
		if node.Meta[basetypes.MetaMemoryLocation] != object || node.Meta[basetypes.MetaCallerCallable] != use.From || node.Meta[basetypes.MetaValueAccess] != basetypes.ValueAccessWrite {
			continue
		}
		if node.StartLine <= 0 || node.StartCol <= 0 || use.Line <= 0 || use.SourceCol <= 0 {
			clean = false
			if err := pass.noteStateDependency(use, node.ID); err != nil {
				return false, err
			}
			continue
		}
		if !beforePosition(node.StartLine, node.StartCol, use.Line, use.SourceCol) && node.Meta[basetypes.MetaLoopDepth] == nil {
			continue
		}
		if !pass.preservesState(node) {
			clean = false
			if err := pass.noteStateDependency(use, node.ID); err != nil {
				return false, err
			}
		}
	}
	return clean, nil
}

// preservesState matches the original output invocation and rejects arbitrary field or opaque writes.
func (pass *materializer) preservesState(node *basetypes.Node) bool {
	if node.Meta[basetypes.MetaOutputReceiver] != true {
		return false
	}
	owner, _ := node.Meta[basetypes.MetaCallerCallable].(string)
	site, _ := node.Meta[basetypes.MetaCallSiteID].(string)
	occurrence, _ := node.Meta[basetypes.MetaOccurrenceID].(string)
	if owner == "" || site == "" || occurrence == "" {
		return false
	}
	invocation, ok := pass.stateSites[outputSite{owner, site, occurrence}]
	if !ok {
		return false
	}
	model := modelForInvocation(invocation)
	return model != nil && model.PreservesReceiverState && len(model.RequiredOrigins) == 0
}
