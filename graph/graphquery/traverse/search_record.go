package traverse

import (
	"context"

	"github.com/winezer0/codeindex/analysiscontract"
	"github.com/winezer0/codeindex/graph/graphquery"
	querypolicy "github.com/winezer0/codeindex/graph/graphquery/policy"
	"github.com/winezer0/parser/basetypes"
)

// pathRecorder retains the immutable selection policy for one enumeration.
type pathRecorder struct {
	ctx            context.Context
	targets        map[string]struct{}
	reverse        bool
	policy         Policy
	boundaries     map[string]struct{}
	unknown        []pathState
	omittedUnknown int
}

// record validates a path before admitting it to the bounded result.
func (recorder *pathRecorder) record(result *QueryResult, state pathState, leaf bool) bool {
	targets, reverse, policy := recorder.targets, recorder.reverse, recorder.policy
	if policy.Profile == basetypes.FlowTaint && !pathMatchesTargetOrigins(state.path, reverse, policy.TargetOrigins) {
		if pathEndsAtUnresolved(state.path) {
			result.BoundaryPaths = append(result.BoundaryPaths, state.path)
		}
		return false
	}
	if policy.Profile == basetypes.FlowTaint && !graphquery.HasValueFlowEvidence(state.path) {
		if pathEndsAtUnresolved(state.path) {
			result.BoundaryPaths = append(result.BoundaryPaths, state.path)
		}
		return false
	}
	if len(targets) > 0 {
		if state.depth == 0 {
			return false
		}
		if _, ok := targets[state.node]; !ok {
			if leaf && pathEndsAtUnresolved(state.path) {
				result.BoundaryPaths = append(result.BoundaryPaths, state.path)
			}
			return false
		}
		if policy.Profile == basetypes.FlowTaint && isContractSource(state.root) && !state.source.valid() {
			result.Gaps = appendQueryGap(result.Gaps, graphquery.QueryGap{Code: gapSourceBindingMissing, From: state.root, To: state.node})
			return false
		}
		if policy.Profile == basetypes.FlowTaint && !isContractSource(state.root) {
			if sourceRequiresBinding(state.root, policy.SourceReturnIndexes) && !state.source.valid() {
				result.Gaps = appendQueryGap(result.Gaps, graphquery.QueryGap{Code: gapSourceBindingMissing, From: state.root, To: state.node})
				return false
			}
		}
		path := state.path
		if reverse {
			path = reversePath(path)
		}
		if policy.Profile == basetypes.FlowTaint {
			matches, known := targetArgIndexState(path, state.node, policy.TargetArgIndexes)
			if !matches {
				if !known {
					code := gapSlotConflict
					if len(path.Edges) > 0 && targetArgumentCallSiteMissing(path.Edges[len(path.Edges)-1], state.node) {
						code = gapCallSiteMissing
					}
					result.Gaps = appendQueryGap(result.Gaps, graphquery.QueryGap{Code: code, From: state.root, To: state.node, Kind: basetypes.EdgeArgOf})
				}
				return false
			}
		}
		appendEnumeratedPath(recorder.ctx, result, path, policy, len(targets) > 0)
		return len(targets) == 1 && policy.ReturnMode != querypolicy.ReturnTopPaths
	}
	_, boundary := recorder.boundaries[state.node]
	if state.depth == 0 || (!leaf && !boundary) {
		return false
	}
	if policy.PreferBoundaryPaths && !boundary {
		if len(recorder.unknown) < policy.Budget.MaxPaths {
			recorder.unknown = append(recorder.unknown, state)
		} else {
			recorder.omittedUnknown++
		}
		return true
	}
	if policy.Profile == basetypes.FlowTaint && isContractSource(state.root) && !state.source.valid() {
		return false
	}
	if policy.Profile == basetypes.FlowTaint && !isContractSource(state.root) {
		if sourceRequiresBinding(state.root, policy.SourceReturnIndexes) && !state.source.valid() {
			return false
		}
	}
	path := state.path
	if reverse {
		path = reversePath(path)
	}
	appendEnumeratedPath(recorder.ctx, result, path, policy, len(targets) > 0)
	recorder.recordStopGap(result, state)
	return boundary
}

// finish retains bounded unknown-source paths after known entries, preserving loss diagnostics.
func (recorder *pathRecorder) finish(result *QueryResult) {
	for _, state := range recorder.unknown {
		path := state.path
		if recorder.reverse {
			path = reversePath(path)
		}
		if len(result.Paths) >= recorder.policy.Budget.MaxPaths {
			recorder.omittedUnknown++
			continue
		}
		appendEnumeratedPath(recorder.ctx, result, path, recorder.policy, false)
		result.Gaps = appendQueryGap(result.Gaps, QueryGap{
			Nature: analysiscontract.DiagnosticMissing, Code: analysiscontract.GapEntrypointUnknown,
			Scope: analysiscontract.GapScopeRoot, From: state.root, BreakpointNodeID: state.node,
			PrefixNodeIDs: append([]string(nil), state.path.Nodes...),
		})
		recorder.recordStopGap(result, state)
	}
	if recorder.omittedUnknown > 0 {
		recordQueryBound(result, graphquery.TruncationPathBudget, 0)
	}
}

// recordStopGap retains a bounded investigation stop without presenting weak identity as budget loss.
func (recorder *pathRecorder) recordStopGap(result *QueryResult, state pathState) {
	if state.stopReason == "" {
		return
	}
	result.Gaps = appendQueryGap(result.Gaps, QueryGap{
		Nature: analysiscontract.DiagnosticMissing, Code: state.stopReason,
		Scope: analysiscontract.GapScopeRoot, From: state.root, BreakpointNodeID: state.node,
		PrefixNodeIDs: append([]string(nil), state.path.Nodes...),
		Truncated:     state.stopReason != analysiscontract.GapEntrypointCycleBoundary && state.stopReason != analysiscontract.GapCandidateIdentityUnproven,
	})
}

// recordCycle retains recursive callers when every continuation was already visited in this path.
func (recorder *pathRecorder) recordCycle(result *QueryResult, state pathState, edges, next int) {
	if recorder.policy.PreferBoundaryPaths && next == 0 && edges > 0 {
		state.stopReason = analysiscontract.GapEntrypointCycleBoundary
		recorder.record(result, state, true)
	}
}
