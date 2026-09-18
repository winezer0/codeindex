package chainrender

import (
	"strings"

	"github.com/winezer0/codeindex/tools/toolscontract"
)

const flowPathEdgeLabel = "edge"

// RenderGraphPath renders a compact relation-aware chain from a query path.
func RenderGraphPath(path toolscontract.GraphPath, nodes map[string]toolscontract.NodeInfo) string {
	if len(path.NodeIDs) == 0 {
		return ""
	}
	parts := make([]string, 0, len(path.NodeIDs)*2-1)
	for index, nodeID := range path.NodeIDs {
		parts = append(parts, graphNodeDisplay(nodeID, nodes))
		if index >= len(path.Edges) {
			continue
		}
		kind := string(path.Edges[index].Kind)
		if kind == "" {
			kind = flowPathEdgeLabel
		}
		parts = append(parts, kind)
	}
	return strings.Join(parts, " → ")
}

func graphNodeDisplay(nodeID string, nodes map[string]toolscontract.NodeInfo) string {
	node, ok := nodes[nodeID]
	if !ok {
		return nodeID
	}
	name := node.QualName
	if name == "" {
		name = node.Name
	}
	if name == "" {
		name = node.ID
	}
	return name
}
