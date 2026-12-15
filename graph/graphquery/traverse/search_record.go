package traverse

import (
	"context"

	"github.com/winezer0/codeindex/graph/graphquery"
	querypolicy "github.com/winezer0/codeindex/graph/graphquery/policy"
	"github.com/winezer0/parser/basetypes"
)

// pathRecorder retains the immutable selection policy for one enumeration.
type pathRecorder struct {
	ctx     context.Context
	targets map[string]struct{}
	reverse bool
	policy  Policy
}

// record validates a path before admitting it to the bounded result.
func (recorder pathRecorder) record(result *QueryResult, state pathState, leaf bool) bool {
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
	if state.depth == 0 || !leaf {
		return false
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
	return false
}
