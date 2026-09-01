package indexer

import "github.com/winezer0/parser/basetypes"

// rewriteCandidateMetadataIDs keeps unresolved candidate references aligned with
// the scoped node IDs written to the graph.
func rewriteCandidateMetadataIDs(edge *basetypes.Edge, idMap map[string]string) {
	if edge == nil || edge.Meta == nil || len(idMap) == 0 {
		return
	}
	if ids, ok := edge.Meta[basetypes.MetaCandidateIDs].([]string); ok {
		for i, id := range ids {
			if scopedID, exists := idMap[id]; exists {
				ids[i] = scopedID
			}
		}
	}
	switch evidence := edge.Meta[basetypes.MetaCandidateEvidence].(type) {
	case []basetypes.CandidateEvidence:
		for i := range evidence {
			if scopedID, exists := idMap[evidence[i].CandidateID]; exists {
				evidence[i].CandidateID = scopedID
			}
		}
	case []any:
		for _, item := range evidence {
			entry, ok := item.(map[string]any)
			if !ok {
				continue
			}
			candidateID, _ := entry["candidate_id"].(string)
			if scopedID, exists := idMap[candidateID]; exists {
				entry["candidate_id"] = scopedID
			}
		}
	}
}
