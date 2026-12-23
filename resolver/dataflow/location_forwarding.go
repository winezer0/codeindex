package dataflow

import (
	"context"
	"fmt"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/resolver"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/modelutils/graphcopy"
	"github.com/winezer0/parser/modelutils/valueflow"
)

const (
	forwardedLocationName   = "$forwarded_location_read"
	forwardedLocationFormat = "%s.%s.%s.%s"
)

type locationForwarding struct {
	graph        graph_store.ContextGraphWriter
	reads        map[string][]*basetypes.Node
	limits       LocationLimitResolver
	recordBudget func(*resolver.ValueBindingBudgetError) error
	seen         map[basetypes.EdgeKey]bool
	nodes        map[string]bool
	states       map[string]*forwardedLocationState
}

type forwardedLocationState struct {
	values      *valueflow.State
	limit, work int
}

// expandForwardedLocationReads carries native read requirements through actual parameter bindings.
func expandForwardedLocationReads(ctx context.Context, graph graph_store.ContextGraphWriter, reads map[string][]*basetypes.Node, arguments []*basetypes.Edge, limits LocationLimitResolver, recordBudget func(*resolver.ValueBindingBudgetError) error) error {
	forwarding := locationForwarding{graph: graph, reads: reads, limits: limits, recordBudget: recordBudget, seen: map[basetypes.EdgeKey]bool{}, nodes: map[string]bool{}, states: map[string]*forwardedLocationState{}}
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		changed := false
		for _, argument := range arguments {
			added, err := forwarding.expandArgument(ctx, argument)
			if err != nil {
				return err
			}
			changed = changed || added
		}
		if !changed {
			return nil
		}
	}
}

// expandArgument emits one caller-owned read per source location and actual forwarding call.
func (f *locationForwarding) expandArgument(ctx context.Context, argument *basetypes.Edge) (bool, error) {
	if len(f.reads[argument.To]) == 0 {
		return false, nil
	}
	parameter, err := f.graph.GetNodeContext(ctx, argument.From)
	if err != nil || parameter == nil || parameter.Kind != basetypes.KindParam {
		return false, err
	}
	changed := false
	for _, read := range append([]*basetypes.Node(nil), f.reads[argument.To]...) {
		added, err := f.expandRead(ctx, parameter, argument, read)
		if err != nil {
			return false, err
		}
		changed = changed || added
	}
	return changed, nil
}

// expandRead keeps each nested invocation frame separate instead of bypassing its caller.
func (f *locationForwarding) expandRead(ctx context.Context, parameter *basetypes.Node, argument *basetypes.Edge, read *basetypes.Node) (bool, error) {
	owner := basetypes.DataflowFactFromEdge(argument).CallerCallable
	if owner == "" || argument.SourceFile == "" || argument.Line == 0 || argument.SourceCol == 0 {
		return false, nil
	}
	forwarded := forwardedLocationRead(parameter, argument, read, owner)
	edge := graphcopy.CloneEdge(argument)
	edge.From, edge.To = forwarded.ID, read.ID
	edge.Meta[basetypes.MetaValueAccess] = basetypes.ValueAccessRead
	edge.Meta[basetypes.MetaMemoryLocation] = parameter.ID
	edge.Meta[basetypes.MetaCandidate] = true
	edge.Meta[basetypes.MetaValueProof] = basetypes.ValueProofCandidate
	key := basetypes.EdgeKeyOf(edge)
	if f.seen[key] {
		return false, nil
	}
	admitted, err := f.admitRead(forwarded, owner)
	if err != nil {
		return false, err
	}
	if !admitted {
		return false, nil
	}
	f.seen[key] = true
	added := !f.nodes[forwarded.ID]
	if added {
		if err := f.addRead(ctx, forwarded, parameter.ID); err != nil {
			return false, err
		}
	}
	return added, f.graph.AddEdgeContext(ctx, edge)
}

// stateFor retains one caller-owned policy and the shared bounded location authority.
func (f *locationForwarding) stateFor(owner string) (*forwardedLocationState, error) {
	if state := f.states[owner]; state != nil {
		return state, nil
	}
	limits := valueflow.DefaultLimits()
	var err error
	if f.limits != nil {
		limits, err = f.limits(owner)
		if err != nil {
			return nil, err
		}
	}
	values, err := valueflow.NewBounded(limits)
	if err != nil {
		return nil, err
	}
	state := &forwardedLocationState{values: values, limit: limits.MaxStates}
	f.states[owner] = state
	return state, nil
}

// admitRead bounds symbolic work and delegates location, selector-depth and value limits.
func (f *locationForwarding) admitRead(read *basetypes.Node, owner string) (bool, error) {
	state, err := f.stateFor(owner)
	if err != nil {
		return false, err
	}
	if state.values.Truncated() {
		return false, nil
	}
	state.values.Write(locationFromNode(read), []valueflow.Value{{ID: read.ID, Candidate: true}}, true)
	if state.values.Truncated() || state.work >= state.limit {
		diagnostic := basetypes.StageDiagnostic{Code: basetypes.GapValueBindingBudget, FilePath: read.FilePath, Symbol: owner, NodeID: read.ID,
			Line: read.StartLine, Column: read.StartCol, Message: "forwarded location read exceeded the caller state budget", Count: 1}
		budget := valueBindingBudgetError("forwarded_location_read", diagnostic, "local_value_flow_state", state.work+1, state.limit)
		handled, recordErr := handleValueBindingBudget(f.recordBudget, budget)
		if recordErr != nil {
			return false, recordErr
		}
		if handled {
			return false, nil
		}
		return false, budget
	}
	state.work++
	return true, nil
}

// addRead publishes one source-position fact and its caller-local parameter read.
func (f *locationForwarding) addRead(ctx context.Context, read *basetypes.Node, parameter string) error {
	if err := f.graph.AddNodeContext(ctx, read); err != nil {
		return err
	}
	edge := &basetypes.Edge{From: parameter, To: read.ID, Kind: basetypes.EdgeValueFlow, SourceFile: read.FilePath, Line: read.StartLine, SourceCol: read.StartCol,
		Origin: basetypes.OriginASTInferred, Meta: graphcopy.CloneMeta(read.Meta)}
	if err := f.graph.AddEdgeContext(ctx, edge); err != nil {
		return err
	}
	f.nodes[read.ID] = true
	f.reads[parameter] = append(f.reads[parameter], read)
	return nil
}

// forwardedLocationRead derives stable source-position identity without embedding recursive read IDs.
func forwardedLocationRead(parameter *basetypes.Node, argument *basetypes.Edge, read *basetypes.Node, owner string) *basetypes.Node {
	location := locationFromNode(read)
	node := graph_store.CloneNode(parameter)
	node.Kind, node.Name = basetypes.KindLocal, forwardedLocationName
	node.QualName = fmt.Sprintf(forwardedLocationFormat, owner, parameter.ID, location.Field, location.Key.Identity())
	node.FilePath, node.StartLine, node.StartCol = argument.SourceFile, argument.Line, argument.SourceCol
	node.EndLine, node.EndCol = node.StartLine, node.StartCol
	node.ArgCount = nil
	node.Meta = map[string]any{basetypes.MetaMemoryLocation: parameter.ID, basetypes.MetaCallerCallable: owner,
		basetypes.MetaValueAccess: basetypes.ValueAccessRead, basetypes.MetaFieldPath: location.Field, basetypes.MetaContainerKey: location.Key.Identity(),
		basetypes.MetaValueProof: basetypes.ValueProofCandidate, basetypes.MetaCandidate: true, basetypes.MetaSynthetic: true}
	node.InitNodeID()
	return node
}
