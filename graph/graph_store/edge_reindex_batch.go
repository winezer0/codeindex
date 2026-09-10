package graph_store

import (
	"fmt"

	"github.com/winezer0/parser/basetypes"
)

// NormalizeEdgeReindexes coalesces repeated updates of one working edge before strict validation.
func NormalizeEdgeReindexes(batch []EdgeReindex) ([]EdgeReindex, error) {
	normalized := make([]EdgeReindex, 0, len(batch))
	byOriginal := make(map[*basetypes.Edge]int)
	byOldKey := make(map[basetypes.EdgeKey]int)
	for _, update := range batch {
		if update.Edge == nil {
			continue
		}
		if update.OldKey == nil {
			return nil, fmt.Errorf("edge reindex for %q is missing old key", update.Edge.From)
		}
		index, sameOriginal := byOriginal[update.Original]
		if update.Original != nil && sameOriginal {
			normalized[index].Edge = update.Edge
			continue
		}
		index, sameOldKey := byOldKey[*update.OldKey]
		if sameOldKey {
			return nil, fmt.Errorf("conflicting edge replacements for %q", update.OldKey.From)
		}
		index = len(normalized)
		normalized = append(normalized, update)
		byOldKey[*update.OldKey] = index
		if update.Original != nil {
			byOriginal[update.Original] = index
		}
	}
	return normalized, nil
}

// EdgeMutationFromReindexes converts a normalized replacement batch to the strict mutation DTO.
func EdgeMutationFromReindexes(batch []EdgeReindex) basetypes.EdgeMutation {
	mutation := basetypes.EdgeMutation{
		RemoveKeys:  make([]basetypes.EdgeKey, 0, len(batch)),
		UpsertEdges: make([]*basetypes.Edge, 0, len(batch)),
	}
	for _, update := range batch {
		mutation.RemoveKeys = append(mutation.RemoveKeys, *update.OldKey)
		mutation.UpsertEdges = append(mutation.UpsertEdges, update.Edge)
	}
	return mutation
}

// CommitReindexOriginals publishes successful independent replacements to caller objects.
func CommitReindexOriginals(batch []EdgeReindex) {
	for _, update := range batch {
		if update.Original != nil && update.Edge != nil && update.Original != update.Edge {
			*update.Original = *basetypes.CloneEdge(update.Edge)
		}
	}
}
