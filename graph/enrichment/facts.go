package enrichment

import (
	"github.com/winezer0/codeindex/graph/graphquery"
	"github.com/winezer0/parser/basetypes"
	"sort"
	"strings"
)

// mergeFacts retains earlier enhancements of the same base revision without sharing mutable facts.
func mergeFacts(previous, incoming *graphquery.EnrichedFactSet) (*graphquery.EnrichedFactSet, error) {
	merged := graphquery.CloneEnrichedFactSet(incoming)
	if previous == nil || previous.Revision != incoming.Revision {
		return merged, nil
	}
	prior := graphquery.CloneEnrichedFactSet(previous)
	merged.GapCodes = NormalizeGapCodes(append(prior.GapCodes, merged.GapCodes...))
	if prior.CandidateKey == "" && len(prior.GapCodes) > 0 || incoming.CandidateKey == "" && len(incoming.GapCodes) > 0 {
		merged.CandidateKey = ""
	} else {
		merged.CandidateKey = mergeCandidateKeys(prior.CandidateKey, incoming.CandidateKey)
	}
	nodes := make(map[string]int, len(merged.Nodes))
	for index, node := range merged.Nodes {
		if node != nil {
			nodes[node.ID] = index
		}
	}
	for _, node := range prior.Nodes {
		if node == nil {
			continue
		}
		if index, exists := nodes[node.ID]; exists {
			combined, err := graphquery.MergeNodeCompleteness(merged.Nodes[index], node)
			if err != nil {
				return nil, err
			}
			merged.Nodes[index] = combined
		} else {
			nodes[node.ID] = len(merged.Nodes)
			merged.Nodes = append(merged.Nodes, node)
		}
	}
	edges := make(map[string]*basetypes.Edge, len(merged.Edges))
	for _, edge := range merged.Edges {
		if edge != nil {
			edges[basetypes.EdgeOverlayIdentity(edge)] = edge
		}
	}
	for _, edge := range prior.Edges {
		if edge == nil {
			continue
		}
		identity := basetypes.EdgeOverlayIdentity(edge)
		if existing := edges[identity]; existing != nil {
			basetypes.MergeDuplicateEdge(existing, edge)
		} else {
			merged.Edges = append(merged.Edges, edge)
			edges[identity] = edge
		}
	}
	return merged, nil
}

// mergeCandidateKeys canonicalizes the union without losing prior candidate ownership.
func mergeCandidateKeys(previous, incoming string) string {
	seen := make(map[string]bool)
	for _, key := range []string{previous, incoming} {
		for _, part := range strings.Split(key, candidateSetSeparator) {
			if part != "" {
				seen[part] = true
			}
		}
	}
	keys := make([]string, 0, len(seen))
	for key := range seen {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return strings.Join(keys, candidateSetSeparator)
}
