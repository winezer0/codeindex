package dataflow

import (
	"context"
	"fmt"
	"strconv"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/resolver"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/langmeta/stdlib"
	"github.com/winezer0/parser/modelutils/graphcopy"
	"github.com/winezer0/parser/modelutils/valueflow"
)

type factoryReadContext struct {
	reads              map[string]*basetypes.Node
	writes, references map[string][]*basetypes.Node
	limits             LocationLimitResolver
	recordBudget       func(*resolver.ValueBindingBudgetError) error
}

type factoryResultContext struct {
	arguments    []*basetypes.Edge
	references   []*basetypes.Node
	limits       LocationLimitResolver
	recordBudget func(*resolver.ValueBindingBudgetError) error
	states       map[string]*valueflow.State
}

type factoryStorageKey struct{ owner, object string }

// materializeFactoryReads replays persisted factory writes before actual local reads under caller limits.
func materializeFactoryReads(ctx context.Context, graph graph_store.ContextGraphWriter, facts factoryReadContext) error {
	objects := map[factoryStorageKey]bool{}
	for owner, writes := range facts.writes {
		for _, write := range writes {
			if write.Name == factoryElementName {
				objects[factoryStorageKey{owner, locationFromNode(write).ObjectID}] = true
			}
		}
	}
	for _, read := range facts.reads {
		if err := ctx.Err(); err != nil {
			return err
		}
		location := locationFromNode(read)
		if !factoryReadObject(objects, read, location) {
			continue
		}
		policy := valueflow.DefaultLimits()
		var err error
		if facts.limits != nil {
			policy, err = facts.limits(location.OwnerID)
			if err != nil {
				return err
			}
		}
		call := &basetypes.Edge{SourceFile: read.FilePath, Line: read.StartLine, SourceCol: read.StartCol}
		state, err := reachingLocationState(facts.writes[location.OwnerID], facts.references[location.OwnerID], call, policy)
		if err != nil {
			return err
		}
		if state.Truncated() {
			budget := valueBindingBudgetError("factory_read_state", locationBudgetDiagnostic(call, location.OwnerID, read.ID, "factory read state exceeded one or more configured bounds"), "local_value_flow_state", 0, 0)
			handled, recordErr := handleValueBindingBudget(facts.recordBudget, budget)
			if recordErr != nil {
				return recordErr
			}
			if !handled {
				return budget
			}
			continue
		}
		definitions := state.Read(location)
		if state.Truncated() {
			budget := valueBindingBudgetError("factory_read_values", locationBudgetDiagnostic(call, location.OwnerID, read.ID, "factory read exceeded the configured value bound"), "max_values", 0, 0)
			handled, recordErr := handleValueBindingBudget(facts.recordBudget, budget)
			if recordErr != nil {
				return recordErr
			}
			if !handled {
				return budget
			}
			continue
		}
		for _, value := range definitions {
			assumption, _ := read.Meta[basetypes.MetaValueAssumption].(string)
			edge := &basetypes.Edge{From: value.ID, To: read.ID, Kind: basetypes.EdgeValueFlow,
				SourceFile: read.FilePath, Line: read.StartLine, SourceCol: read.StartCol, Origin: basetypes.OriginASTInferred,
				Meta: (basetypes.ValueBinding{ObjectID: location.ObjectID, OwnerID: location.OwnerID, Key: location.Key, Field: location.Field,
					Access: basetypes.ValueAccessRead, Candidate: true, Assumption: assumption}).Metadata()}
			if err := graph.AddEdgeContext(ctx, edge); err != nil {
				return err
			}
		}
	}
	return nil
}

// factoryReadObject admits only actual factory storage or its recorded conditional alternatives.
func factoryReadObject(objects map[factoryStorageKey]bool, read *basetypes.Node, location valueflow.Location) bool {
	if objects[factoryStorageKey{location.OwnerID, location.ObjectID}] {
		return true
	}
	for _, object := range basetypes.ValuePossibleObjects(read.Meta) {
		if objects[factoryStorageKey{location.OwnerID, object}] {
			return true
		}
	}
	return false
}

const (
	factoryElementName   = "$factory_element"
	factoryElementFormat = "%s@factory:%s:%d"
)

// materializeContainerFactories interprets exact catalog contracts at actual owned return bindings.
func materializeContainerFactories(ctx context.Context, graph graph_store.ContextGraphWriter, returns, arguments []*basetypes.Edge, limits LocationLimitResolver, recordBudget func(*resolver.ValueBindingBudgetError) error) error {
	bindings, err := graph_store.ReadNodesByKindStrict(ctx, graph, basetypes.KindLocal)
	if err != nil {
		return err
	}
	var references []*basetypes.Node
	for node := range bindings {
		if node.Meta[basetypes.MetaValueAccess] == basetypes.ValueAccessBind {
			references = append(references, node)
		}
	}
	facts := factoryResultContext{arguments: arguments, references: references, limits: limits, recordBudget: recordBudget, states: map[string]*valueflow.State{}}
	callees, err := readAsyncCallees(ctx, graph, returns, nil)
	if err != nil {
		return err
	}
	lookup := asyncReceiverContext{callees: callees}
	for _, result := range returns {
		if err := ctx.Err(); err != nil {
			return err
		}
		target := lookup.callee(result.From)
		if target.SystemLayer != basetypes.SystemLayerStdlib || !target.IsResolved {
			continue
		}
		contract, ok := stdlib.LookupFactoryReturn(target.Language, target.PkgName, target.Name)
		if !ok || !contract.ElementsFromArguments {
			continue
		}
		if err := materializeFactoryResult(ctx, graph, result, facts); err != nil {
			return err
		}
	}
	return nil
}

// materializeFactoryResult joins argument facts only at this exact factory invocation.
func materializeFactoryResult(ctx context.Context, graph graph_store.ContextGraphWriter, result *basetypes.Edge, facts factoryResultContext) error {
	caller, _ := result.Meta[basetypes.MetaCallerCallable].(string)
	state, err := factoryCallerState(caller, facts)
	if err != nil {
		return err
	}
	if state.Truncated() {
		budget := valueBindingBudgetError("factory_result_state", locationBudgetDiagnostic(result, caller, result.To,
			"factory result state exceeded one or more configured bounds"), "local_value_flow_state", 0, 0)
		handled, recordErr := handleValueBindingBudget(facts.recordBudget, budget)
		if recordErr != nil {
			return recordErr
		}
		if !handled {
			return budget
		}
		return nil
	}
	call := *result
	call.From = caller
	for _, reference := range facts.references {
		if !factoryReferenceMatches(reference, result, caller) {
			continue
		}
		for _, argument := range facts.arguments {
			if argument.To != result.From || !sameCandidateCall(&call, argument) {
				continue
			}
			if state.Truncated() {
				break
			}
			if err := addFactoryElement(ctx, graph, reference, argument, state, facts.recordBudget); err != nil {
				return err
			}
		}
	}
	return nil
}

// factoryCallerState shares one configured admission budget across this caller's factory results.
func factoryCallerState(caller string, facts factoryResultContext) (*valueflow.State, error) {
	if state := facts.states[caller]; state != nil {
		return state, nil
	}
	policy := valueflow.DefaultLimits()
	var err error
	if facts.limits != nil {
		policy, err = facts.limits(caller)
		if err != nil {
			return nil, err
		}
	}
	state, err := valueflow.NewBounded(policy)
	if err != nil {
		return nil, err
	}
	facts.states[caller] = state
	return state, nil
}

// factoryReferenceMatches requires the result variable's actual source-anchored object binding.
func factoryReferenceMatches(reference *basetypes.Node, result *basetypes.Edge, caller string) bool {
	return caller != "" && result.SourceCol > 0 && reference.FilePath == result.SourceFile &&
		reference.StartLine == result.Line && reference.StartCol == result.SourceCol &&
		reference.Meta[basetypes.MetaCallerCallable] == caller && reference.Meta[basetypes.MetaValueBindingTarget] == result.To
}

// addFactoryElement records one positional argument as a detached candidate element write.
func addFactoryElement(ctx context.Context, graph graph_store.ContextGraphWriter, reference *basetypes.Node, argument *basetypes.Edge, state *valueflow.State, recordBudget func(*resolver.ValueBindingBudgetError) error) error {
	position, ok := argPositionFromMeta(argument.Meta)
	if !ok || !basetypes.IsKnownParameterIndex(position) {
		return nil
	}
	index := basetypes.ZeroBasedParameterIndexFromParameterIndex(position)
	location := locationFromNode(reference)
	location.Key = valueflow.DecimalIndex(strconv.Itoa(index))
	state.Write(location, []valueflow.Value{{ID: argument.From, Candidate: true}}, true)
	if state.Truncated() {
		budget := valueBindingBudgetError("factory_element_state", locationBudgetDiagnostic(argument, location.OwnerID, argument.From, "factory element state exceeded one or more configured bounds"), "local_value_flow_state", 0, 0)
		handled, recordErr := handleValueBindingBudget(recordBudget, budget)
		if recordErr != nil {
			return recordErr
		}
		if !handled {
			return budget
		}
		return nil
	}
	node := graph_store.CloneNode(reference)
	node.Name = factoryElementName
	node.QualName = fmt.Sprintf(factoryElementFormat, location.OwnerID, reference.ID, position)
	node.Meta = (basetypes.ValueBinding{ObjectID: location.ObjectID, OwnerID: location.OwnerID, Key: location.Key,
		Access: basetypes.ValueAccessWrite, Candidate: true}).Metadata()
	node.Meta[basetypes.MetaSynthetic] = true
	node.InitNodeID()
	if err := graph.AddNodeContext(ctx, node); err != nil {
		return err
	}
	edge := &basetypes.Edge{From: argument.From, To: node.ID, Kind: basetypes.EdgeValueFlow,
		SourceFile: node.FilePath, Line: node.StartLine, SourceCol: node.StartCol, Origin: basetypes.OriginASTInferred,
		Meta: graphcopy.CloneMeta(node.Meta)}
	return graph.AddEdgeContext(ctx, edge)
}
