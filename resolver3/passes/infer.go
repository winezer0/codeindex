package passes

import (
	"strings"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// InferImplements detects interface implementations from method sets.
// For each type node, compare its method set against known interfaces.
func InferImplements(g graph_store.Store) int {
	count := 0
	nodes := g.AllNodes()
	ifaceMethods := map[string]map[string]bool{}
	implMethods := map[string]map[string]bool{}

	for _, n := range nodes {
		if n == nil || n.FilePath == "" {
			continue
		}
		switch n.Kind {
		case basetypes.KindInterface:
			ifaceMethods[n.Name] = extractMethodSetWithInheritance(n, nodes, g)
		case basetypes.KindType:
			implMethods[n.Name] = extractMethodSetWithInheritance(n, nodes, g)
		}
	}

	// Collect existing implements edges to avoid duplicates.
	existing := map[basetypes.EdgeKey]bool{}
	for _, e := range g.AllEdges() {
		if e.Kind == basetypes.EdgeImplements {
			existing[basetypes.EdgeKey{From: e.From, To: e.To, Kind: e.Kind}] = true
		}
	}

	for implName, methods := range implMethods {
		for ifaceName, ifaceM := range ifaceMethods {
			if implementsAll(methods, ifaceM) {
				from := findNodeID(g, implName)
				to := findNodeID(g, ifaceName)
				if from != "" && to != "" {
					key := basetypes.EdgeKey{From: from, To: to, Kind: basetypes.EdgeImplements}
					if existing[key] {
						continue
					}
					g.AddEdge(&basetypes.Edge{
						From: from, To: to, Kind: basetypes.EdgeImplements,
						Origin: basetypes.OriginASTInferred,
					})
					existing[key] = true
					count++
				}
			}
		}
	}
	return count
}

// InferOverrides detects method overrides from parent types.
// For each method, find its owning type, resolve the parent type via EdgeExtends,
// then check if the parent type has a method with the same name.
func InferOverrides(g graph_store.Store) int {
	count := 0

	// Build type → parent type map from EdgeExtends.
	typeParents := map[string]string{}
	for _, e := range g.AllEdges() {
		if e.Kind == basetypes.EdgeExtends && e.From != "" && e.To != "" {
			typeParents[e.From] = e.To
		}
	}

	// Build method → owner type ID map.
	nodes := g.AllNodes()
	methodOwner := map[string]string{}
	for _, n := range nodes {
		if n == nil || n.Kind != basetypes.KindMethod {
			continue
		}
		owner := findMethodOwner(n, nodes)
		if owner != "" {
			methodOwner[n.ID] = owner
		}
	}

	// For each method, check if parent type has a method with the same name.
	for _, n := range nodes {
		if n == nil || n.Kind != basetypes.KindMethod {
			continue
		}
		ownerType := methodOwner[n.ID]
		if ownerType == "" {
			continue
		}
		parentType := typeParents[ownerType]
		if parentType == "" {
			continue
		}
		parentNode := g.GetNode(parentType)
		if parentNode == nil {
			continue
		}
		for _, sibling := range childrenOf(g, parentNode) {
			if sibling.Kind == basetypes.KindMethod && sibling.Name == n.Name && sibling.ID != n.ID {
				g.AddEdge(&basetypes.Edge{
					From: n.ID, To: sibling.ID, Kind: basetypes.EdgeOverrides,
					Origin: basetypes.OriginASTInferred,
				})
				count++
				break
			}
		}
	}
	return count
}

// findMethodOwner returns the ID of the type node that owns the method n.
func findMethodOwner(n *basetypes.Node, all []*basetypes.Node) string {
	for _, c := range all {
		if c == nil || c.Kind != basetypes.KindType {
			continue
		}
		if strings.HasSuffix(n.ID, "::"+c.Name) {
			return c.ID
		}
		if n.FilePath != "" && c.FilePath == n.FilePath && sameReceiver(n, c) {
			return c.ID
		}
	}
	return ""
}

func extractMethodSetWithInheritance(n *basetypes.Node, all []*basetypes.Node, g graph_store.Store) map[string]bool {
	methods := extractMethodSet(n, all)
	// Traverse EdgeExtends to collect inherited methods from parent types.
	collectInheritedMethods(n, all, g, methods)
	return methods
}

// collectInheritedMethods recursively collects methods from parent types via EdgeExtends.
func collectInheritedMethods(n *basetypes.Node, all []*basetypes.Node, g graph_store.Store, methods map[string]bool) {
	for _, e := range g.AllEdges() {
		if e.Kind != basetypes.EdgeExtends || e.From != n.ID {
			continue
		}
		parent := g.GetNode(e.To)
		if parent == nil {
			continue
		}
		for m := range extractMethodSet(parent, all) {
			methods[m] = true
		}
		// Recurse into grandparent types.
		collectInheritedMethods(parent, all, g, methods)
	}
}

func extractMethodSet(n *basetypes.Node, all []*basetypes.Node) map[string]bool {
	methods := map[string]bool{}
	for _, c := range all {
		if c != nil && c.Kind == basetypes.KindMethod {
			if strings.HasSuffix(c.ID, "::"+n.Name) ||
				(n.FilePath != "" && c.FilePath == n.FilePath && sameReceiver(c, n)) {
				methods[c.Name] = true
			}
		}
	}
	return methods
}

func sameReceiver(a, b *basetypes.Node) bool {
	ra, _ := a.Meta[basetypes.MetaReceiver].(string)
	rb, _ := b.Meta[basetypes.MetaReceiver].(string)
	return ra != "" && ra == rb
}

func implementsAll(impl, iface map[string]bool) bool {
	if len(impl) < len(iface) {
		return false
	}
	for m := range iface {
		if !impl[m] {
			return false
		}
	}
	return true
}

// findNodeID searches for a type node by name, preferring nodes in the same
// package path (matching by ID suffix or FilePath).
func findNodeID(g graph_store.Store, name string) string {
	var fallback *basetypes.Node
	for _, n := range g.AllNodes() {
		if n == nil || n.Name != name {
			continue
		}
		if n.Kind == basetypes.KindType || n.Kind == basetypes.KindInterface {
			if fallback == nil {
				fallback = n
			}
			// Prefer nodes that look like they're in the same package
			// (ID suffix matches or has a FilePath).
			if n.FilePath != "" || strings.Contains(n.ID, "::") {
				return n.ID
			}
		}
	}
	if fallback != nil {
		return fallback.ID
	}
	return ""
}

func childrenOf(g graph_store.Store, parent *basetypes.Node) []*basetypes.Node {
	var children []*basetypes.Node
	for _, n := range g.AllNodes() {
		if n != nil && n.ID != parent.ID && n.FilePath == parent.FilePath {
			children = append(children, n)
		}
	}
	return children
}
