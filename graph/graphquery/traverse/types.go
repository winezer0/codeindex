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
	if fact.CalleeTarget != "" && !basetypes.IsUnresolvedTarget(fact.CalleeTarget) &&
		(argumentBindsParameter(edge, fact) || fact.ValueAccess == basetypes.ValueAccessRead) {
		frame.Callee = fact.CalleeTarget
	}
	frame.ReturnSlots = append(frame.ReturnSlots, policy.SourceReturnIndexes[edge.To]...)
	return frame, true
}

// argumentBindsParameter recognizes arguments retargeted by the parameter materializer.
// The recorded callee, binding position and actual argument destination remain distinct.
func argumentBindsParameter(edge *basetypes.Edge, fact basetypes.DataflowFact) bool {
	if edge.TargetIdentity().NodeKind == basetypes.KindParam {
		return true
	}
	_, err := basetypes.ParseNativeID(edge.To)
	return err == nil && edge.Kind == basetypes.EdgeArgOf && !edge.HasUnresolvedTarget() &&
		fact.CalleeTarget != edge.To && fact.CallerCallable != "" &&
		(fact.HasArgIndex || edge.Meta[basetypes.MetaArgumentName] != nil)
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
	targetMatches := edge != nil && (edge.To == frame.Callee || fact.CalleeTarget == frame.Callee ||
		basetypes.UnresolvedCallTargetMatches(edge.To, frame.Callee) || basetypes.UnresolvedCallTargetMatches(fact.CalleeTarget, frame.Callee))
	if edge == nil || edge.Kind != basetypes.EdgeArgOf || !targetMatches {
		return false
	}
	// An incomplete return can still constrain its known caller without inventing a call site.
	if frame.CallSiteID == "" && !frame.HasCaller {
		return false
	}
	if frame.CallSiteID != "" && dataflowCallSite(fact) != frame.CallSiteID {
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

// hasKnownDifferentCallSite reports when a binding belongs to another identified invocation.
func (frame taintCallFrame) hasKnownDifferentCallSite(fact basetypes.DataflowFact) bool {
	actual := dataflowCallSite(fact)
	return frame.CallSiteID != "" && actual != "" && frame.CallSiteID != actual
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
	if edge == nil || edge.Kind != basetypes.EdgeReturnsTo || (callSite == "" && fact.CallerCallable == "") {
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
	if !graphquery.IsRequestBindingCategory(fact.SemanticCategory) {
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
	matches, _ := targetArgIndexState(path, target, constraints)
	return matches
}

func targetArgIndexState(path Path, target string, constraints map[string][]int) (matches, known bool) {
	allowed, constrained := constraints[target]
	if !constrained || len(allowed) == 0 {
		return true, true
	}
	if len(path.Edges) == 0 {
		return false, true
	}
	last := path.Edges[len(path.Edges)-1]
	endpointMatches, endpointKnown := targetArgumentEndpointState(last, target)
	if !endpointMatches {
		return false, endpointKnown
	}
	fact := basetypes.DataflowFactFromEdge(last)
	if !fact.HasArgIndex {
		return false, false
	}
	for _, index := range allowed {
		if fact.ArgIndex == index {
			return true, true
		}
	}
	return false, true
}

func targetArgumentEdgeMatches(edge *basetypes.Edge, target string, constraints map[string][]int) bool {
	matches, _ := targetArgumentEdgeState(edge, target, constraints)
	return matches
}

func targetArgumentEdgeState(edge *basetypes.Edge, target string, constraints map[string][]int) (matches, known bool) {
	allowed, constrained := constraints[target]
	if !constrained || len(allowed) == 0 {
		return true, true
	}
	endpointMatches, endpointKnown := targetArgumentEndpointState(edge, target)
	if !endpointMatches {
		return false, endpointKnown
	}
	if edge == nil || edge.Kind != basetypes.EdgeArgOf {
		return false, true
	}
	fact := basetypes.DataflowFactFromEdge(edge)
	if !fact.HasArgIndex {
		return false, false
	}
	for _, index := range allowed {
		if fact.ArgIndex == index {
			return true, true
		}
	}
	return false, true
}

func targetArgumentEndpointState(edge *basetypes.Edge, target string) (matches, known bool) {
	if edge == nil || edge.Kind != basetypes.EdgeArgOf {
		return false, true
	}
	if edge.To == target {
		return true, true
	}
	fact := basetypes.DataflowFactFromEdge(edge)
	if !unresolvedTargetArgumentIdentityMatches(edge, target, fact) {
		return false, true
	}
	if !completeArgumentCallSite(fact) {
		return false, false
	}
	return true, true
}

func targetArgumentCallSiteMissing(edge *basetypes.Edge, target string) bool {
	if edge == nil || edge.Kind != basetypes.EdgeArgOf || edge.To == target {
		return false
	}
	fact := basetypes.DataflowFactFromEdge(edge)
	return unresolvedTargetArgumentIdentityMatches(edge, target, fact) && !completeArgumentCallSite(fact)
}

func unresolvedTargetArgumentIdentityMatches(edge *basetypes.Edge, target string, fact basetypes.DataflowFact) bool {
	return edge != nil && basetypes.UnresolvedCallTargetMatches(edge.To, target) &&
		(fact.CalleeTarget == target || basetypes.UnresolvedCallTargetMatches(fact.CalleeTarget, target))
}

func completeArgumentCallSite(fact basetypes.DataflowFact) bool {
	return fact.CallerCallable != "" && fact.CallSiteID != "" && fact.OccurrenceID != "" &&
		fact.SourceFile != "" && fact.Line > 0 && fact.SourceCol > 0
}

func sourceReturnIndexMatches(edge *basetypes.Edge, source string, constraints map[string][]int) bool {
	matches, _ := sourceReturnIndexState(edge, source, constraints)
	return matches
}

func sourceReturnIndexState(edge *basetypes.Edge, source string, constraints map[string][]int) (matches, known bool) {
	allowed, constrained := constraints[source]
	if !constrained || len(allowed) == 0 {
		return true, true
	}
	if edge == nil || edge.Kind != basetypes.EdgeReturnsTo {
		return false, true
	}
	fact := basetypes.DataflowFactFromEdge(edge)
	if !fact.HasReturnIndex {
		return false, false
	}
	for _, index := range allowed {
		if fact.ReturnIndex == index {
			return true, true
		}
	}
	return false, true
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
