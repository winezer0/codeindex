package traverse

import (
	"context"
	"sort"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/resolver/dataflow"
	"github.com/winezer0/parser/basetypes"
)

type callbackFlowQuery struct {
	reader  graph_store.ContextQueryReader
	policy  Policy
	reverse bool
}

// expand creates bounded callback alternatives from native facts at the current frontier.
func (q callbackFlowQuery) expand(ctx context.Context, ids []string, evidence map[string][]*basetypes.Edge) error {
	if !candidateExpansionEnabled(q.policy) || q.policy.Profile != basetypes.FlowTaint {
		return nil
	}
	wanted := make(map[string]bool, len(ids))
	owners := make(map[string]bool)
	for _, id := range ids {
		wanted[id], owners[id] = true, true
	}
	adjacency, err := graph_store.ReadOutEdgesByNodeIDsStrict(ctx, q.reader, ids)
	if err != nil {
		return err
	}
	recordQueryWork(ctx, edgeMapSize(adjacency), 0, 0)
	for _, edges := range adjacency {
		for _, edge := range edges {
			if edge.Kind == basetypes.EdgeParamOf {
				owners[edge.To] = true
			}
		}
	}
	ownerIDs := make([]string, 0, len(owners))
	for id := range owners {
		ownerIDs = append(ownerIDs, id)
	}
	sort.Strings(ownerIDs)
	potential, err := incomingCandidateEdges(ctx, q.reader, ownerIDs)
	if err != nil {
		return err
	}
	recordQueryWork(ctx, len(potential), 0, 0)
	callers := make(map[string]bool)
	for _, edges := range evidence {
		for _, edge := range edges {
			if edge.Meta[basetypes.MetaCallableParameterCandidate] == true {
				if caller, _ := edge.Meta[basetypes.MetaCallerCallable].(string); caller != "" {
					callers[caller] = true
				}
			}
		}
	}
	callerIDs := make([]string, 0, len(callers))
	for caller := range callers {
		callerIDs = append(callerIDs, caller)
	}
	sort.Strings(callerIDs)
	callsByOwner, err := graph_store.ReadOutEdgesByNodeIDsStrict(ctx, q.reader, callerIDs)
	if err != nil {
		return err
	}
	recordQueryWork(ctx, edgeMapSize(callsByOwner), 0, 0)
	for _, edges := range callsByOwner {
		potential = append(potential, edges...)
	}
	unique, err := identityCache(ctx).retain(potential, false)
	if err != nil {
		return err
	}
	for _, call := range unique {
		if err := q.projectCall(ctx, call, wanted, evidence); err != nil {
			return err
		}
	}
	return nil
}

// projectCall preserves unresolved boundaries while adding actual parameter and return alternatives.
func (q callbackFlowQuery) projectCall(ctx context.Context, call *basetypes.Edge, wanted map[string]bool, evidence map[string][]*basetypes.Edge) error {
	if call == nil || call.Kind != basetypes.EdgeCalls || call.Meta[basetypes.MetaCallableParameterCandidate] != true || !candidateEdgeExpansionEnabled(q.policy, call) {
		return nil
	}
	candidates := ExplicitCandidateNodeIDsFromEdge(call)
	limit := q.policy.Budget.MaxCandidates
	if limit <= 0 {
		limit = basetypes.DefaultPersistedCandidateLimit
	}
	if len(candidates) > limit {
		recordCandidateOverflow(ctx, len(candidates))
		return nil
	}
	for _, candidate := range candidates {
		projection, err := dataflow.ProjectCandidateCall(ctx, q.reader, call, candidate)
		if err != nil {
			return err
		}
		recordQueryWork(ctx, projection.ReadEdges, len(projection.Edges), 0)
		for _, edge := range projection.Edges {
			endpoint := edge.From
			if q.reverse {
				endpoint = edge.To
			}
			if wanted[endpoint] {
				evidence[endpoint] = append(evidence[endpoint], edge)
				recordQueryWork(ctx, 0, 0, 1)
			}
		}
	}
	return nil
}
