package toolscontract

// FindEntrypointsRequest configures entry point discovery.
type FindEntrypointsRequest struct {
	RepoPrefix     string `json:"repo_prefix,omitempty"`
	WorkspaceID    string `json:"workspace_id,omitempty"`
	ProjectID      string `json:"project_id,omitempty"`
	ScopeID        string `json:"scope_id,omitempty"`
	Package        string `json:"package,omitempty"`
	Language       string `json:"language,omitempty"`
	IncludeTests   bool   `json:"include_tests,omitempty"`
	IncludeModules bool   `json:"include_modules,omitempty"`
	Limit          int    `json:"limit,omitempty"`
	Offset         int    `json:"offset,omitempty"`
	ScanBudget     int    `json:"scan_budget,omitempty"`
}

// EntrypointCategory classifies the canonical execution root.
const (
	EntrypointCategoryFunction = "function"
	EntrypointCategoryModule   = "module"
	EntrypointCategoryRoute    = "route"
)

// EntrypointEvidence explains the persisted parser fact used to derive an entry point.
type EntrypointEvidence struct {
	Type       string `json:"type"`
	Detail     string `json:"detail,omitempty"`
	SourceNode string `json:"source_node,omitempty"`
	EdgeKind   string `json:"edge_kind,omitempty"`
}

// EntrypointFinding describes one derived code execution root. Category is one
// of function, module, or route. A route root is represented by its Contract;
// its handler is retained in evidence.
type EntrypointFinding struct {
	Node     NodeInfo             `json:"node"`
	Category string               `json:"category"`
	Kinds    []string             `json:"kinds"`
	Evidence []EntrypointEvidence `json:"evidence,omitempty"`
}

// FindEntrypointsResult contains discovered entry points.
type FindEntrypointsResult struct {
	Findings         []EntrypointFinding `json:"findings,omitempty"`
	Total            int                 `json:"total"`
	TotalExact       bool                `json:"total_exact"`
	ScannedNodes     int                 `json:"scanned_nodes"`
	Truncated        bool                `json:"truncated"`
	TruncationReason string              `json:"truncation_reason,omitempty"`
}
