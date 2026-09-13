package modulelink

import (
	"context"
	"reflect"
	"sort"
	"strconv"
	"strings"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// ReconcileBindingDependencies replaces the owned projection with the desired edge set.
func ReconcileBindingDependencies(ctx context.Context, writer graph_store.MutationWriter, current, desired []*basetypes.Edge) (basetypes.EdgeMutationResult, error) {
	if ctx == nil {
		return basetypes.EdgeMutationResult{}, graph_store.ErrNilContext
	}
	if writer == nil {
		return basetypes.EdgeMutationResult{}, nil
	}
	oldByKey := ownedDependencyEdges(current)
	newByKey := edgeIndex(desired)
	mutation := basetypes.EdgeMutation{}
	for key, old := range oldByKey {
		incoming, exists := newByKey[key]
		if !exists {
			mutation.RemoveKeys = append(mutation.RemoveKeys, key)
			continue
		}
		if !reflect.DeepEqual(old, incoming) {
			mutation.UpsertEdges = append(mutation.UpsertEdges, incoming)
		}
		delete(newByKey, key)
	}
	for _, edge := range newByKey {
		mutation.UpsertEdges = append(mutation.UpsertEdges, edge)
	}
	sortMutation(&mutation)
	if len(mutation.RemoveKeys) == 0 && len(mutation.UpsertEdges) == 0 {
		return basetypes.EdgeMutationResult{}, nil
	}
	return writer.ApplyEdgeMutationContext(ctx, mutation)
}

func ownedDependencyEdges(edges []*basetypes.Edge) map[basetypes.EdgeKey]*basetypes.Edge {
	owned := make(map[basetypes.EdgeKey]*basetypes.Edge)
	for _, edge := range edges {
		if edge != nil && edge.Kind == basetypes.EdgeDependsOnModule && edge.Meta != nil && edge.Meta[basetypes.MetaProvenance] == manifestDependencyProvenance {
			owned[basetypes.EdgeKeyOf(edge)] = edge
		}
	}
	return owned
}

func edgeIndex(edges []*basetypes.Edge) map[basetypes.EdgeKey]*basetypes.Edge {
	indexed := make(map[basetypes.EdgeKey]*basetypes.Edge, len(edges))
	for _, edge := range edges {
		if edge != nil {
			indexed[basetypes.EdgeKeyOf(edge)] = edge
		}
	}
	return indexed
}

func sortMutation(mutation *basetypes.EdgeMutation) {
	sort.Slice(mutation.RemoveKeys, func(i, j int) bool {
		return edgeKeyOrder(mutation.RemoveKeys[i]) < edgeKeyOrder(mutation.RemoveKeys[j])
	})
	sort.Slice(mutation.UpsertEdges, func(i, j int) bool {
		return edgeKeyOrder(basetypes.EdgeKeyOf(mutation.UpsertEdges[i])) < edgeKeyOrder(basetypes.EdgeKeyOf(mutation.UpsertEdges[j]))
	})
}

func edgeKeyOrder(key basetypes.EdgeKey) string {
	return strings.Join([]string{key.From, key.To, string(key.Kind), key.FilePath, strconv.Itoa(key.Line), strconv.Itoa(key.SourceCol)}, "\x00")
}
