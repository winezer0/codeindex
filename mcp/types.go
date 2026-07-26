package mcp

import (
	"time"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/others/dataflow"
	"github.com/winezer0/parser/basetypes"
)

// NodeInfo is the compact node shape returned by MCP query tools.
type NodeInfo struct {
	ID          string             `json:"id"`
	Kind        basetypes.NodeKind `json:"kind"`
	Name        string             `json:"name"`
	QualName    string             `json:"qual_name,omitempty"`
	FilePath    string             `json:"file_path,omitempty"`
	StartLine   int                `json:"start_line,omitempty"`
	EndLine     int                `json:"end_line,omitempty"`
	Language    string             `json:"language,omitempty"`
	RepoPrefix  string             `json:"repo_prefix,omitempty"`
	WorkspaceID string             `json:"workspace_id,omitempty"`
	ProjectID   string             `json:"project_id,omitempty"`
}

// EdgeInfo is the compact edge shape returned by MCP query tools.
type EdgeInfo struct {
	From       string             `json:"from"`
	To         string             `json:"to"`
	Kind       basetypes.EdgeKind `json:"kind"`
	SourceFile string             `json:"source_file,omitempty"`
	Line       int                `json:"line,omitempty"`
	Origin     string             `json:"origin,omitempty"`
	Tier       string             `json:"tier,omitempty"`
	Via        string             `json:"via,omitempty"`
}

// StatusResult describes the currently loaded graph database product.
type StatusResult struct {
	State        string                  `json:"state"`
	Ready        bool                    `json:"ready"`
	NodeCount    int                     `json:"node_count"`
	EdgeCount    int                     `json:"edge_count"`
	FileCount    int                     `json:"file_count"`
	RepoPrefixes []string                `json:"repo_prefixes,omitempty"`
	ByKind       map[string]int          `json:"by_kind,omitempty"`
	ByLanguage   map[string]int          `json:"by_language,omitempty"`
	Capabilities map[string]bool         `json:"capabilities"`
	GeneratedAt  time.Time               `json:"generated_at"`
	RepoStats    map[string]GraphSummary `json:"repo_stats,omitempty"`
	RepoIndexes  map[string]RepoIndex    `json:"repo_indexes,omitempty"`
	DBBytes      int64                   `json:"db_bytes,omitempty"`
	WALBytes     int64                   `json:"wal_bytes,omitempty"`
}

// GraphSummary contains per-repository graph counts.
type GraphSummary struct {
	TotalNodes int            `json:"total_nodes"`
	TotalEdges int            `json:"total_edges"`
	ByKind     map[string]int `json:"by_kind,omitempty"`
	ByLanguage map[string]int `json:"by_language,omitempty"`
}

// RepoIndex contains persisted freshness metadata for one repository.
type RepoIndex struct {
	IndexedSHA        string `json:"indexed_sha,omitempty"`
	Dirty             bool   `json:"dirty"`
	IndexedAt         int64  `json:"indexed_at,omitempty"`
	WorkspaceFP       string `json:"workspace_fp,omitempty"`
	NodeCount         int    `json:"node_count,omitempty"`
	EdgeCount         int    `json:"edge_count,omitempty"`
	ExtractorVersions string `json:"extractor_versions,omitempty"`
}

// SearchSymbolsRequest configures symbol search.
type SearchSymbolsRequest struct {
	Query      string               `json:"query"`
	Limit      int                  `json:"limit,omitempty"`
	RepoPrefix string               `json:"repo_prefix,omitempty"`
	Kinds      []basetypes.NodeKind `json:"kinds,omitempty"`
}

// SymbolSearchHit is a ranked symbol search result.
type SymbolSearchHit struct {
	Node     NodeInfo   `json:"node"`
	Score    float64    `json:"score"`
	InEdges  []EdgeInfo `json:"in_edges,omitempty"`
	OutEdges []EdgeInfo `json:"out_edges,omitempty"`
}

// SymbolContextRequest identifies a symbol and limits edge expansion.
type SymbolContextRequest struct {
	ID        string               `json:"id,omitempty"`
	Query     string               `json:"query,omitempty"`
	MaxEdges  int                  `json:"max_edges,omitempty"`
	EdgeKinds []basetypes.EdgeKind `json:"edge_kinds,omitempty"`
}

// SymbolContextResult describes a symbol with nearby graph evidence.
type SymbolContextResult struct {
	Node      NodeInfo   `json:"node"`
	InEdges   []EdgeInfo `json:"in_edges,omitempty"`
	OutEdges  []EdgeInfo `json:"out_edges,omitempty"`
	Callers   []NodeInfo `json:"callers,omitempty"`
	Callees   []NodeInfo `json:"callees,omitempty"`
	DataFlows []EdgeInfo `json:"data_flows,omitempty"`
}

// FileSummaryRequest identifies a file graph slice.
type FileSummaryRequest struct {
	FilePath string `json:"file_path"`
}

// FileSummaryResult summarizes a file-level subgraph.
type FileSummaryResult struct {
	FilePath          string         `json:"file_path"`
	FileNode          *NodeInfo      `json:"file_node,omitempty"`
	Symbols           []NodeInfo     `json:"symbols,omitempty"`
	Imports           []EdgeInfo     `json:"imports,omitempty"`
	Calls             []EdgeInfo     `json:"calls,omitempty"`
	DataFlows         []EdgeInfo     `json:"data_flows,omitempty"`
	SensitiveAPICount int            `json:"sensitive_api_count"`
	KindCounts        map[string]int `json:"kind_counts,omitempty"`
}

// CallQueryRequest configures caller or callee lookup.
type CallQueryRequest struct {
	Symbol string `json:"symbol"`
	Depth  int    `json:"depth,omitempty"`
	Limit  int    `json:"limit,omitempty"`
}

// CallQueryResult contains reachable call nodes and edges.
type CallQueryResult struct {
	Root  NodeInfo   `json:"root"`
	Nodes []NodeInfo `json:"nodes,omitempty"`
	Edges []EdgeInfo `json:"edges,omitempty"`
}

// CallPathRequest asks for bounded call paths between two symbols.
type CallPathRequest struct {
	Source   string `json:"source"`
	Target   string `json:"target"`
	MaxDepth int    `json:"max_depth,omitempty"`
	Limit    int    `json:"limit,omitempty"`
}

// CallPathResult contains ordered node paths and call edges.
type CallPathResult struct {
	Paths []GraphPath `json:"paths,omitempty"`
}

// GraphPath is an ordered graph traversal path.
type GraphPath struct {
	NodeIDs []string   `json:"node_ids"`
	Edges   []EdgeInfo `json:"edges,omitempty"`
}

// FlowBetweenRequest configures data-flow path lookup.
type FlowBetweenRequest struct {
	SourceID string `json:"source_id"`
	SinkID   string `json:"sink_id"`
	MaxDepth int    `json:"max_depth,omitempty"`
	Limit    int    `json:"limit,omitempty"`
	MinTier  string `json:"min_tier,omitempty"`
}

// FlowBetweenResult contains data-flow paths.
type FlowBetweenResult struct {
	Paths []dataflow.Path `json:"paths,omitempty"`
}

// TaintPathsRequest configures taint path lookup.
type TaintPathsRequest struct {
	SourcePattern string `json:"source_pattern"`
	SinkPattern   string `json:"sink_pattern"`
	MaxDepth      int    `json:"max_depth,omitempty"`
	Limit         int    `json:"limit,omitempty"`
	MinTier       string `json:"min_tier,omitempty"`
}

// TaintPathsResult contains taint findings.
type TaintPathsResult struct {
	Findings []dataflow.TaintFinding `json:"findings,omitempty"`
}

// SensitiveAPIRule describes one sink matching rule.
type SensitiveAPIRule struct {
	ID       string             `json:"id"`
	Name     string             `json:"name"`
	Kind     basetypes.NodeKind `json:"kind,omitempty"`
	Risk     string             `json:"risk"`
	Category string             `json:"category"`
}

// SensitiveAPIFinding reports one sensitive API use with graph evidence.
type SensitiveAPIFinding struct {
	Rule     SensitiveAPIRule `json:"rule"`
	Sink     NodeInfo         `json:"sink"`
	Callers  []NodeInfo       `json:"callers,omitempty"`
	InEdges  []EdgeInfo       `json:"in_edges,omitempty"`
	OutEdges []EdgeInfo       `json:"out_edges,omitempty"`
}

// AuditSensitiveAPIRequest configures sensitive API matching.
type AuditSensitiveAPIRequest struct {
	Rules []SensitiveAPIRule `json:"rules,omitempty"`
	Limit int                `json:"limit,omitempty"`
}

// AuditSensitiveAPIResult contains sensitive API findings.
type AuditSensitiveAPIResult struct {
	Findings []SensitiveAPIFinding `json:"findings,omitempty"`
}

// FindEntrypointsRequest configures entry point discovery.
type FindEntrypointsRequest struct {
	RepoPrefix   string `json:"repo_prefix,omitempty"`
	IncludeTests bool   `json:"include_tests,omitempty"`
	Limit        int    `json:"limit,omitempty"`
}

// EntrypointFinding describes one framework or runtime entry point.
type EntrypointFinding struct {
	Node     NodeInfo   `json:"node"`
	Kinds    []string   `json:"kinds"`
	Evidence []EdgeInfo `json:"evidence,omitempty"`
}

// FindEntrypointsResult contains discovered entry points.
type FindEntrypointsResult struct {
	Findings []EntrypointFinding `json:"findings,omitempty"`
}

// DeadCodeCandidatesRequest configures structural dead-code discovery.
type DeadCodeCandidatesRequest struct {
	RepoPrefix   string `json:"repo_prefix,omitempty"`
	IncludeTests bool   `json:"include_tests,omitempty"`
	Limit        int    `json:"limit,omitempty"`
}

// DeadCodeCandidate describes a symbol without a valid call-site reference.
type DeadCodeCandidate struct {
	Node   NodeInfo `json:"node"`
	Reason string   `json:"reason"`
}

// DeadCodeCandidatesResult contains structural dead-code candidates.
type DeadCodeCandidatesResult struct {
	Candidates []DeadCodeCandidate `json:"candidates,omitempty"`
}

// AuditRule describes a registered audit rule.
type AuditRule struct {
	ID       string             `json:"id"`
	Name     string             `json:"name"`
	Kind     basetypes.NodeKind `json:"kind,omitempty"`
	RuleType string             `json:"rule_type"`
	Risk     string             `json:"risk,omitempty"`
	Category string             `json:"category,omitempty"`
}

// ListAuditRulesRequest configures audit-rule filtering.
type ListAuditRulesRequest struct {
	RuleType string `json:"rule_type,omitempty"`
}

// ListAuditRulesResult contains registered audit rules.
type ListAuditRulesResult struct {
	Rules []AuditRule `json:"rules,omitempty"`
}

// RiskHotspotsRequest configures function and method hotspot discovery.
type RiskHotspotsRequest struct {
	RepoPrefix string `json:"repo_prefix,omitempty"`
	Limit      int    `json:"limit,omitempty"`
}

// RiskHotspot describes an explainable static-analysis priority signal, not a vulnerability.
type RiskHotspot struct {
	Node                NodeInfo `json:"node"`
	Score               float64  `json:"score"`
	FanIn               int      `json:"fan_in"`
	FanOut              int      `json:"fan_out"`
	SensitiveAPIHits    int      `json:"sensitive_api_hits"`
	EntrypointReachable bool     `json:"entrypoint_reachable"`
	PageRank            float64  `json:"page_rank,omitempty"`
	Factors             []string `json:"factors"`
}

// RiskHotspotsResult contains ranked, explainable static-analysis priorities.
type RiskHotspotsResult struct {
	Hotspots []RiskHotspot `json:"hotspots,omitempty"`
	Formula  string        `json:"formula"`
}

// DependencyImpactRequest configures bounded reverse dependency traversal.
type DependencyImpactRequest struct {
	Target     string `json:"target"`
	MaxDepth   int    `json:"max_depth,omitempty"`
	Limit      int    `json:"limit,omitempty"`
	ScanBudget int    `json:"scan_budget,omitempty"`
}

// DependencyImpactResult contains affected nodes, evidence paths, and budget state.
type DependencyImpactResult struct {
	Root             NodeInfo    `json:"root"`
	Affected         []NodeInfo  `json:"affected,omitempty"`
	Paths            []GraphPath `json:"paths,omitempty"`
	ScannedEdges     int         `json:"scanned_edges"`
	Truncated        bool        `json:"truncated"`
	TruncationReason string      `json:"truncation_reason,omitempty"`
}

// ExplainNodeEdgesRequest identifies a node and bounds its adjacent edge output.
type ExplainNodeEdgesRequest struct {
	ID       string `json:"id,omitempty"`
	Query    string `json:"query,omitempty"`
	MaxEdges int    `json:"max_edges,omitempty"`
}

// EdgeExplanation groups evidence edges by their stable graph meaning.
type EdgeExplanation struct {
	Kind        basetypes.EdgeKind `json:"kind"`
	Description string             `json:"description"`
	Edges       []EdgeInfo         `json:"edges,omitempty"`
}

// ExplainNodeEdgesResult contains grouped, explainable adjacent graph evidence.
type ExplainNodeEdgesResult struct {
	Node  NodeInfo          `json:"node"`
	Edges []EdgeExplanation `json:"edges,omitempty"`
}

func graphSummary(stats graph_store.GraphStats) GraphSummary {
	return GraphSummary{
		TotalNodes: stats.TotalNodes,
		TotalEdges: stats.TotalEdges,
		ByKind:     stats.ByKind,
		ByLanguage: stats.ByLanguage,
	}
}
