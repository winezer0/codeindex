package dataflow

import (
	"context"
	"errors"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/resolver"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/langmeta/builtin"
	"github.com/winezer0/parser/langmeta/stdlib"
)

const invalidAsyncLimitMessage = "async binding limit must not be negative"

// asyncPayloadArgument accepts only exact resolved catalog contracts for actual task factories.
func asyncPayloadArgument(target basetypes.ToNode) int {
	if !target.IsResolved {
		return 0
	}
	switch target.SystemLayer {
	case basetypes.SystemLayerBuiltin:
		name := target.Name
		if target.TypeName != "" {
			name = target.TypeName + "." + name
		}
		return builtin.LookupAsyncPayloadArgument(target.Language, name, target.NodeKind)
	case basetypes.SystemLayerStdlib:
		if target.NodeKind == basetypes.KindMethod {
			method, _ := stdlib.LookupReceiverMethod(target.Language, target.PkgName, target.TypeName, target.Name)
			return method.AsyncPayloadArgument
		}
		function, _ := stdlib.LookupFunction(target.Language, target.PkgName, target.Name)
		return function.AsyncPayloadArgument
	}
	return 0
}

// materializeAsyncPayloads binds actual payload arguments to their own saved task result under caller limits.
func materializeAsyncPayloads(ctx context.Context, graph graph_store.ContextGraphWriter, returns, arguments []*basetypes.Edge, limits AsyncLimitResolver, recordBudget func(*resolver.ValueBindingBudgetError) error) error {
	counts := map[string]int{}
	callees, err := readAsyncCallees(ctx, graph, returns, arguments)
	if err != nil {
		return err
	}
	policy := asyncReceiverContext{limits: limits, counts: counts, recordBudget: recordBudget, callees: callees}
	for _, result := range returns {
		if err := ctx.Err(); err != nil {
			return err
		}
		target := policy.callee(result.From)
		position := asyncPayloadArgument(target)
		if asyncReceiverPayload(target) {
			if err := materializeAsyncReceiver(ctx, graph, result, policy); err != nil {
				return err
			}
			continue
		}
		if position == 0 {
			continue
		}
		caller, _ := result.Meta[basetypes.MetaCallerCallable].(string)
		limit, err := asyncCallerLimit(caller, limits)
		if err != nil {
			return err
		}
		call := *result
		call.From = caller
		for _, argument := range arguments {
			if !asyncPayloadMatches(&call, argument, result.From, position) {
				continue
			}
			if counts[caller] >= limit {
				budget := valueBindingBudgetError("async_payload_binding", locationBudgetDiagnostic(result, caller, argument.From, "async payload binding exceeded the caller limit"), "async_bindings_per_callable", counts[caller], limit)
				handled, recordErr := handleValueBindingBudget(recordBudget, budget)
				if recordErr != nil {
					return recordErr
				}
				if !handled {
					return budget
				}
				break
			}
			admitted, err := addAsyncPayload(ctx, graph, argument, result)
			if err != nil {
				return err
			}
			if !admitted {
				continue
			}
			counts[caller]++
			if _, err := graph.RemoveEdgeContext(ctx, argument.From, argument.To, argument.Kind); err != nil {
				return err
			}
			if _, err := graph.RemoveEdgeContext(ctx, result.From, result.To, result.Kind); err != nil {
				return err
			}
		}
	}
	if err := materializeAsyncCallbacks(ctx, graph, returns, arguments, policy); err != nil {
		return err
	}
	if err := materializeAsyncDeferred(ctx, graph, returns, arguments, policy); err != nil {
		return err
	}
	return materializeAsyncCommunication(ctx, graph, arguments, policy)
}

// readAsyncCallees loads resolved native declarations once for all async binding phases.
func readAsyncCallees(ctx context.Context, graph graph_store.ContextGraphReader, returns, arguments []*basetypes.Edge) (map[string]basetypes.ToNode, error) {
	seen := make(map[string]bool)
	var ids []string
	collect := func(id string) {
		if seen[id] {
			return
		}
		seen[id] = true
		if _, err := basetypes.ParseNativeID(id); err == nil {
			ids = append(ids, id)
		}
	}
	for _, result := range returns {
		if result != nil {
			collect(result.From)
		}
	}
	for _, argument := range arguments {
		if argument != nil && !argument.HasUnresolvedTarget() {
			collect(argument.To)
		}
	}
	if len(ids) == 0 {
		return nil, ctx.Err()
	}
	nodes, err := graph_store.ReadNodesByIDsWithoutValueFlowDiagnosticsStrict(ctx, graph, ids)
	if err != nil {
		return nil, err
	}
	callees := make(map[string]basetypes.ToNode, len(nodes))
	for id, node := range nodes {
		if node != nil && (basetypes.IsCallableNodeKind(node.Kind) || node.Kind == basetypes.KindType) {
			callees[id] = node.IdentityTarget()
		}
	}
	return callees, nil
}

// asyncCallerLimit preserves the independent configured limit, including invalid policies.
func asyncCallerLimit(caller string, resolve AsyncLimitResolver) (int, error) {
	limit := 0
	if resolve != nil {
		var err error
		limit, err = resolve(caller)
		if err != nil {
			return 0, err
		}
	}
	if limit < 0 {
		return 0, errors.New(invalidAsyncLimitMessage)
	}
	if limit == 0 {
		limit = basetypes.DefaultMaxAsyncBindings
	}
	return limit, nil
}

// asyncPayloadMatches requires actual argument position, target and exact invocation identity.
func asyncPayloadMatches(call, argument *basetypes.Edge, target string, position int) bool {
	actual, ok := argPositionFromMeta(argument.Meta)
	return ok && actual == position && argument.To == target && sameCandidateCall(call, argument)
}

// addAsyncPayload emits a candidate communication fact only for actual same-scope values.
func addAsyncPayload(ctx context.Context, graph graph_store.ContextGraphWriter, argument, result *basetypes.Edge) (bool, error) {
	caller, _ := result.Meta[basetypes.MetaCallerCallable].(string)
	valid, err := asyncValuesMatchOwner(ctx, graph, caller, []string{argument.From, result.To})
	if err != nil || !valid {
		return false, err
	}
	edge := &basetypes.Edge{From: argument.From, To: result.To, Kind: basetypes.EdgeValueFlow,
		SourceFile: result.SourceFile, Line: result.Line, SourceCol: result.SourceCol, Origin: basetypes.OriginASTInferred,
		Meta: map[string]any{basetypes.MetaValueProof: basetypes.ValueProofCandidate, basetypes.MetaCandidate: true,
			basetypes.MetaValueAssumption: basetypes.ValueAssumptionAsync, basetypes.MetaCallerCallable: caller}}
	fact := basetypes.DataflowFactFromEdge(result)
	if fact.CallSiteID != "" && fact.OccurrenceID != "" {
		edge.Meta[basetypes.MetaCallSiteID], edge.Meta[basetypes.MetaOccurrenceID] = fact.CallSiteID, fact.OccurrenceID
		edge.Meta[basetypes.MetaCalleeTarget] = result.From
		if fact.HasReturnIndex {
			edge.Meta[basetypes.MetaReturnPosition] = fact.ReturnIndex
		}
	}
	return true, graph.AddEdgeContext(ctx, edge)
}

// asyncValuesMatchOwner enforces one shared complete scope boundary for async bindings.
func asyncValuesMatchOwner(ctx context.Context, graph graph_store.ContextReader, caller string, values []string) (bool, error) {
	owner, err := graph_store.ReadNodeStrict(ctx, graph, caller)
	if err != nil {
		return false, err
	}
	for _, id := range values {
		node, err := graph_store.ReadNodeStrict(ctx, graph, id)
		if err != nil {
			return false, err
		}
		if owner == nil || node == nil || owner.ScopeID == "" || node.ScopeID != owner.ScopeID || node.Language != owner.Language || node.WorkspaceID != owner.WorkspaceID || node.RepoPrefix != owner.RepoPrefix || node.ProjectID != owner.ProjectID {
			return false, nil
		}
	}
	return true, nil
}
