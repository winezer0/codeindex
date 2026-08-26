package passes

import (
	"context"
	"strings"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

func dynamicTypeRelations(ctx context.Context, g graph_store.ContextReader) (map[string]map[string]struct{}, error) {
	edges, err := graph_store.ReadAllEdgesStrict(ctx, g)
	if err != nil {
		return nil, err
	}
	nodes, err := graph_store.ReadAllNodesStrict(ctx, g)
	if err != nil {
		return nil, err
	}
	byID := make(map[string]*basetypes.Node, len(nodes))
	for _, node := range nodes {
		if node != nil && node.ID != "" {
			byID[node.ID] = node
		}
	}
	result := make(map[string]map[string]struct{})
	for _, edge := range edges {
		if edge == nil || !dynamicRelationAllowed(edge) {
			continue
		}
		child, parent := byID[edge.From], byID[edge.To]
		childName, parentName := typeName(child), typeName(parent)
		if childName == "" || parentName == "" {
			continue
		}
		key := dynamicTypeKey(child, childName)
		if result[key] == nil {
			result[key] = make(map[string]struct{})
		}
		result[key][parentName] = struct{}{}
	}
	return closeDynamicTypeRelations(result), nil
}

func dynamicRelationAllowed(edge *basetypes.Edge) bool {
	if edge == nil {
		return false
	}
	if edge.Kind == basetypes.EdgeExtends || edge.Kind == basetypes.EdgeImplements {
		return true
	}
	if edge.Kind != basetypes.EdgeComposes || edge.Meta == nil {
		return false
	}
	promotes, _ := edge.Meta[basetypes.MetaPromotesMethods].(bool)
	return promotes
}

func closeDynamicTypeRelations(relations map[string]map[string]struct{}) map[string]map[string]struct{} {
	for key, parents := range relations {
		changed := true
		for changed {
			changed = false
			for parent := range parents {
				for ancestor := range relations[keyForTypeKey(key, parent)] {
					if _, exists := parents[ancestor]; !exists {
						parents[ancestor] = struct{}{}
						changed = true
					}
				}
			}
		}
	}
	return relations
}

func keyForTypeKey(base, name string) string {
	parts := strings.Split(base, "\x00")
	if len(parts) == 0 {
		return name
	}
	parts[len(parts)-1] = name
	return strings.Join(parts, "\x00")
}

func dynamicTypeKey(node *basetypes.Node, name string) string {
	if node == nil {
		return "\x00" + name
	}
	return node.Language + "\x00" + node.RepoPrefix + "\x00" + node.WorkspaceID +
		"\x00" + node.ScopeID + "\x00" + node.ProjectID + "\x00" + node.PkgName + "\x00" + name
}

func typeName(node *basetypes.Node) string {
	if node == nil {
		return ""
	}
	if node.TypeName != "" {
		return strings.TrimPrefix(strings.TrimSpace(node.TypeName), "*")
	}
	return strings.TrimSpace(node.Name)
}
