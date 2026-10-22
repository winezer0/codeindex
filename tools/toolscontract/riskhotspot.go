package toolscontract

import "time"

// RiskHotspotsRequest configures function and method hotspot discovery.
type RiskHotspotsRequest struct {
	RepoPrefix      string `json:"repo_prefix,omitempty"`
	WorkspaceID     string `json:"workspace_id,omitempty"`
	ProjectID       string `json:"project_id,omitempty"`
	ScopeID         string `json:"scope_id,omitempty"`
	Package         string `json:"package,omitempty"`
	Language        string `json:"language,omitempty"`
	File            string `json:"file,omitempty"`
	NodeKind        string `json:"node_kind,omitempty"`
	EntrypointOnly  bool   `json:"entrypoint_only,omitempty"`
	IncludeExternal bool   `json:"include_external,omitempty"`
	Limit           int    `json:"limit,omitempty"`
	Page            int    `json:"page,omitempty"`
	PageSize        int    `json:"page_size,omitempty"`
}

// HotspotFactorDetail explains one weighted contribution to a hotspot score.
type HotspotFactorDetail struct {
	Name         string  `json:"name"`
	Value        float64 `json:"value"`
	Weight       float64 `json:"weight"`
	Contribution float64 `json:"contribution"`
}

// RiskHotspot describes an explainable static-analysis priority signal, not a vulnerability.
type RiskHotspot struct {
	External            bool                  `json:"external"`
	Node                NodeInfo              `json:"node"`
	Score               float64               `json:"score"`
	FanIn               int                   `json:"fan_in"`
	FanOut              int                   `json:"fan_out"`
	EntrypointReachable bool                  `json:"entrypoint_reachable"`
	Factors             []string              `json:"factors"`
	FactorDetails       []HotspotFactorDetail `json:"factor_details"`
}

// RiskHotspotsResult contains ranked, explainable static-analysis priorities.
// ScannedEdges counts both Calls edges and route Provides edges inspected while
// deriving entrypoint reachability.
type RiskHotspotsResult struct {
	Hotspots           []RiskHotspot       `json:"hotspots,omitempty"`
	Formula            string              `json:"formula"`
	ScoreVersion       string              `json:"score_version"`
	GeneratedAt        time.Time           `json:"generated_at"`
	Filter             RiskHotspotsRequest `json:"filter"`
	Limit              int                 `json:"limit"`
	Total              int                 `json:"total"`
	Page               int                 `json:"page"`
	PageSize           int                 `json:"page_size"`
	TotalPages         int                 `json:"total_pages"`
	HasMore            bool                `json:"has_more"`
	TotalExact         bool                `json:"total_exact"`
	ScannedEdges       int                 `json:"scanned_edges"`
	ReachabilityBudget int                 `json:"reachability_budget"`
	Truncated          bool                `json:"truncated"`
	TruncationReason   string              `json:"truncation_reason,omitempty"`
}
