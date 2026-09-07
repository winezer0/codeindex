package traverse

import "github.com/winezer0/parser/basetypes"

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
