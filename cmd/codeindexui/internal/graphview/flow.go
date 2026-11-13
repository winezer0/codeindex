package graphview

import (
	"github.com/winezer0/codeindex/tools/toolscontract"
)

// FlowEdges adapts the shared graph presentation contract.
func FlowEdges(values []toolscontract.EdgeInfo) []*Relation {
	result := make([]*Relation, 0, len(values))
	for index := range values {
		result = append(result, PresentRelation(values[index]))
	}
	return result
}

// FlowEdge adapts the shared graph presentation contract.
func FlowEdge(value *toolscontract.EdgeInfo) *Relation {
	if value == nil {
		return nil
	}
	return PresentRelation(*value)
}

// FlowNode maps detached public flow nodes to the temporary application graph contract.
func FlowNode(node toolscontract.NodeInfo) *Node {
	return PresentNode(node)
}
