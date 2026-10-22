// Package synthesis combines file-level supplementary extraction results into contract nodes and edges.
package synthesis

import (
	"path/filepath"

	"github.com/winezer0/codeindex/separser/contractmodel"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/graphrelations"
)

// Append converts Contract to KindContract node and local file provides/consumes edges.
// Parameter result is the current file parsing result, contracts are the extracted contracts; no return value, directly appended to result.
func Append(result *basetypes.ExtractionResult, contracts []contractmodel.Contract) {
	if result == nil {
		return
	}
	for i := range contracts {
		appendOne(result, contracts[i])
	}
	graphrelations.EnsureRouteProvides(result)
}
func appendOne(result *basetypes.ExtractionResult, c contractmodel.Contract) {
	c.FilePath = filepath.ToSlash(c.FilePath)
	if c.ID == "" {
		return
	}
	binding := bindContractSymbol(c, result.Nodes)
	node := contractNode(c, binding)
	if c.Role == contractmodel.RoleProvider && binding.Status == basetypes.ContractBindingResolved && routeProvidesAllowed(c) {
		contractmodel.BindProvider(node, binding.Provider)
	}
	if !hasContractNode(result.Nodes, node.ID) {
		result.AddNode(node)
	}
	for _, edge := range contractSymbolEdges(c, binding.ID) {
		enrichExistingFrameworkBinding(result.Edges, edge)
		result.AddEdge(edge)
	}
}

func enrichExistingFrameworkBinding(edges []*basetypes.Edge, incoming *basetypes.Edge) {
	binding, ok := basetypes.FrameworkBindingFromMeta(incoming.Meta)
	if !ok || !binding.Valid() {
		return
	}
	for _, edge := range edges {
		if edge == nil || edge.From != incoming.From || edge.To != incoming.To || edge.Kind != incoming.Kind {
			continue
		}
		edge.Meta = basetypes.ApplyFrameworkBinding(edge.Meta, binding)
	}
}

// hasContractNode reports whether a synthesized contract node is already present.
func hasContractNode(nodes []*basetypes.Node, id string) bool {
	for _, node := range nodes {
		if node != nil && node.ID == id {
			return true
		}
	}
	return false
}
