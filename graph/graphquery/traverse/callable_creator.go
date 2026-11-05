package traverse

import "github.com/winezer0/parser/basetypes"

// localCaptureInvocation identifies an explicitly materialized local environment transfer.
func localCaptureInvocation(edge *basetypes.Edge) bool {
	return edge != nil && edge.Kind == basetypes.EdgeValueFlow && edge.Meta[basetypes.MetaCallableCaptureInvocation] == true
}

// transitionCaptureFrames reuses the bounded invocation stack for local captured environments.
func transitionCaptureFrames(frames []taintCallFrame, edge *basetypes.Edge, reverse bool, caller string, policy Policy) []taintCallFrame {
	if !localCaptureInvocation(edge) {
		return frames
	}
	fact := basetypes.DataflowFactFromEdge(edge)
	if reverse {
		if len(frames) > 0 && frames[len(frames)-1].matchesCaptureInvocation(edge, fact) {
			return frames[:len(frames)-1]
		}
		return frames
	}
	if frame, ok := callFrameFromEdge(caller, edge, fact, policy); ok {
		return append(frames, frame)
	}
	return frames
}

// matchesCaptureInvocation checks the same real invocation used by ordinary argument frames.
func (frame taintCallFrame) matchesCaptureInvocation(edge *basetypes.Edge, fact basetypes.DataflowFact) bool {
	return localCaptureInvocation(edge) && edge.To == frame.Callee && fact.CallerCallable == frame.Caller &&
		dataflowCallSite(fact) == frame.CallSiteID && frame.CallSiteID != "" && fact.OccurrenceID == frame.OccurrenceID && frame.OccurrenceID != ""
}

// creatorCallFrame adapts the shared producer contract to the existing invocation matcher.
func creatorCallFrame(creator basetypes.CallableCreator) taintCallFrame {
	return taintCallFrame{Caller: creator.Caller, HasCaller: true, Callee: creator.Callee,
		CallSiteID: creator.CallSite, OccurrenceID: creator.Occurrence}
}

// matchesCreatorReturn closes only the factory invocation that created this returned callable.
func (frame taintCallFrame) matchesCreatorReturn(edge *basetypes.Edge) bool {
	if edge == nil || edge.Kind != basetypes.EdgeReturnsTo {
		return false
	}
	creator := basetypes.CallableCreatorFromEdge(edge)
	return creator.Valid() && frame.Caller == creator.Caller && frame.Callee == creator.Callee &&
		frame.CallSiteID == creator.CallSite && frame.OccurrenceID == creator.Occurrence
}
