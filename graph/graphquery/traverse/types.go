package traverse

import (
	"strconv"
	"strings"

	"github.com/winezer0/codeindex/graph/graphquery"
	"github.com/winezer0/parser/basetypes"
)

type taintSourceBinding struct {
	ID            string
	CarrierID     string
	CallSite      string
	Category      string
	ReturnSlot    int
	HasReturnSlot bool
}

type taintCallFrame struct {
	Caller            string
	HasCaller         bool
	Callee            string
	CallSiteID        string
	OccurrenceID      string
	ArgumentSlot      int
	HasArgumentSlot   bool
	ReturnSlots       []int
	Creator           basetypes.CallableCreator
	IndependentReturn bool
}

func callFrameFromEdge(caller string, edge *basetypes.Edge, fact basetypes.DataflowFact, policy Policy) (taintCallFrame, bool) {
	callSite := dataflowCallSite(fact)
	if edge == nil || callSite == "" {
		return taintCallFrame{}, false
	}
	if fact.CallerCallable != "" {
		caller = fact.CallerCallable
	}
	frame := taintCallFrame{
		Caller: caller, Callee: edge.To, CallSiteID: callSite, OccurrenceID: fact.OccurrenceID,
		HasCaller: fact.CallerCallable != "", ArgumentSlot: fact.ArgIndex, HasArgumentSlot: fact.HasArgIndex,
	}
	if (basetypes.ToNodeFromID(edge.To).NodeKind == basetypes.KindParam || fact.ValueAccess == basetypes.ValueAccessRead) && !basetypes.IsUnresolvedTarget(fact.CalleeTarget) && fact.CalleeTarget != "" {
		frame.Callee = fact.CalleeTarget
	}
	frame.ReturnSlots = append(frame.ReturnSlots, policy.SourceReturnIndexes[edge.To]...)
	return frame, true
}

// matchesReturn checks the invocation or its exact recorded creator environment.
func (frame taintCallFrame) matchesReturn(edge *basetypes.Edge, fact basetypes.DataflowFact) bool {
	if basetypes.HasIndependentContentReturn(edge) {
		return false
	}
	if frame.matchesCreatorReturn(edge) {
		return true
	}
	if edge == nil || frame.CallSiteID == "" || dataflowCallSite(fact) != frame.CallSiteID || edge.From != frame.Callee {
		return false
	}
	if frame.HasCaller && fact.CallerCallable != frame.Caller {
		return false
	}
	if frame.OccurrenceID != "" || fact.OccurrenceID != "" {
		if frame.OccurrenceID == "" || frame.OccurrenceID != fact.OccurrenceID {
			return false
		}
	}
	if len(frame.ReturnSlots) == 0 {
		return true
	}
	if !fact.HasReturnIndex {
		return false
	}
	for _, slot := range frame.ReturnSlots {
		if slot == fact.ReturnIndex {
			return true
		}
	}
	return false
}

// matchesArgument verifies the argument edge that entered a callable in a
// reverse traversal after the corresponding return edge was observed.
func (frame taintCallFrame) matchesArgument(edge *basetypes.Edge, fact basetypes.DataflowFact) bool {
	if frame.IndependentReturn {
		return false
	}
	if frame.Creator.Valid() && creatorCallFrame(frame.Creator).matchesArgument(edge, fact) {
		return true
	}
	if edge == nil || edge.Kind != basetypes.EdgeArgOf || frame.CallSiteID == "" || dataflowCallSite(fact) != frame.CallSiteID || (edge.To != frame.Callee && fact.CalleeTarget != frame.Callee) {
		return false
	}
	if frame.HasCaller && fact.CallerCallable != frame.Caller {
		return false
	}
	if frame.OccurrenceID != "" || fact.OccurrenceID != "" {
		return frame.OccurrenceID != "" && frame.OccurrenceID == fact.OccurrenceID
	}
	return true
}

func (frame taintCallFrame) matchesCallContext(edge *basetypes.Edge, fact basetypes.DataflowFact) bool {
	if edge == nil || edge.Kind != basetypes.EdgeCalls || edge.From != frame.Caller || edge.To != frame.Callee {
		return false
	}
	callSite := dataflowCallSite(fact)
	if callSite != "" && frame.CallSiteID != "" && callSite != frame.CallSiteID {
		return false
	}
	if fact.OccurrenceID != "" && frame.OccurrenceID != "" && fact.OccurrenceID != frame.OccurrenceID {
		return false
	}
	return true
}

func reverseCallFrameFromReturn(edge *basetypes.Edge, fact basetypes.DataflowFact) (taintCallFrame, bool) {
	callSite := dataflowCallSite(fact)
	if edge == nil || edge.Kind != basetypes.EdgeReturnsTo || callSite == "" {
		return taintCallFrame{}, false
	}
	frame := taintCallFrame{
		Caller: fact.CallerCallable, HasCaller: fact.CallerCallable != "", Callee: edge.From,
		CallSiteID: callSite, OccurrenceID: fact.OccurrenceID,
		Creator:           basetypes.CallableCreatorFromEdge(edge),
		IndependentReturn: basetypes.HasIndependentContentReturn(edge),
	}
	if fact.HasReturnIndex {
		frame.ReturnSlots = []int{fact.ReturnIndex}
	}
	return frame, true
}

func (binding taintSourceBinding) valid() bool {
	return binding.ID != "" && binding.CarrierID != ""
}

func sourceBindingFromEdge(edge *basetypes.Edge, expectedCaller string) (taintSourceBinding, bool) {
	if edge == nil || edge.Kind != basetypes.EdgeReturnsTo {
		return taintSourceBinding{}, false
	}
	fact := basetypes.DataflowFactFromEdge(edge)
	if !isRequestBindingCategory(fact.SemanticCategory) {
		return taintSourceBinding{}, false
	}
	if expectedCaller != "" && fact.CallerCallable != expectedCaller {
		return taintSourceBinding{}, false
	}
	return returnBindingFromEdge(edge, fact.SemanticCategory)
}

func explicitSourceBindingFromEdge(edge *basetypes.Edge, source string, constraints map[string][]int) (taintSourceBinding, bool) {
	if edge == nil || edge.Kind != basetypes.EdgeReturnsTo || edge.From != source {
		return taintSourceBinding{}, false
	}
	if _, constrained := constraints[source]; !constrained || !sourceReturnIndexMatches(edge, source, constraints) {
		return taintSourceBinding{}, false
	}
	return returnBindingFromEdge(edge, "explicit_source_return")
}

func returnBindingFromEdge(edge *basetypes.Edge, category string) (taintSourceBinding, bool) {
	fact := basetypes.DataflowFactFromEdge(edge)
	callSite := dataflowCallSite(fact)
	binding := taintSourceBinding{
		CarrierID: edge.To, CallSite: callSite, Category: category,
		ReturnSlot: fact.ReturnIndex, HasReturnSlot: fact.HasReturnIndex,
	}
	binding.ID = strings.Join([]string{binding.CallSite, binding.CarrierID, binding.Category, strconv.Itoa(binding.ReturnSlot)}, "\x00")
	return binding, binding.valid()
}

func sourceBindingForState(state pathState, edge *basetypes.Edge, policy Policy) (taintSourceBinding, bool) {
	if state.source.valid() {
		return taintSourceBinding{}, false
	}
	if state.depth == 0 {
		if binding, ok := explicitSourceBindingFromEdge(edge, state.root, policy.SourceReturnIndexes); ok {
			return binding, true
		}
	}
	expectedCaller := ""
	if state.framework.Valid() {
		expectedCaller = state.framework.TargetCallableID
	}
	return sourceBindingFromEdge(edge, expectedCaller)
}

func sourceRequiresBinding(source string, constraints map[string][]int) bool {
	allowed, constrained := constraints[source]
	return constrained && len(allowed) > 0
}

func dataflowCallSite(fact basetypes.DataflowFact) string {
	if fact.CallSiteID != "" {
		return fact.CallSiteID
	}
	if fact.SourceFile == "" || fact.Line <= 0 {
		return ""
	}
	return strings.Join([]string{
		fact.SourceFile, strconv.Itoa(fact.Line), strconv.Itoa(fact.SourceCol), fact.CalleeTarget,
	}, ":")
}

func targetArgIndexMatches(path Path, target string, constraints map[string][]int) bool {
	allowed, constrained := constraints[target]
	if !constrained || len(allowed) == 0 {
		return true
	}
	if len(path.Edges) == 0 {
		return false
	}
	last := path.Edges[len(path.Edges)-1]
	if last == nil || last.Kind != basetypes.EdgeArgOf || last.To != target {
		return false
	}
	fact := basetypes.DataflowFactFromEdge(last)
	if !fact.HasArgIndex {
		return false
	}
	for _, index := range allowed {
		if fact.ArgIndex == index {
			return true
		}
	}
	return false
}

func targetArgumentEdgeMatches(edge *basetypes.Edge, target string, constraints map[string][]int) bool {
	allowed, constrained := constraints[target]
	if !constrained || len(allowed) == 0 {
		return true
	}
	if edge == nil || edge.Kind != basetypes.EdgeArgOf || edge.To != target {
		return false
	}
	fact := basetypes.DataflowFactFromEdge(edge)
	if !fact.HasArgIndex {
		return false
	}
	for _, index := range allowed {
		if fact.ArgIndex == index {
			return true
		}
	}
	return false
}

func sourceReturnIndexMatches(edge *basetypes.Edge, source string, constraints map[string][]int) bool {
	allowed, constrained := constraints[source]
	if !constrained || len(allowed) == 0 {
		return true
	}
	if edge == nil || edge.Kind != basetypes.EdgeReturnsTo {
		return false
	}
	fact := basetypes.DataflowFactFromEdge(edge)
	if !fact.HasReturnIndex {
		return false
	}
	for _, index := range allowed {
		if fact.ReturnIndex == index {
			return true
		}
	}
	return false
}

func isRequestBindingCategory(category string) bool {
	switch category {
	case "query_get", "form_value", "path_value", "header_value", "body_value", "cookie_value", "request_binding":
		return true
	default:
		return false
	}
}

const (
	defaultMaxDepth  = 10
	defaultMaxNodes  = 1000
	defaultMaxEdges  = 10000
	defaultMaxFanout = 1000
)

// TraversalDirection controls the traversal orientation of a graph query.
type TraversalDirection string

const (
	// DirectionOutgoing follows edges from source nodes to reachable nodes.
	DirectionOutgoing TraversalDirection = "forward"
	// DirectionIncoming follows edges from To to From.
	DirectionIncoming TraversalDirection = "backward"
	// DirectionBoth follows incoming and outgoing edges.
	DirectionBoth TraversalDirection = "both"
)

// Request configures bounded subgraph traversal.
type Request struct {
	StartID        string
	Direction      TraversalDirection
	EdgeKinds      []basetypes.EdgeKind
	Budget         Budget
	Confidence     ConfidenceFilter
	ProjectionMode ProjectionMode
}

// Result contains the visited nodes and traversed edges.
type Result struct {
	Nodes      []*basetypes.Node
	Edges      []*basetypes.Edge
	Truncation graphquery.Truncation
}
