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
			ifaceMethods[n.Name] = extractMethodSet(n, nodes)
		case basetypes.KindType:
			implMethods[n.Name] = extractMethodSet(n, nodes)
		}
	}

	for implName, methods := range implMethods {
		for ifaceName, ifaceM := range ifaceMethods {
			if implementsAll(methods, ifaceM) {
				from := findNodeID(g, implName)
				to := findNodeID(g, ifaceName)
				if from != "" && to != "" {
					g.AddEdge(&basetypes.Edge{
						From: from, To: to, Kind: basetypes.EdgeImplements,
						Origin: basetypes.OriginASTInferred,
					})
					count++
				}
			}
		}
	}
	return count
}

// InferOverrides detects method overrides from parent types.
func InferOverrides(g graph_store.Store) int {
	count := 0
	// Build type → parent edges
	parents := map[string]string{}
	for _, e := range g.AllEdges() {
		if e.Kind == basetypes.EdgeExtends && e.From != "" && e.To != "" {
			parents[e.From] = e.To
		}
	}
	// For each method, check if parent has matching signature
	for _, n := range g.AllNodes() {
		if n == nil || n.Kind != basetypes.KindMethod {
			continue
		}
		parentID := parents[n.ID]
		if parentID == "" {
			continue
		}
		parent := g.GetNode(parentID)
		if parent == nil {
			continue
		}
		for _, sibling := range childrenOf(g, parent) {
			if sibling.Name == n.Name && sibling.ID != n.ID {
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
	ra, _ := a.Meta["receiver"].(string)
	rb, _ := b.Meta["receiver"].(string)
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

func findNodeID(g graph_store.Store, name string) string {
	for _, n := range g.AllNodes() {
		if n != nil && n.Name == name {
			return n.ID
		}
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
