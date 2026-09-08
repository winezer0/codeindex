package traverse

import (
	"context"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

type queryWorkStats struct {
	readEdges, evaluatedEdges, materializedEdges int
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
		maxCandidates = 8
	}
	wanted := make(map[string]struct{}, len(nodeIDs))
	for _, nodeID := range nodeIDs {
		if nodeID != "" {
			wanted[nodeID] = struct{}{}
		}
	}
	projections := collectIncomingCandidates(ctx, all, wanted, maxCandidates)
	if err := ctx.Err(); err != nil || len(projections) == 0 {
		return edgesByNode, err
	}
	nodes, err := reader.GetNodesByIDsContext(ctx, nodeIDs)
	if err != nil {
		return nil, err
	}
	for _, nodeID := range nodeIDs {
		if nodes[nodeID] == nil {
			continue
		}
		for _, projection := range projections[nodeID] {
			clone := *projection.edge
			clone.To = projection.id
			clone.Meta = CloneQueryMeta(projection.edge.Meta)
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

func collectIncomingCandidates(ctx context.Context, edges []*basetypes.Edge, wanted map[string]struct{}, limit int) map[string][]incomingCandidateProjection {
	result := make(map[string][]incomingCandidateProjection)
	for _, edge := range edges {
		if ctx.Err() != nil {
			break
		}
		if edge == nil || !basetypes.IsUnresolvedTarget(edge.To) {
			continue
		}
		candidateIDs := CandidateNodeIDsFromEdge(edge)
		if len(candidateIDs) > limit {
			candidateIDs = candidateIDs[:limit]
		}
		for _, candidateID := range candidateIDs {
			if _, exists := wanted[candidateID]; exists {
				result[candidateID] = append(result[candidateID], incomingCandidateProjection{edge: edge, id: candidateID})
				break
			}
		}
	}
	return result
}

type incomingCandidateProjection struct {
	edge *basetypes.Edge
	id   string
}

func candidateExpansionEnabled(policy Policy) bool {
	if !policy.IncludeDynamicCandidates {
		return false
	}
	return len(policy.Confidence.States) == 0 || ContainsResolutionState(policy.Confidence.States, StateCandidate)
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
	if ids := candidateIDsFromMeta(edge); len(ids) > 0 {
		return ids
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
	switch typed := edge.Meta[basetypes.MetaCandidateEvidence].(type) {
	case []basetypes.CandidateEvidence:
		return append([]basetypes.CandidateEvidence(nil), typed...)
	case []any:
		return decodeCandidateEvidenceList(typed)
	case []map[string]any:
		out := make([]basetypes.CandidateEvidence, 0, len(typed))
		for _, item := range typed {
			if evidence, ok := decodeCandidateEvidence(item); ok {
				out = append(out, evidence)
			}
		}
		return out
	default:
		return nil
	}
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
	for _, id := range candidateIDsFromMeta(edge) {
		ids = appendCandidateID(ids, seen, id)
	}
	return ids
}

func decodeCandidateEvidenceList(values []any) []basetypes.CandidateEvidence {
	out := make([]basetypes.CandidateEvidence, 0, len(values))
	for _, value := range values {
		if evidence, ok := decodeCandidateEvidence(value); ok {
			out = append(out, evidence)
		}
	}
	return out
}

func decodeCandidateEvidence(value any) (basetypes.CandidateEvidence, bool) {
	mapValue, ok := value.(map[string]any)
	if !ok {
		return basetypes.CandidateEvidence{}, false
	}
	result := basetypes.CandidateEvidence{}
	result.CandidateID, _ = mapValue["candidate_id"].(string)
	if rank, ok := mapValue["rank"].(float64); ok {
		result.Rank = int(rank)
	}
	if rank, ok := mapValue["rank"].(int); ok {
		result.Rank = rank
	}
	result.MatchType, _ = mapValue["match_type"].(string)
	result.Reason, _ = mapValue["reason"].(string)
	result.ImportPath, _ = mapValue["import_path"].(string)
	result.ImportedName, _ = mapValue["imported_name"].(string)
	return result, result.CandidateID != ""
}

func candidateIDsFromMeta(edge *basetypes.Edge) []string {
	if edge == nil || edge.Meta == nil {
		return nil
	}
	switch typed := edge.Meta[basetypes.MetaCandidateIDs].(type) {
	case []string:
		return append([]string(nil), typed...)
	case []any:
		ids := make([]string, 0, len(typed))
		for _, item := range typed {
			if id, ok := item.(string); ok && id != "" {
				ids = append(ids, id)
			}
		}
		return ids
	default:
		return nil
	}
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
