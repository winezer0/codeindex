package contract

const ConfidenceSourceOriginPolicy = "origin_policy"

// GraphQueryRequest selects one bounded graph query operation.
type GraphQueryRequest struct {
	QueryType                string           `json:"query_type"`
	Symbol                   string           `json:"symbol"`
	Target                   string           `json:"target,omitempty"`
	WorkspaceID              string           `json:"workspace_id,omitempty"`
	RepoPrefix               string           `json:"repo_prefix,omitempty"`
	ProjectID                string           `json:"project_id,omitempty"`
	ScopeID                  string           `json:"scope_id,omitempty"`
	Package                  string           `json:"package,omitempty"`
	Language                 string           `json:"language,omitempty"`
	Depth                    int              `json:"depth,omitempty"`
	Confidence               ConfidenceFilter `json:"confidence,omitempty"`
	IncludeDynamicCandidates bool             `json:"include_dynamic_candidates,omitempty"`
}

// GraphQueryResult contains structured graph evidence for one operation.
type GraphQueryResult struct {
	QueryType string      `json:"query_type"`
	Node      *NodeInfo   `json:"node,omitempty"`
	Nodes     []NodeInfo  `json:"nodes,omitempty"`
	Edges     []EdgeInfo  `json:"edges,omitempty"`
	Paths     []GraphPath `json:"paths,omitempty"`
}
