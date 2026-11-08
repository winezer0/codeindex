// Package valueendpoint prepares native graph nodes and binding slots for flow queries.
package valueendpoint

import (
	"github.com/winezer0/codeindex/tools/toolscontract"
)

// Endpoint is a graph endpoint with optional value-flow slot evidence.
type Endpoint struct {
	RootID          string
	ID              string
	Node            *toolscontract.NodeInfo
	Owner           *toolscontract.NodeInfo
	Prefix          []*toolscontract.EdgeInfo
	ReturnIndexes   []int
	ArgumentIndexes []int
	Origin          string
	CarrierNodeIDs  []string
}

// Clone returns an independent endpoint copy.
func (e Endpoint) Clone() Endpoint {
	if e.Node != nil {
		original := e.Node
		node := toolscontract.CloneNodeInfo(*e.Node)
		e.Node = &node
		if e.Owner == original {
			e.Owner = e.Node
		}
	}
	if e.Owner != nil && e.Owner != e.Node {
		owner := toolscontract.CloneNodeInfo(*e.Owner)
		e.Owner = &owner
	}
	prefix := make([]*toolscontract.EdgeInfo, len(e.Prefix))
	for index, edge := range e.Prefix {
		if edge != nil {
			value := toolscontract.CloneEdgeInfo(*edge)
			prefix[index] = &value
		}
	}
	if e.Prefix != nil {
		e.Prefix = prefix
	}
	e.ReturnIndexes = append([]int(nil), e.ReturnIndexes...)
	e.ArgumentIndexes = append([]int(nil), e.ArgumentIndexes...)
	e.CarrierNodeIDs = append([]string(nil), e.CarrierNodeIDs...)
	return e
}
