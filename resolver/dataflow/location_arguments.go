package dataflow

import (
	"context"
	"sort"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/resolver"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/modelutils/graphcopy"
	"github.com/winezer0/parser/modelutils/valueflow"
)

// materializeLocationArguments binds caller reaching values to actual callee location reads.
func materializeLocationArguments(ctx context.Context, graph graph_store.ContextGraphWriter, limits LocationLimitResolver, recordBudget func(*resolver.ValueBindingBudgetError) error) error {
	nodes, err := graph_store.ReadNodesByKindStrict(ctx, graph, basetypes.KindLocal)
	if err != nil {
		return err
	}
	writes := map[string][]*basetypes.Node{}
	readNodes := map[string]*basetypes.Node{}
	bindings := map[string][]*basetypes.Node{}
	references := map[string][]*basetypes.Node{}
	for node := range nodes {
		owner, _ := node.Meta[basetypes.MetaCallerCallable].(string)
		object, _ := node.Meta[basetypes.MetaMemoryLocation].(string)
		if object == "" || owner == "" {
			continue
		}
		switch node.Meta[basetypes.MetaValueAccess] {
		case basetypes.ValueAccessBind:
			references[owner] = append(references[owner], node)
			if target, ok := node.Meta[basetypes.MetaValueBindingTarget].(string); ok && target != "" {
				bindings[target] = append(bindings[target], node)
			}
		case basetypes.ValueAccessWrite:
			writes[owner] = append(writes[owner], node)
		case basetypes.ValueAccessRead:
			readNodes[node.ID] = node
		}
	}
	reads := map[string][]*basetypes.Node{}
	flows, err := graph_store.ReadEdgesByKindStrict(ctx, graph, basetypes.EdgeValueFlow)
	if err != nil {
		return err
	}
	var objects []string
	for edge := range flows {
		read := readNodes[edge.To]
		if read == nil || edge.From != read.Meta[basetypes.MetaMemoryLocation] {
			continue
		}
		if len(reads[edge.From]) == 0 {
			objects = append(objects, edge.From)
		}
		reads[edge.From] = append(reads[edge.From], read)
	}
	objectNodes, err := graph_store.ReadNodesByIDsWithoutValueFlowDiagnosticsStrict(ctx, graph, objects)
	if err != nil {
		return err
	}
	for _, id := range objects {
		if node := objectNodes[id]; node == nil || node.Kind != basetypes.KindParam {
			delete(reads, id)
		}
	}
	arguments, err := graph_store.ReadEdgesByKindStrict(ctx, graph, basetypes.EdgeArgOf)
	if err != nil {
		return err
	}
	var argumentEdges []*basetypes.Edge
	for argument := range arguments {
		argumentEdges = append(argumentEdges, argument)
	}
	if err := expandForwardedLocationReads(ctx, graph, reads, argumentEdges, limits, recordBudget); err != nil {
		return err
	}
	var additions []*basetypes.Edge
	for _, argument := range argumentEdges {
		if err := ctx.Err(); err != nil {
			return err
		}
		fact := basetypes.DataflowFactFromEdge(argument)
		if len(reads[argument.To]) == 0 {
			continue
		}
		policy := valueflow.DefaultLimits()
		if limits != nil {
			policy, err = limits(fact.CallerCallable)
			if err != nil {
				return err
			}
		}
		state, err := reachingLocationState(writes[fact.CallerCallable], references[fact.CallerCallable], argument, policy)
		if err != nil {
			return err
		}
		if state.Truncated() {
			budget := valueBindingBudgetError("parameter_location_state", locationBudgetDiagnostic(argument, fact.CallerCallable, argument.From, "parameter location state exceeded one or more configured bounds"), "local_value_flow_state", 0, 0)
			handled, recordErr := handleValueBindingBudget(recordBudget, budget)
			if recordErr != nil {
				return recordErr
			}
			if !handled {
				return budget
			}
			continue
		}
		var callAdditions []*basetypes.Edge
		truncated := false
		for _, read := range reads[argument.To] {
			location := locationFromNode(read)
			location.ObjectID, location.OwnerID = objectAtLocationCall(bindings[argument.From], argument), fact.CallerCallable
			for _, value := range state.Read(location) {
				edge := graphcopy.CloneEdge(argument)
				edge.From, edge.To = value.ID, read.ID
				edge.Meta[basetypes.MetaValueAccess] = basetypes.ValueAccessRead
				edge.Meta[basetypes.MetaValueProof] = basetypes.ValueProofCandidate
				edge.Meta[basetypes.MetaCandidate] = true
				edge.Meta[basetypes.MetaMemoryLocation] = location.ObjectID
				callAdditions = append(callAdditions, edge)
			}
			if state.Truncated() {
				budget := valueBindingBudgetError("parameter_location_read", locationBudgetDiagnostic(argument, fact.CallerCallable, argument.From, "parameter location read exceeded the configured value bound"), "max_values", 0, 0)
				handled, recordErr := handleValueBindingBudget(recordBudget, budget)
				if recordErr != nil {
					return recordErr
				}
				if !handled {
					return budget
				}
				truncated = true
				break
			}
		}
		if !truncated {
			additions = append(additions, callAdditions...)
		}
	}
	if err := materializeFactoryReads(ctx, graph, factoryReadContext{reads: readNodes, writes: writes, references: references, limits: limits, recordBudget: recordBudget}); err != nil {
		return err
	}
	for _, edge := range additions {
		if err := graph.AddEdgeContext(ctx, edge); err != nil {
			return err
		}
	}
	return nil
}

func locationBudgetDiagnostic(argument *basetypes.Edge, owner, nodeID, message string) basetypes.StageDiagnostic {
	if argument == nil {
		return basetypes.StageDiagnostic{Code: basetypes.GapValueBindingBudget, Symbol: owner, NodeID: nodeID, Message: message, Count: 1}
	}
	return basetypes.StageDiagnostic{Code: basetypes.GapValueBindingBudget, FilePath: argument.SourceFile, Symbol: owner, NodeID: nodeID,
		Line: argument.Line, Column: argument.SourceCol, Message: message, Count: 1}
}

// objectAtLocationCall selects the latest actual reference binding before this invocation.
func objectAtLocationCall(bindings []*basetypes.Node, call *basetypes.Edge) string {
	object := call.From
	var latest *basetypes.Node
	for _, binding := range bindings {
		if binding.FilePath != call.SourceFile || binding.StartLine > call.Line || (binding.StartLine == call.Line && binding.StartCol >= call.SourceCol) {
			continue
		}
		if latest != nil && (latest.StartLine > binding.StartLine || latest.StartLine == binding.StartLine && latest.StartCol > binding.StartCol) {
			continue
		}
		latest = binding
		object, _ = binding.Meta[basetypes.MetaMemoryLocation].(string)
	}
	return object
}

// reachingLocationState replays bounded writes before this call, including constant kills.
func reachingLocationState(writes, references []*basetypes.Node, call *basetypes.Edge, limits valueflow.Limits) (*valueflow.State, error) {
	sort.SliceStable(writes, func(i, j int) bool {
		if writes[i].StartLine != writes[j].StartLine {
			return writes[i].StartLine < writes[j].StartLine
		}
		return writes[i].StartCol < writes[j].StartCol
	})
	state, err := valueflow.NewBounded(limits)
	if err != nil {
		return nil, err
	}
	for _, reference := range references {
		if locationBeforeCall(reference, call) {
			replayPossibleObjects(state, reference)
		}
	}
	for _, write := range writes {
		if write.FilePath != call.SourceFile || write.StartLine > call.Line || (write.StartLine == call.Line && write.StartCol >= call.SourceCol) {
			continue
		}
		candidate := write.Meta[basetypes.MetaValueProof] == basetypes.ValueProofCandidate
		replayPossibleObjects(state, write)
		state.Write(locationFromNode(write), []valueflow.Value{{ID: write.ID, Candidate: candidate}}, candidate)
	}
	return state, nil
}

// locationBeforeCall excludes aliases established by a later invocation or another file.
func locationBeforeCall(node *basetypes.Node, call *basetypes.Edge) bool {
	return node.FilePath == call.SourceFile && (node.StartLine < call.Line || node.StartLine == call.Line && node.StartCol < call.SourceCol)
}

// replayPossibleObjects restores parser-owned conditional aliases under the shared state bounds.
func replayPossibleObjects(state *valueflow.State, node *basetypes.Node) {
	location := locationFromNode(node)
	for _, object := range basetypes.ValuePossibleObjects(node.Meta) {
		state.JoinObjects(location.OwnerID, location.ObjectID, object)
	}
}

// locationFromNode projects the parser-owned binding into the shared bounded state.
func locationFromNode(node *basetypes.Node) valueflow.Location {
	object, _ := node.Meta[basetypes.MetaMemoryLocation].(string)
	owner, _ := node.Meta[basetypes.MetaCallerCallable].(string)
	field, _ := node.Meta[basetypes.MetaFieldPath].(string)
	key, _ := node.Meta[basetypes.MetaContainerKey].(string)
	return valueflow.Location{ObjectID: object, OwnerID: owner, Field: field, Key: basetypes.ValueKeyFromIdentity(key)}
}
