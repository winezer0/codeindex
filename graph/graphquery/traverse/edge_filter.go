package traverse

import (
	"github.com/winezer0/codeindex/analysiscontract"
	"github.com/winezer0/codeindex/graph/repoutils"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/modelutils/graphcopy"
)

type bindingGap struct {
	Code string
	Edge *basetypes.Edge
}

// Keep each rejected edge as evidence; a reason alone cannot identify the
// branch that caused a gap.
func filterOptions(policy Policy) FilterOptions {
	return FilterOptions{
		AllowedKinds:    policy.AllowedKinds,
		AllowedFamilies: policy.AllowedFamilies,
		AllowedLayers:   policy.AllowedLayers,
		Confidence:      policy.Confidence,
	}
}

// filterTaintBindingEdges prevents a shared callable from returning through a
// different invocation. Ownership and node reachability are not value proof.
func filterTaintBindingEdges(state pathState, edges []*basetypes.Edge, reverse bool, policy Policy) ([]*basetypes.Edge, []string) {
	filtered, gaps := filterTaintBindingEdgesWithEvidence(state, edges, reverse, policy)
	codes := make([]string, 0, len(gaps))
	seen := make(map[string]bool, len(gaps))
	for _, gap := range gaps {
		if !seen[gap.Code] {
			seen[gap.Code] = true
			codes = append(codes, gap.Code)
		}
	}
	return filtered, codes
}

func filterTaintBindingEdgesWithEvidence(state pathState, edges []*basetypes.Edge, reverse bool, policy Policy) ([]*basetypes.Edge, []bindingGap) {
	if len(edges) == 0 {
		return edges, nil
	}
	filtered := make([]*basetypes.Edge, 0, len(edges))
	var bindingGaps []bindingGap
	for _, edge := range edges {
		fact := basetypes.DataflowFactFromEdge(edge)
		if !reverse && returnedValueIntoSiblingCall(state, edge) {
			bindingGaps = append(bindingGaps, bindingGap{Code: basetypes.GapValueDefinitionMissing, Edge: edge})
			continue
		}
		if exceedsValueContextBudget(state, edge, reverse, policy) {
			bindingGaps = append(bindingGaps, bindingGap{Code: basetypes.GapValueContextBudget, Edge: edge})
			continue
		}
		if edge != nil && (edge.Kind == basetypes.EdgeReads || edge.Kind == basetypes.EdgeWrites) {
			if gap := memoryBindingGap(edge); gap != "" {
				bindingGaps = append(bindingGaps, bindingGap{Code: gap, Edge: edge})
			} else {
				// Location and owner identify an access, not its written or read value.
				bindingGaps = append(bindingGaps, bindingGap{Code: analysiscontract.GapAccessValueFlowUnproven, Edge: edge})
			}
			continue
		}
		if edge != nil && (edge.Kind == basetypes.EdgeCaptures || isCallbackCandidate(edge)) && !validCallbackProjection(edge) {
			bindingGaps = append(bindingGaps, bindingGap{Code: basetypes.GapCallbackContextUnsupported, Edge: edge})
			continue
		}
		if edge != nil && (edge.Kind == basetypes.EdgeSpawns || ((edge.Kind == basetypes.EdgeCalls || edge.Kind == basetypes.EdgeArgOf) && isAsyncCallMode(fact.Mode))) {
			bindingGaps = append(bindingGaps, bindingGap{Code: gapAsyncContextUnsupported, Edge: edge})
			continue
		}
		if reverse {
			if edge == nil {
				continue
			}
			if state.source.valid() {
				if len(state.callFrames) > 0 {
					if !state.callFrames[len(state.callFrames)-1].matchesCallContext(edge, fact) {
						continue
					}
				} else if edge.Kind != basetypes.EdgeRouteToHandler || !validTaintRouteBinding(edge) || edge.To != state.node {
					continue
				}
				filtered = append(filtered, edge)
				continue
			}
			if state.depth == 0 {
				matches, known := targetArgumentEdgeState(edge, state.root, policy.TargetArgIndexes)
				if !matches {
					if !known {
						code := gapSlotConflict
						if targetArgumentCallSiteMissing(edge, state.root) {
							code = gapCallSiteMissing
						}
						bindingGaps = append(bindingGaps, bindingGap{Code: code, Edge: edge})
					}
					continue
				}
			}
			if len(state.callFrames) > 0 {
				frame := state.callFrames[len(state.callFrames)-1]
				if edge.Kind == basetypes.EdgeArgOf && frame.IndependentReturn {
					continue
				}
				if localCaptureInvocation(edge) && !frame.matchesCaptureInvocation(edge, fact) {
					bindingGaps = append(bindingGaps, bindingGap{Code: gapCallSiteConflict, Edge: edge})
					continue
				}
				if edge.Kind == basetypes.EdgeValueFlow && edge.To == frame.Callee && len(frame.ReturnSlots) > 0 {
					if !fact.HasReturnIndex {
						bindingGaps = append(bindingGaps, bindingGap{Code: gapSlotConflict, Edge: edge})
						continue
					}
					if !returnSlotMatches(frame.ReturnSlots, fact.ReturnIndex) {
						continue
					}
				}
				if edge.Kind == basetypes.EdgeArgOf && !state.callFrames[len(state.callFrames)-1].matchesArgument(edge, fact) {
					bindingGaps = append(bindingGaps, bindingGap{Code: gapCallSiteConflict, Edge: edge})
					continue
				}
			}
			filtered = append(filtered, edge)
			continue
		}
		if edge != nil && edge.Kind == basetypes.EdgeRouteToHandler && !validTaintRouteBinding(edge) {
			bindingGaps = append(bindingGaps, bindingGap{Code: gapInvalidRouteBinding, Edge: edge})
			continue
		}
		if edge == nil || edge.Kind != basetypes.EdgeReturnsTo || basetypes.IsUnresolvedTarget(edge.To) {
			filtered = append(filtered, edge)
			continue
		}
		if state.depth == 0 && edge.From == state.root {
			if sourceRequiresBinding(state.root, policy.SourceReturnIndexes) {
				matches, known := sourceReturnIndexState(edge, state.root, policy.SourceReturnIndexes)
				if !matches {
					if !known {
						bindingGaps = append(bindingGaps, bindingGap{Code: gapSlotConflict, Edge: edge})
					}
					continue
				}
			}
			if _, ok := sourceBindingForState(state, edge, policy); ok {
				filtered = append(filtered, edge)
				continue
			}
			if sourceRequiresBinding(state.root, policy.SourceReturnIndexes) {
				code := gapSourceBindingMissing
				if dataflowCallSite(fact) == "" {
					code = gapCallSiteMissing
				}
				bindingGaps = append(bindingGaps, bindingGap{Code: code, Edge: edge})
				continue
			}
		}
		if len(state.callFrames) > 0 {
			if basetypes.HasIndependentContentReturn(edge) {
				continue
			}
			actual := dataflowCallSite(fact)
			expected := state.callFrames[len(state.callFrames)-1]
			if expected.matchesReturn(edge, fact) {
				filtered = append(filtered, edge)
			} else if state.source.valid() && (creatorBindingConflicts(expected, edge) || !expected.hasKnownDifferentCallSite(fact)) {
				code := gapCallSiteConflict
				if actual == "" || expected.CallSiteID == "" {
					code = gapCallSiteMissing
				}
				bindingGaps = append(bindingGaps, bindingGap{Code: code, Edge: edge})
			}
			continue
		}
		if asyncInternalReturn(state, edge, fact) {
			filtered = append(filtered, edge)
			continue
		}
		if internalSourceReturn(state, edge, fact) {
			candidate := graphcopy.CloneEdge(edge)
			candidate.Meta = graphcopy.CloneMeta(candidate.Meta)
			candidate.Meta[basetypes.MetaCandidate] = true
			candidate.Meta[basetypes.MetaValueProof] = basetypes.ValueProofCandidate
			candidate.Meta[basetypes.MetaValueAssumption] = basetypes.ValueAssumptionOpaqueCall
			filtered = append(filtered, candidate)
			bindingGaps = append(bindingGaps, bindingGap{Code: gapCallSiteMissing, Edge: edge})
			continue
		}
		if state.source.valid() {
			bindingGaps = append(bindingGaps, bindingGap{Code: gapCallSiteMissing, Edge: edge})
		}
	}
	return filtered, bindingGaps
}

func creatorBindingConflicts(frame taintCallFrame, edge *basetypes.Edge) bool {
	creator := basetypes.CallableCreatorFromEdge(edge)
	return creator.Valid() && (frame.Caller != creator.Caller || frame.Callee != creator.Callee ||
		frame.CallSiteID != creator.CallSite || frame.OccurrenceID != creator.Occurrence)
}

// internalSourceReturn retains a possible caller when the source was created inside its callee.
func internalSourceReturn(state pathState, edge *basetypes.Edge, fact basetypes.DataflowFact) bool {
	if !state.source.valid() || edge == nil || fact.CalleeTarget != edge.From || fact.CallerCallable == "" ||
		dataflowCallSite(fact) == "" || fact.OccurrenceID == "" || len(state.path.Edges) == 0 {
		return false
	}
	previous := state.path.Edges[len(state.path.Edges)-1]
	if previous == nil || previous.To != edge.From {
		return false
	}
	returnFact := basetypes.DataflowFactFromEdge(previous)
	if previous.Kind == basetypes.EdgeReturnsTo {
		return returnFact.CallerCallable == edge.From && dataflowCallSite(returnFact) != "" && returnFact.OccurrenceID != ""
	}
	if previous.Kind != basetypes.EdgeValueFlow {
		return false
	}
	return !returnFact.HasReturnIndex || !fact.HasReturnIndex || returnFact.ReturnIndex == fact.ReturnIndex
}

// asyncInternalReturn permits a source inside an admitted callback to reach its own result.
func asyncInternalReturn(state pathState, edge *basetypes.Edge, fact basetypes.DataflowFact) bool {
	if edge == nil || edge.Meta[basetypes.MetaAsyncCallbackInvocation] != true || edge.Meta[basetypes.MetaCandidate] != true ||
		fact.CalleeTarget != edge.From || fact.CallerCallable == "" || dataflowCallSite(fact) == "" || fact.OccurrenceID == "" || len(state.path.Edges) == 0 {
		return false
	}
	previous := state.path.Edges[len(state.path.Edges)-1]
	return previous != nil && previous.Kind == basetypes.EdgeValueFlow && previous.To == edge.From
}

// returnSlotMatches accepts only the requested return alternative when one is bound.
func returnSlotMatches(slots []int, actual int) bool {
	if len(slots) == 0 {
		return true
	}
	for _, slot := range slots {
		if slot == actual {
			return true
		}
	}
	return false
}

// validCallbackProjection accepts only owned, temporary argument and return alternatives.
func validCallbackProjection(edge *basetypes.Edge) bool {
	return edge != nil && (edge.Kind == basetypes.EdgeArgOf || edge.Kind == basetypes.EdgeReturnsTo) &&
		edge.Meta[basetypes.MetaQueryCallbackContext] == true && edge.Meta[basetypes.MetaQueryCandidateBranch] == true &&
		edge.Meta[basetypes.MetaCallableParameterCandidate] == true
}

// isCallbackCandidate identifies explicit callback evidence without guessing callable names.
func isCallbackCandidate(edge *basetypes.Edge) bool {
	if edge == nil {
		return false
	}
	for _, via := range edge.Vias {
		if via == basetypes.ViaCallbackCandidate {
			return true
		}
	}
	context, _ := edge.Meta[basetypes.MetaRefContext].(string)
	return context == basetypes.RefContextCallback
}

func isAsyncCallMode(mode string) bool {
	return mode == "async" || mode == basetypes.MetaModeGoroutine
}

func memoryBindingGap(edge *basetypes.Edge) string {
	if edge == nil || edge.Meta == nil {
		return analysiscontract.GapAccessValueFlowUnproven
	}
	fieldValue, hasField := edge.Meta[basetypes.MetaFieldPath]
	keyValue, hasKey := edge.Meta[basetypes.MetaContainerKey]
	if hasField {
		field, ok := fieldValue.(string)
		if !ok || field == "" {
			return gapFieldBindingMissing
		}
	}
	if hasKey {
		key, ok := keyValue.(string)
		if !ok || key == "" {
			return gapContainerBindingMissing
		}
	}
	location, _ := edge.Meta[basetypes.MetaMemoryLocation].(string)
	owner, _ := edge.Meta[basetypes.MetaCallerCallable].(string)
	if location == "" || owner == "" {
		return analysiscontract.GapAccessValueFlowUnproven
	}
	return ""
}

func validTaintRouteBinding(edge *basetypes.Edge) bool {
	if edge == nil || edge.Kind != basetypes.EdgeRouteToHandler || edge.Meta == nil {
		return false
	}
	derived, ok := edge.Meta[basetypes.MetaDerivedFrom].(basetypes.EdgeKind)
	if !ok {
		value, _ := edge.Meta[basetypes.MetaDerivedFrom].(string)
		derived = basetypes.EdgeKind(value)
	}
	binding, ok := basetypes.FrameworkBindingFromMeta(edge.Meta)
	return derived == basetypes.EdgeProvides && ok && binding.Valid() && binding.Kind == basetypes.FrameworkBindingRoute &&
		binding.SourceContractID == edge.From && binding.RuntimeEntryID == edge.To && binding.TargetCallableID == edge.To
}

func pathEndsAtUnresolved(path Path) bool {
	if len(path.Edges) == 0 {
		return false
	}
	edge := path.Edges[len(path.Edges)-1]
	return edge != nil && basetypes.IsUnresolvedTarget(edge.To)
}

func isContractSource(nodeID string) bool {
	return basetypes.ToNodeFromID(nodeID).NodeKind == basetypes.KindContract
}

func pathHasSourceBinding(path Path) bool {
	for _, edge := range path.Edges {
		if _, ok := sourceBindingFromEdge(edge, ""); ok {
			return true
		}
	}
	return false
}

func taintTransitionAllowed(state pathState, edge *basetypes.Edge, reverse bool, policy Policy) bool {
	if edge == nil || policy.Profile != basetypes.FlowTaint {
		return edge != nil
	}
	if edge.Kind == basetypes.EdgeReads || edge.Kind == basetypes.EdgeWrites {
		return false
	}
	if reverse {
		return true
	}
	if state.depth == 0 && edge.From == state.root {
		if sourceRequiresBinding(state.root, policy.SourceReturnIndexes) {
			_, ok := explicitSourceBindingFromEdge(edge, state.root, policy.SourceReturnIndexes)
			return ok
		}
		if _, ok := sourceBindingFromEdge(edge, ""); ok {
			return true
		}
	}
	if !state.source.valid() {
		return true
	}
	return taintCarrierEdgeForEdge(edge)
}

// returnedValueIntoSiblingCall identifies a return being reused as an unrelated call execution.
func returnedValueIntoSiblingCall(state pathState, edge *basetypes.Edge) bool {
	if edge == nil || edge.Kind != basetypes.EdgeCalls || len(state.path.Edges) == 0 {
		return false
	}
	previous := state.path.Edges[len(state.path.Edges)-1]
	if previous == nil || previous.Kind != basetypes.EdgeValueFlow || previous.To != edge.From {
		return false
	}
	kind := basetypes.ToNodeFromID(previous.From).NodeKind
	return (kind == basetypes.KindLocal || kind == basetypes.KindParam) && basetypes.IsCallableNodeKind(basetypes.ToNodeFromID(previous.To).NodeKind)
}

func taintCarrierEdge(kind basetypes.EdgeKind) bool {
	switch kind {
	case basetypes.EdgeValueFlow, basetypes.EdgeArgOf, basetypes.EdgeReturnsTo,
		basetypes.EdgeCaptures, basetypes.EdgeSends, basetypes.EdgeRecvs:
		return true
	default:
		return false
	}
}

func taintCarrierEdgeForEdge(edge *basetypes.Edge) bool {
	if edge == nil {
		return false
	}
	return taintCarrierEdge(edge.Kind)
}
func policyDiagnostics(policy Policy) []QueryDiagnostic {
	diagnostics := ValidateOptions(filterOptions(policy))
	result := make([]QueryDiagnostic, 0, len(diagnostics))
	for _, diagnostic := range diagnostics {
		result = append(result, QueryDiagnostic{
			Code: diagnostic.Code, Message: diagnostic.Message,
			Family: diagnostic.Family, Layer: diagnostic.Layer, Count: diagnostic.Count,
		})
	}
	return result
}
func relationContext(edge *basetypes.Edge) RelationContext {
	if edge == nil {
		return RelationContext{}
	}
	descriptor, _ := basetypes.DescribeRelation(edge.Kind)
	context := RelationContext{
		Relation:          descriptor,
		Origin:            edge.Origin,
		Confidence:        basetypes.OriginScore(edge.Origin),
		SemanticSource:    metadataString(edge, basetypes.MetaSemanticSource),
		ResolverReason:    metadataString(edge, basetypes.MetaResolverReason),
		CandidateNodeIDs:  ExplicitCandidateNodeIDsFromEdge(edge),
		CandidateEvidence: CandidateEvidenceFromEdge(edge),
		ResolutionState:   ResolutionStateOf(edge),
		Vias:              append([]string(nil), edge.Vias...),
		SourceFile:        edge.SourceFile,
		Line:              edge.Line,
		IsUnresolved:      repoutils.IsUnresolvedTarget(edge.To),
		IsSpeculative:     edge.Origin == basetypes.OriginSpeculative,
	}
	if value, ok := edge.Meta[basetypes.MetaDerivedFrom].(basetypes.EdgeKind); ok {
		context.ProjectionSource = value
	} else if value, ok := edge.Meta[basetypes.MetaDerivedFrom].(string); ok {
		context.ProjectionSource = basetypes.EdgeKind(value)
	}
	return context
}

// RelationContextOf returns auditable query-time context for one edge.
func RelationContextOf(edge *basetypes.Edge) RelationContext {
	return relationContext(edge)
}

// metadataString returns a string metadata value without exposing malformed metadata.
func metadataString(edge *basetypes.Edge, key string) string {
	if edge == nil || edge.Meta == nil {
		return ""
	}
	value, ok := edge.Meta[key].(string)
	if !ok {
		return ""
	}
	return value
}
