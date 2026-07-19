package passes

import (
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/langmeta/builtin"
)

// ResolveBuiltins resolves Go builtin identifiers (make, new, panic, etc.) to canonical nodes.
func ResolveBuiltins(g graph_store.Store) int {
	count := 0
	for _, e := range g.AllEdges() {
		if e.Kind != basetypes.EdgeCalls && e.Kind != basetypes.EdgeReferences {
			continue
		}
		target := builtinTarget(e.To)
		if target == "" {
			continue
		}
		if builtin.IsBuiltin(basetypes.LanguageGo, target) {
			tn := builtin.MakeToNode(basetypes.LanguageGo, target)
			canonID := tn.ToNodeID()
			e.To = canonID
			if g.GetNode(canonID) == nil {
				g.AddNode(&basetypes.Node{
					ID:       canonID,
					Kind:     tn.NodeKind,
					Name:     tn.Name,
					Language: tn.Language,
					Meta: map[string]any{
						basetypes.MetaBuiltin: true,
					},
				})
			}
			count++
		}
	}
	return count
}

func builtinTarget(nodeID string) string {
	targetNode := basetypes.ParseToNode(nodeID)
	if targetNode.IsResolved || targetNode.Name == "" {
		return ""
	}
	if targetNode.NodeKind != "" && targetNode.NodeKind != basetypes.KindFunction {
		return ""
	}
	return targetNode.Name
}

// ResolveImports resolves import paths to module nodes.
func ResolveImports(g graph_store.Store) int {
	count := 0
	for _, e := range g.AllEdges() {
		if e.Kind != basetypes.EdgeImports {
			continue
		}
		impPath := importPath(e.To)
		if impPath == "" {
			continue
		}
		for _, n := range g.AllNodes() {
			if n == nil || n.Kind != basetypes.KindModule {
				continue
			}
			if n.Name == impPath || n.PkgName == impPath {
				e.To = n.ID
				count++
				break
			}
		}
	}
	return count
}

func importPath(edgeTo string) string {
	targetNode := basetypes.ParseToNode(edgeTo)
	if targetNode.PkgName != "" {
		return targetNode.PkgName
	}
	if targetNode.Name != "" {
		return targetNode.Name
	}
	return ""
}
