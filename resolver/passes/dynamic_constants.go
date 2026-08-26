package passes

import (
	"context"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

func dynamicConstantValue(ctx context.Context, g graph_store.ContextReader, edge *basetypes.Edge, name string) string {
	if name == "" {
		return ""
	}
	candidates, err := graph_store.ReadNodesByNameStrict(ctx, g, name)
	if err != nil {
		return ""
	}
	var caller *basetypes.Node
	if edge != nil {
		caller, _ = graph_store.ReadNodeStrict(ctx, g, edge.From)
	}
	ids := make([]string, 0, len(candidates))
	for _, node := range candidates {
		if node != nil && node.Kind == basetypes.KindConstant && sameConstantScope(caller, node) {
			ids = append(ids, node.ID)
		}
	}
	if values, ok := g.(graph_store.ContextConstantValueReader); ok {
		scope := ""
		if caller != nil {
			scope = caller.ScopeID
		}
		resolved, readErr := values.ConstantValuesByNodeIDsContext(ctx, scope, ids)
		if readErr == nil {
			keys := uniqueConstantKeys(resolved)
			if len(keys) == 1 {
				return keys[0]
			}
		}
	}
	keys := make(map[string]struct{})
	for _, node := range candidates {
		if node == nil || node.Kind != basetypes.KindConstant || node.Meta == nil || !sameConstantScope(caller, node) {
			continue
		}
		value, ok := node.Meta[basetypes.MetaValue].(string)
		if !ok {
			continue
		}
		key := normalizeCandidateName(value)
		if key != "" {
			keys[key] = struct{}{}
		}
	}
	if len(keys) == 1 {
		for key := range keys {
			return key
		}
	}
	return ""
}

func sameConstantScope(caller, constant *basetypes.Node) bool {
	if caller == nil || constant == nil {
		return true
	}
	if caller.ScopeID != "" && constant.ScopeID != "" && caller.ScopeID != constant.ScopeID {
		return false
	}
	if caller.Language != "" && constant.Language != "" && caller.Language != constant.Language {
		return false
	}
	return true
}

func uniqueConstantKeys(values map[string]string) []string {
	seen := make(map[string]struct{}, len(values))
	for _, value := range values {
		if key := normalizeCandidateName(value); key != "" {
			seen[key] = struct{}{}
		}
	}
	result := make([]string, 0, len(seen))
	for key := range seen {
		result = append(result, key)
	}
	return result
}
