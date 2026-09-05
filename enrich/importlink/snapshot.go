package importlink

import (
	"context"
	"slices"
	"strings"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

type importReadSnapshot struct {
	edges   []*basetypes.Edge
	files   []*basetypes.Node
	modules []*basetypes.Node
	callers map[string]*basetypes.Node
}

func withImportReadSession(ctx context.Context, g graph_store.ContextGraphWriter, fn func(graph_store.ContextReader) error) error {
	if provider, ok := g.(graph_store.ContextReadSessionProvider); ok {
		return provider.WithContextReadSession(ctx, fn)
	}
	return fn(g)
}
func readImportSnapshot(ctx context.Context, g graph_store.ContextGraphWriter, files, modules, callers bool) (importReadSnapshot, error) {
	var snapshot importReadSnapshot
	err := withImportReadSession(ctx, g, func(reader graph_store.ContextReader) error {
		var err error
		edges, readErr := graph_store.ReadEdgesByKindStrict(ctx, reader, basetypes.EdgeImports)
		err = readErr
		if err != nil {
			return err
		}
		snapshot.edges = slices.Collect(edges)
		if files {
			fileNodes, readErr := graph_store.ReadNodesByKindStrict(ctx, reader, basetypes.KindFile)
			err = readErr
			if err != nil {
				return err
			}
			snapshot.files = slices.Collect(fileNodes)
		}
		if modules {
			moduleNodes, readErr := graph_store.ReadNodesByKindStrict(ctx, reader, basetypes.KindModule)
			err = readErr
			if err != nil {
				return err
			}
			snapshot.modules = slices.Collect(moduleNodes)
		}
		if callers {
			ids := make([]string, 0, len(snapshot.edges))
			seen := make(map[string]struct{}, len(snapshot.edges))
			for _, edge := range snapshot.edges {
				if edge == nil || edge.From == "" {
					continue
				}
				if _, ok := seen[edge.From]; ok {
					continue
				}
				seen[edge.From] = struct{}{}
				ids = append(ids, edge.From)
			}
			snapshot.callers, err = reader.GetNodesByIDsContext(ctx, ids)
			if err != nil {
				return err
			}
		}
		return nil
	})
	return snapshot, err
}
func findFileNodeInNodes(nodes []*basetypes.Node, filePath string) *basetypes.Node {
	for _, node := range nodes {
		if node != nil && (node.FilePath == filePath || node.ID == filePath) {
			return node
		}
	}
	return nil
}
func findFileNodeInDir(nodes []*basetypes.Node, dir string) *basetypes.Node {
	if dir == "." || dir == "" {
		for _, node := range nodes {
			if node != nil && node.FilePath != "" && !strings.Contains(node.FilePath, "/") {
				return node
			}
		}
	}
	prefix := dir + "/"
	for _, node := range nodes {
		if node != nil && node.FilePath != "" && (node.FilePath == dir || strings.HasPrefix(node.FilePath, prefix)) {
			return node
		}
	}
	return nil
}
func findModuleByNodes(nodes []*basetypes.Node, importPath string) *basetypes.Node {
	return findModuleByNodesInScope(nodes, importPath, "")
}
func findModuleByNodesInScope(nodes []*basetypes.Node, importPath, scopeID string) *basetypes.Node {
	var best *basetypes.Node
	bestLen := 0
	var fallback *basetypes.Node
	fallbackLen := 0
	for _, node := range nodes {
		if node == nil || node.Kind != basetypes.KindModule {
			continue
		}
		name := node.Name
		if name == "" {
			name = parseModulePath(node.ID)
		}
		if importPath == name {
			if scopeID == "" || node.ScopeID == scopeID {
				return node
			}
			if fallback == nil {
				fallback = node
			}
		}
		if len(name) > bestLen && strings.HasPrefix(importPath, name+"/") {
			if scopeID == "" || node.ScopeID == scopeID {
				best = node
				bestLen = len(name)
			} else if len(name) > fallbackLen {
				fallback = node
				fallbackLen = len(name)
			}
		}
	}
	if best != nil {
		return best
	}
	if fallback != nil {
		return fallback
	}
	return best
}
func findModuleForEdge(nodes []*basetypes.Node, importPath string, edge *basetypes.Edge) *basetypes.Node {
	scopeID := ""
	if edge != nil {
		scopeID = basetypes.ToNodeFromID(edge.From).ScopeID
	}
	return findModuleByNodesInScope(nodes, importPath, scopeID)
}
