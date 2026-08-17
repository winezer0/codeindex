package toolscontract

// GraphQueryRequest selects one bounded graph query operation.
type GraphQueryRequest struct {
	QueryType string `json:"query_type"`
	Symbol    string `json:"symbol"`
	Target    string `json:"target,omitempty"`
	Depth     int    `json:"depth,omitempty"`
}

// GraphQueryResult contains structured graph evidence for one operation.
type GraphQueryResult struct {
	QueryType string      `json:"query_type"`
	Node      *NodeInfo   `json:"node,omitempty"`
	Nodes     []NodeInfo  `json:"nodes,omitempty"`
	Paths     []GraphPath `json:"paths,omitempty"`
}
