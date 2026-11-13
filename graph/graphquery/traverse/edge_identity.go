package traverse

import (
	"encoding/json"
	"fmt"
	"maps"
	"sort"

	"github.com/winezer0/parser/basetypes"
)

// edgeEvidenceKey preserves the full query evidence rather than endpoint topology alone.
func edgeEvidenceKey(edge *basetypes.Edge) string {
	if edge == nil {
		return ""
	}
	clone := *edge
	// Vias are readable provenance channels, explicitly excluded from edge identity.
	clone.Vias = nil
	encoded, err := json.Marshal(clone)
	if err != nil {
		// Unsupported private metadata cannot justify merging independent evidence.
		return fmt.Sprintf("%s\x00%p", basetypes.EdgeOverlayIdentity(edge), edge)
	}
	return string(encoded)
}

// uniqueEdges removes exact query duplicates without discarding binding alternatives.
func uniqueEdges(edges []*basetypes.Edge) []*basetypes.Edge {
	seen := make(map[string]struct{}, len(edges))
	out := make([]*basetypes.Edge, 0, len(edges))
	keys := make(map[*basetypes.Edge]string, len(edges))
	for _, edge := range edges {
		if edge == nil || edge.From == "" || edge.To == "" {
			continue
		}
		key := edgeEvidenceKey(edge)
		if _, exists := seen[key]; exists {
			continue
		}
		seen[key], keys[edge] = struct{}{}, key
		out = append(out, edge)
	}
	sort.SliceStable(out, func(i, j int) bool { return keys[out[i]] < keys[out[j]] })
	return out
}

// convergeCallEdges keeps relation coverage before fan-out, state, and path budgets.
// Taint and non-call relations retain occurrence-specific evidence and bindings.
func convergeCallEdges(edges []*basetypes.Edge, policy Policy) []*basetypes.Edge {
	if policy.Profile != basetypes.FlowCall || len(edges) < 2 {
		return edges
	}
	seen := make(map[string]struct{}, len(edges))
	out := make([]*basetypes.Edge, 0, len(edges))
	for _, edge := range edges {
		if edge == nil || edge.Kind != basetypes.EdgeCalls {
			out = append(out, edge)
			continue
		}
		clone := *edge
		clone.SourceFile, clone.Line, clone.SourceCol = "", 0, 0
		clone.Meta = maps.Clone(edge.Meta)
		delete(clone.Meta, basetypes.MetaCallSiteID)
		delete(clone.Meta, basetypes.MetaOccurrenceID)
		delete(clone.Meta, basetypes.MetaOccurrenceOrdinal)
		if len(clone.Meta) == 0 {
			clone.Meta = nil
		}
		key := edgeEvidenceKey(&clone)
		if _, exists := seen[key]; exists {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, edge)
	}
	return out
}
