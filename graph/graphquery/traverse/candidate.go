package traverse

import (
	"context"

	"github.com/winezer0/codeindex/graph/graph_store"
	querypolicy "github.com/winezer0/codeindex/graph/graphquery/policy"
	"github.com/winezer0/codeindex/resolver/calltarget"
	"github.com/winezer0/parser/basetypes"
)

type queryWorkStats struct {
	readEdges, evaluatedEdges, materializedEdges int
	candidateLowerBound                          int
}

// recordCandidateOverflow retains a query-local lower bound without modifying graph evidence.
func recordCandidateOverflow(ctx context.Context, count int) {
	if stats, ok := ctx.Value(queryWorkStatsKey{}).(*queryWorkStats); ok && count > stats.candidateLowerBound {
		stats.candidateLowerBound = count
	}
}

type queryWorkStatsKey struct{}

func withQueryWorkStats(ctx context.Context) (context.Context, *queryWorkStats) {
	stats := &queryWorkStats{}
	return context.WithValue(ctx, queryWorkStatsKey{}, stats), stats
}

func recordQueryWork(ctx context.Context, read, evaluated, materialized int) {
	if stats, ok := ctx.Value(queryWorkStatsKey{}).(*queryWorkStats); ok {
		stats.readEdges += read
		stats.evaluatedEdges += evaluated
		stats.materializedEdges += materialized
	}
}

func edgeMapSize(values map[string][]*basetypes.Edge) int {
	total := 0
	for _, edges := range values {
		total += len(edges)
	}
	return total
}

func expandIncomingPotentialEdgesBatch(ctx context.Context, reader graph_store.ContextQueryReader, nodeIDs []string, edgesByNode map[string][]*basetypes.Edge, policy Policy) (map[string][]*basetypes.Edge, error) {
	if reader == nil || !candidateExpansionEnabled(policy) {
		return edgesByNode, nil
	}
	all, err := incomingCandidateEdges(ctx, reader, nodeIDs)
	if err != nil {
		return nil, err
	}
	maxCandidates := policy.Budget.MaxCandidates
	if maxCandidates <= 0 {
		maxCandidates = basetypes.DefaultPersistedCandidateLimit
	}
	wanted := make(map[string]struct{}, len(nodeIDs))
	for _, nodeID := range nodeIDs {
		if nodeID != "" {
			wanted[nodeID] = struct{}{}
		}
	}
	projections := collectIncomingCandidates(ctx, all, wanted, maxCandidates, policy)
	if err := ctx.Err(); err != nil || len(projections) == 0 {
		return edgesByNode, err
	}
	nodes, err := reader.GetNodesByIDsContext(ctx, nodeIDs)
	if err != nil {
		return nil, err
	}
	constraints := calltarget.NewCandidateConstraintView(reader)
	for _, nodeID := range nodeIDs {
		if nodes[nodeID] == nil {
			continue
		}
		for _, projection := range projections[nodeID] {
			conflict, err := constraints.Conflict(ctx, projection.edge, nodes[nodeID])
			if err != nil {
				return nil, err
			}
			if conflict {
				continue
			}
			clone := *projection.edge
			clone.To = projection.id
			clone.Meta = CloneQueryMeta(projection.edge.Meta)
			clone.Meta[basetypes.MetaCandidateEvidence] = candidateEvidenceForID(projection.edge, projection.id)
			clone.Meta[basetypes.MetaQueryCandidateBranch] = true
			recordQueryWork(ctx, 0, 1, 0)
			if Evaluate(&clone, filterOptions(policy)).Allowed {
				edgesByNode[nodeID] = append(edgesByNode[nodeID], &clone)
				recordQueryWork(ctx, 0, 0, 1)
			}
		}
	}
	return edgesByNode, nil
}

func incomingCandidateEdges(ctx context.Context, reader graph_store.ContextQueryReader, nodeIDs []string) ([]*basetypes.Edge, error) {
	if candidateReader, ok := reader.(graph_store.ContextCandidateEdgeReader); ok {
		return candidateReader.CandidateEdgesByTargetIDsContext(ctx, nodeIDs)
	}
	return graph_store.ReadAllEdgesStrict(ctx, reader)
}

func collectIncomingCandidates(ctx context.Context, edges []*basetypes.Edge, wanted map[string]struct{}, limit int, policy Policy) map[string][]incomingCandidateProjection {
	result := make(map[string][]incomingCandidateProjection)
	for _, edge := range edges {
		if ctx.Err() != nil {
			break
		}
		if edge == nil || !basetypes.IsUnresolvedTarget(edge.To) {
			continue
		}
		if !candidateProjectionAllowed(policy, edge) {
			continue
		}
		candidateIDs := CandidateNodeIDsFromEdge(edge)
		relevantIDs := make([]string, 0, len(candidateIDs))
		for _, candidateID := range candidateIDs {
			if _, exists := wanted[candidateID]; exists {
				relevantIDs = append(relevantIDs, candidateID)
			}
		}
		if len(relevantIDs) > limit {
			recordCandidateOverflow(ctx, len(relevantIDs))
			continue
		}
		for _, candidateID := range relevantIDs {
			result[candidateID] = append(result[candidateID], incomingCandidateProjection{edge: edge, id: candidateID})
		}
	}
	return result
}

type incomingCandidateProjection struct {
	edge *basetypes.Edge
	id   string
}

func candidateExpansionEnabled(policy Policy) bool {
	if !policy.IncludePotentialCandidates && !policy.IncludeDynamicCandidates {
		return false
	}
	return len(policy.Confidence.States) == 0 || ContainsResolutionState(policy.Confidence.States, querypolicy.StatePotential)
}

func candidateEdgeExpansionEnabled(policy Policy, edge *basetypes.Edge) bool {
	if edge != nil && edge.Origin == basetypes.OriginSpeculative {
		return policy.IncludeDynamicCandidates
	}
	return policy.IncludePotentialCandidates
}

// candidateProjectionAllowed applies selectors before candidate work consumes budgets.
func candidateProjectionAllowed(policy Policy, edge *basetypes.Edge) bool {
	if !candidateExpansionEnabled(policy) || !candidateEdgeExpansionEnabled(policy, edge) {
		return false
	}
	opts := filterOptions(policy)
	// Expansion always produces potential state; the expansion gate checked it.
	// Testing the unresolved parent against potential-only filters would reject it.
	opts.Confidence.States = nil
	return Evaluate(edge, opts).Allowed
}

// CandidateNodeIDs returns stable candidate IDs and applies endpoint fallback.
func CandidateNodeIDs(edge *basetypes.Edge, reverse bool) []string {
	if edge == nil {
		return nil
	}
	if evidence := CandidateEvidenceFromEdge(edge); len(evidence) > 0 {
		ids := make([]string, 0, len(evidence))
		seen := make(map[string]struct{}, len(evidence))
		for _, item := range evidence {
			if item.CandidateID == "" {
				continue
			}
			if _, ok := seen[item.CandidateID]; ok {
				continue
			}
			seen[item.CandidateID] = struct{}{}
			ids = append(ids, item.CandidateID)
		}
		if len(ids) > 0 {
			return ids
		}
	}
	if reverse {
		return []string{edge.From}
	}
	return []string{edge.To}
}

// CandidateEvidenceFromEdge reads structured resolver evidence from edge metadata.
func CandidateEvidenceFromEdge(edge *basetypes.Edge) []basetypes.CandidateEvidence {
	if edge == nil || edge.Meta == nil {
		return nil
	}
	values, err := basetypes.DecodeCandidateEvidence(edge.Meta[basetypes.MetaCandidateEvidence])
	if err != nil {
		return nil
	}
	return values
}

// ResolutionSupportsFromEdge reads evidence retained for one confirmed target.
func ResolutionSupportsFromEdge(edge *basetypes.Edge) []basetypes.CandidateSupport {
	if edge == nil || edge.Meta == nil {
		return nil
	}
	values, err := basetypes.DecodeResolutionSupports(edge.Meta[basetypes.MetaResolutionSupports])
	if err != nil {
		return nil
	}
	return values
}

// CandidateExclusionsFromEdge reads explicit candidate conflicts from edge metadata.
func CandidateExclusionsFromEdge(edge *basetypes.Edge) []basetypes.CandidateExclusion {
	if edge == nil || edge.Meta == nil {
		return nil
	}
	values, err := basetypes.DecodeCandidateExclusions(edge.Meta[basetypes.MetaCandidateExclusions])
	if err != nil {
		return nil
	}
	return values
}

// CandidateNodeIDsFromEdge returns candidate IDs with endpoint fallback.
func CandidateNodeIDsFromEdge(edge *basetypes.Edge) []string {
	return CandidateNodeIDs(edge, false)
}

// ExplicitCandidateNodeIDsFromEdge returns only persisted resolver candidates.
func ExplicitCandidateNodeIDsFromEdge(edge *basetypes.Edge) []string {
	if edge == nil {
		return nil
	}
	ids := make([]string, 0)
	seen := make(map[string]struct{})
	for _, item := range CandidateEvidenceFromEdge(edge) {
		if item.CandidateID != "" {
			ids = appendCandidateID(ids, seen, item.CandidateID)
		}
	}
	return ids
}

func appendCandidateID(ids []string, seen map[string]struct{}, id string) []string {
	if id == "" {
		return ids
	}
	if _, exists := seen[id]; exists {
		return ids
	}
	seen[id] = struct{}{}
	return append(ids, id)
}
