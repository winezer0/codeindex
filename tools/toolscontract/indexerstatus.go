package toolscontract

import "time"

// StatusResult describes the currently loaded graph database product.
type StatusResult struct {
	State                string                  `json:"state"`
	QueryContractVersion string                  `json:"query_contract_version"`
	Ready                bool                    `json:"ready"`
	NodeCount            int                     `json:"node_count"`
	EdgeCount            int                     `json:"edge_count"`
	FileCount            int                     `json:"file_count"`
	RepoPrefixes         []string                `json:"repo_prefixes,omitempty"`
	ByKind               map[string]int          `json:"by_kind,omitempty"`
	ByLanguage           map[string]int          `json:"by_language,omitempty"`
	Capabilities         map[string]bool         `json:"capabilities"`
	GeneratedAt          time.Time               `json:"generated_at"`
	RepoStats            map[string]GraphSummary `json:"repo_stats,omitempty"`
	RepoIndexes          map[string]RepoIndex    `json:"repo_indexes,omitempty"`
	Scopes               []ScopeInfo             `json:"scopes,omitempty"`
	DBBytes              int64                   `json:"db_bytes,omitempty"`
	WALBytes             int64                   `json:"wal_bytes,omitempty"`
	Preparation          PreparationResult       `json:"preparation"`
}

// PreparationResult describes whether the loaded index is usable without writing it.
type PreparationResult struct {
	State        string   `json:"state"`
	Freshness    string   `json:"freshness"`
	Reasons      []string `json:"reasons,omitempty"`
	Languages    []string `json:"languages,omitempty"`
	RepoCount    int      `json:"repo_count"`
	Capabilities []string `json:"capabilities,omitempty"`
}

// GraphSummary contains per-repository graph counts.
type GraphSummary struct {
	ScopeID     string         `json:"scope_id,omitempty"`
	WorkspaceID string         `json:"workspace_id,omitempty"`
	RepoPrefix  string         `json:"repo_prefix,omitempty"`
	ProjectID   string         `json:"project_id,omitempty"`
	TotalNodes  int            `json:"total_nodes"`
	TotalEdges  int            `json:"total_edges"`
	ByKind      map[string]int `json:"by_kind,omitempty"`
	ByLanguage  map[string]int `json:"by_language,omitempty"`
}

// RepoIndex contains persisted freshness metadata for one repository.
type RepoIndex struct {
	ScopeID                  string `json:"scope_id,omitempty"`
	WorkspaceID              string `json:"workspace_id,omitempty"`
	RepoPrefix               string `json:"repo_prefix,omitempty"`
	ProjectID                string `json:"project_id,omitempty"`
	IndexedSHA               string `json:"indexed_sha,omitempty"`
	Dirty                    bool   `json:"dirty"`
	IndexedAt                int64  `json:"indexed_at,omitempty"`
	WorkspaceFP              string `json:"workspace_fp,omitempty"`
	NodeCount                int    `json:"node_count,omitempty"`
	EdgeCount                int    `json:"edge_count,omitempty"`
	AnalysisContractSnapshot string `json:"analysis_contract_snapshot,omitempty"`
}

// ScopeInfo is the readable scope mapping returned by status and discovery tools.
type ScopeInfo struct {
	ScopeID     string `json:"scope_id"`
	WorkspaceID string `json:"workspace_id"`
	RepoPrefix  string `json:"repo_prefix,omitempty"`
	ProjectID   string `json:"project_id"`
}
