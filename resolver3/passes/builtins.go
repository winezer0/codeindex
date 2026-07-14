package passes

import (
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// ResolveBuiltins resolves Go builtin identifiers (make, new, panic, etc.) to canonical nodes.
func ResolveBuiltins(g graph_store.Store) int {
	builtins := map[string]string{
		"make": "builtin:go:make", "new": "builtin:go:new", "panic": "builtin:go:panic",
		"recover": "builtin:go:recover", "len": "builtin:go:len", "cap": "builtin:go:cap",
		"append": "builtin:go:append", "copy": "builtin:go:copy", "delete": "builtin:go:delete",
		"close": "builtin:go:close", "print": "builtin:go:print", "println": "builtin:go:println",
	}
	count := 0
	for _, e := range g.AllEdges() {
		if e.Kind != basetypes.EdgeCalls && e.Kind != basetypes.EdgeReferences {
			continue
		}
		target := builtinTarget(e.To)
		if target == "" {
			continue
		}
		if canonID, ok := builtins[target]; ok {
			e.To = canonID
			// Ensure builtin node exists
			if g.GetNode(canonID) == nil {
				g.AddNode(&basetypes.Node{
					ID: canonID, Kind: basetypes.KindBuiltin, Name: target, Language: "go",
				})
			}
			count++
		}
	}
	return count
}

func builtinTarget(nodeID string) string {
	// Extract bare name from "func::Name" or "meth::Name" patterns
	if idx := lastIndex(nodeID, "::"); idx >= 0 {
		name := nodeID[idx+2:]
		// Strip receiver: (*T).Method → Method
		if dot := lastIndex(name, "."); dot >= 0 {
			name = name[dot+1:]
		}
		return name
	}
	return ""
}

func lastIndex(s, sub string) int {
	for i := len(s) - len(sub); i >= 0; i-- {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}

// ResolveImports resolves import paths to module nodes.
func ResolveImports(g graph_store.Store) int {
	count := 0
	for _, e := range g.AllEdges() {
		if e.Kind != basetypes.EdgeImports {
			continue
		}
		// Find matching module node by import path
		impPath := importPath(e.To)
		if impPath == "" {
			continue
		}
		for _, n := range g.AllNodes() {
			if n == nil || n.Kind != basetypes.KindModule {
				continue
			}
			if n.Name == impPath || n.ID == "module::"+impPath {
				e.To = n.ID
				count++
				break
			}
		}
	}
	return count
}

func importPath(edgeTo string) string {
	// edgeTo format: ext::<path> or import::<path>
	if idx := lastIndex(edgeTo, "::"); idx >= 0 {
		return edgeTo[idx+2:]
	}
	return ""
}
