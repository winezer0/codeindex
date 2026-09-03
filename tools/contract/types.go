package contract

import (
	"github.com/winezer0/codeindex/others/dataflow"
	"github.com/winezer0/parser/basetypes"
	"time"
)

// ScopeFilter restricts node-oriented queries to one or more exact scope
// dimensions. Empty fields are unrestricted and all non-empty fields use AND.
type ScopeFilter struct {
	WorkspaceID string `json:"workspace_id,omitempty"`
	RepoPrefix  string `json:"repo_prefix,omitempty"`
	ProjectID   string `json:"project_id,omitempty"`
	ScopeID     string `json:"scope_id,omitempty"`
	Package     string `json:"package,omitempty"`
	Language    string `json:"language,omitempty"`
}

// NodeInfo is the compact node shape returned by query tools.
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
	ScopeID     string             `json:"scope_id,omitempty"`
}

// EdgeInfo is the compact edge shape returned by query tools.
type EdgeInfo struct {
	From             string             `json:"from"`
	To               string             `json:"to"`
	Kind             basetypes.EdgeKind `json:"kind"`
	SourceFile       string             `json:"source_file,omitempty"`
	Line             int                `json:"line,omitempty"`
	Origin           string             `json:"origin,omitempty"`
	Vias             []string           `json:"vias,omitempty"`
	Confidence       float64            `json:"confidence,omitempty"`
	ConfidenceSource string             `json:"confidence_source,omitempty"`
	SemanticSource   string             `json:"semantic_source,omitempty"`
	ResolverReason   string             `json:"resolver_reason,omitempty"`
	Speculative      bool               `json:"speculative,omitempty"`
	ResolutionState  string             `json:"resolution_state,omitempty"`
	// CandidateNodeIDs contains explicit resolver candidates for an unresolved
	// or ambiguous relation; it never contains the unresolved endpoint itself.
	CandidateNodeIDs  []string                      `json:"candidate_node_ids,omitempty"`
	CandidateEvidence []basetypes.CandidateEvidence `json:"candidate_evidence,omitempty"`
	CandidateCount    int                           `json:"candidate_count,omitempty"`
	DynamicMechanism  string                        `json:"dynamic_mechanism,omitempty"`
	DynamicExpression string                        `json:"dynamic_expression,omitempty"`
	DynamicKey        string                        `json:"dynamic_key,omitempty"`
	DynamicKeyKind    string                        `json:"dynamic_key_kind,omitempty"`
	DynamicReceiver   string                        `json:"dynamic_receiver,omitempty"`
}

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

// SearchSymbolsRequest configures symbol search.
type SearchSymbolsRequest struct {
	Query       string               `json:"query"`
	Limit       int                  `json:"limit,omitempty"`
	RepoPrefix  string               `json:"repo_prefix,omitempty"`
	WorkspaceID string               `json:"workspace_id,omitempty"`
	ProjectID   string               `json:"project_id,omitempty"`
	ScopeID     string               `json:"scope_id,omitempty"`
	Package     string               `json:"package,omitempty"`
	Language    string               `json:"language,omitempty"`
	Kinds       []basetypes.NodeKind `json:"kinds,omitempty"`
}

// SearchCodeRequest configures graph-aware hybrid code search.
type SearchCodeRequest struct {
	Query       string               `json:"query"`
	Limit       int                  `json:"limit,omitempty"`
	RepoPrefix  string               `json:"repo_prefix,omitempty"`
	WorkspaceID string               `json:"workspace_id,omitempty"`
	ProjectID   string               `json:"project_id,omitempty"`
	ScopeID     string               `json:"scope_id,omitempty"`
	Package     string               `json:"package,omitempty"`
	Language    string               `json:"language,omitempty"`
	Kinds       []basetypes.NodeKind `json:"kinds,omitempty"`
}

// SymbolSearchHit is a ranked symbol search result.
type SymbolSearchHit struct {
	Node            NodeInfo   `json:"node"`
	Score           float64    `json:"score"`
	InEdges         []EdgeInfo `json:"in_edges,omitempty"`
	OutEdges        []EdgeInfo `json:"out_edges,omitempty"`
	ResolutionState string     `json:"resolution_state,omitempty"`
	CandidateCount  int        `json:"candidate_count,omitempty"`
	Recommended     bool       `json:"recommended,omitempty"`
}

// CodeSearchHit is a hybrid search result with recall provenance.
type CodeSearchHit struct {
	Node         NodeInfo   `json:"node"`
	Score        float64    `json:"score"`
	MatchStages  []string   `json:"match_stages,omitempty"`
	MatchedTerms []string   `json:"matched_terms,omitempty"`
	InEdges      []EdgeInfo `json:"in_edges,omitempty"`
	OutEdges     []EdgeInfo `json:"out_edges,omitempty"`
}

// GrepCodeRequest configures bounded raw repository text search.
type GrepCodeRequest struct {
	Pattern         string   `json:"pattern"`
	Path            string   `json:"path,omitempty"`
	Glob            string   `json:"glob,omitempty"`
	CaseInsensitive bool     `json:"case_insensitive,omitempty"`
	MaxResults      int      `json:"max_results,omitempty"`
	AllowedPaths    []string `json:"allowed_paths,omitempty"`
}

// GrepCodeMatch is one raw text search match.
type GrepCodeMatch struct {
	FilePath string `json:"file_path"`
	Line     int    `json:"line"`
	Content  string `json:"content"`
}

// GrepCodeResult contains raw matches and bounded-search state.
type GrepCodeResult struct {
	Matches   []GrepCodeMatch `json:"matches,omitempty"`
	Truncated bool            `json:"truncated"`
}

// SymbolContextRequest identifies a symbol and limits edge expansion.
type SymbolContextRequest struct {
	ID          string               `json:"id,omitempty"`
	Query       string               `json:"query,omitempty"`
	WorkspaceID string               `json:"workspace_id,omitempty"`
	RepoPrefix  string               `json:"repo_prefix,omitempty"`
	ProjectID   string               `json:"project_id,omitempty"`
	ScopeID     string               `json:"scope_id,omitempty"`
	Package     string               `json:"package,omitempty"`
	Language    string               `json:"language,omitempty"`
	MaxEdges    int                  `json:"max_edges,omitempty"`
	EdgeKinds   []basetypes.EdgeKind `json:"edge_kinds,omitempty"`
}

// SymbolContextResult describes a symbol with nearby graph evidence.
type SymbolContextResult struct {
	Node          NodeInfo   `json:"node"`
	InEdges       []EdgeInfo `json:"in_edges,omitempty"`
	OutEdges      []EdgeInfo `json:"out_edges,omitempty"`
	Callers       []NodeInfo `json:"callers,omitempty"`
	Callees       []NodeInfo `json:"callees,omitempty"`
	DataFlows     []EdgeInfo `json:"data_flows,omitempty"`
	Uncertainties []string   `json:"uncertainties,omitempty"`
}

// EnclosingCallableRequest identifies a graph node whose owning callable is required.
type EnclosingCallableRequest struct {
	ID string `json:"id"`
}

// EnclosingCallableRangeRequest identifies a source range whose owning callable is required.
type EnclosingCallableRangeRequest struct {
	FilePath    string `json:"file_path"`
	StartLine   int    `json:"start_line"`
	EndLine     int    `json:"end_line,omitempty"`
	WorkspaceID string `json:"workspace_id,omitempty"`
	RepoPrefix  string `json:"repo_prefix,omitempty"`
	ProjectID   string `json:"project_id,omitempty"`
	ScopeID     string `json:"scope_id,omitempty"`
	Package     string `json:"package,omitempty"`
	Language    string `json:"language,omitempty"`
}

// EnclosingCallableResult contains the complete callable source boundary.
type EnclosingCallableResult struct {
	Callable NodeInfo `json:"callable"`
}

// FileSummaryRequest identifies a file graph slice.
type FileSummaryRequest struct {
	FilePath    string `json:"file_path"`
	WorkspaceID string `json:"workspace_id,omitempty"`
	RepoPrefix  string `json:"repo_prefix,omitempty"`
	ProjectID   string `json:"project_id,omitempty"`
	ScopeID     string `json:"scope_id,omitempty"`
	Package     string `json:"package,omitempty"`
	Language    string `json:"language,omitempty"`
	Limit       int    `json:"limit,omitempty"`
	ScanBudget  int    `json:"scan_budget,omitempty"`
}

// FileSummaryResult summarizes a file-level subgraph.
type FileSummaryResult struct {
	FilePath         string         `json:"file_path"`
	FileNode         *NodeInfo      `json:"file_node,omitempty"`
	Symbols          []NodeInfo     `json:"symbols,omitempty"`
	Imports          []EdgeInfo     `json:"imports,omitempty"`
	Calls            []EdgeInfo     `json:"calls,omitempty"`
	DataFlows        []EdgeInfo     `json:"data_flows,omitempty"`
	KindCounts       map[string]int `json:"kind_counts,omitempty"`
	ScannedNodes     int            `json:"scanned_nodes"`
	ScannedEdges     int            `json:"scanned_edges"`
	Truncated        bool           `json:"truncated"`
	TruncationReason string         `json:"truncation_reason,omitempty"`
}

// CallQueryRequest configures caller or callee lookup.
type CallQueryRequest struct {
	Symbol                   string           `json:"symbol"`
	WorkspaceID              string           `json:"workspace_id,omitempty"`
	RepoPrefix               string           `json:"repo_prefix,omitempty"`
	ProjectID                string           `json:"project_id,omitempty"`
	ScopeID                  string           `json:"scope_id,omitempty"`
	Package                  string           `json:"package,omitempty"`
	Language                 string           `json:"language,omitempty"`
	Depth                    int              `json:"depth,omitempty"`
	Limit                    int              `json:"limit,omitempty"`
	ScanBudget               int              `json:"scan_budget,omitempty"`
	Confidence               ConfidenceFilter `json:"confidence,omitempty"`
	IncludeDynamicCandidates bool             `json:"include_dynamic_candidates,omitempty"`
}

// CallQueryResult contains reachable call nodes and edges.
type CallQueryResult struct {
	Root             NodeInfo            `json:"root"`
	Nodes            []NodeInfo          `json:"nodes,omitempty"`
	Edges            []EdgeInfo          `json:"edges,omitempty"`
	Boundaries       []PotentialSinkInfo `json:"boundaries,omitempty"`
	ScannedNodes     int                 `json:"scanned_nodes"`
	ScannedEdges     int                 `json:"scanned_edges"`
	Truncated        bool                `json:"truncated"`
	TruncationReason string              `json:"truncation_reason,omitempty"`
}

// CallPathRequest asks for bounded call paths between two symbols.
type CallPathRequest struct {
	Source                   string               `json:"source"`
	Target                   string               `json:"target"`
	WorkspaceID              string               `json:"workspace_id,omitempty"`
	RepoPrefix               string               `json:"repo_prefix,omitempty"`
	ProjectID                string               `json:"project_id,omitempty"`
	ScopeID                  string               `json:"scope_id,omitempty"`
	Package                  string               `json:"package,omitempty"`
	Language                 string               `json:"language,omitempty"`
	EdgeKinds                []basetypes.EdgeKind `json:"edge_kinds,omitempty"`
	IncludeDynamicCandidates bool                 `json:"include_dynamic_candidates,omitempty"`
	Confidence               ConfidenceFilter     `json:"confidence,omitempty"`
	IncludeEvidenceEdges     bool                 `json:"include_evidence_edges,omitempty"`
	MaxDepth                 int                  `json:"max_depth,omitempty"`
	Limit                    int                  `json:"limit,omitempty"`
	ScanBudget               int                  `json:"scan_budget,omitempty"`
	MaxCandidateBranches     int                  `json:"max_candidate_branches,omitempty"`
}

// ConfidenceFilter selects target shapes and evidence origins.
type ConfidenceFilter struct {
	Origins []string `json:"origins,omitempty"`
	States  []string `json:"states,omitempty"`
}

// CallPathResult contains ordered node paths and call edges.
type CallPathResult struct {
	Paths            []GraphPath     `json:"paths,omitempty"`
	PotentialPaths   []PotentialPath `json:"potential_paths,omitempty"`
	Gaps             []Gap           `json:"gaps,omitempty"`
	ScannedNodes     int             `json:"scanned_nodes"`
	ScannedEdges     int             `json:"scanned_edges"`
	Truncated        bool            `json:"truncated"`
	LowerBound       *int            `json:"lower_bound"`
	TruncationReason string          `json:"truncation_reason,omitempty"`
}

// EdgeRef identifies one persisted edge without turning its target into a
// confirmed node in a path result.
type EdgeRef struct {
	From     string             `json:"from"`
	To       string             `json:"to"`
	Kind     basetypes.EdgeKind `json:"kind"`
	FilePath string             `json:"file_path,omitempty"`
	Line     int                `json:"line,omitempty"`
	ArgCount string             `json:"arg_count,omitempty"`
	Alias    string             `json:"alias,omitempty"`
}

// PotentialPath preserves the confirmed prefix and unresolved boundary of a
// possible call chain. BoundaryEdge is always retained; evidence_edges remain
// optional query explanation data on Gap.
type PotentialPath struct {
	PrefixNodes       []string                      `json:"prefix_nodes,omitempty"`
	PrefixEdges       []EdgeInfo                    `json:"prefix_edges,omitempty"`
	BoundaryEdge      *EdgeInfo                     `json:"boundary_edge,omitempty"`
	BoundaryRef       EdgeRef                       `json:"boundary_ref"`
	Status            string                        `json:"status"`
	Confidence        float64                       `json:"confidence"`
	ResolverReason    string                        `json:"resolver_reason,omitempty"`
	CandidateEvidence []basetypes.CandidateEvidence `json:"candidate_evidence,omitempty"`
}

// Gap explains incomplete call-path evidence. It must not be interpreted as
// proof that a target is unreachable or that a finding is safe.
type Gap struct {
	Code              string                        `json:"code"`
	From              string                        `json:"from,omitempty"`
	To                string                        `json:"to,omitempty"`
	BreakpointNodeID  string                        `json:"breakpoint_node_id,omitempty"`
	TargetNodeID      string                        `json:"target_node_id,omitempty"`
	Kind              basetypes.EdgeKind            `json:"kind,omitempty"`
	Origin            string                        `json:"origin,omitempty"`
	Vias              []string                      `json:"vias,omitempty"`
	DispatchReason    string                        `json:"dispatch_reason,omitempty"`
	EvidenceEdges     []EdgeInfo                    `json:"evidence_edges,omitempty"`
	CandidateNodeIDs  []string                      `json:"candidate_node_ids,omitempty"`
	CandidateEvidence []basetypes.CandidateEvidence `json:"candidate_evidence,omitempty"`
	BoundaryEdge      *EdgeInfo                     `json:"boundary_edge,omitempty"`
	Confidence        float64                       `json:"confidence,omitempty"`
	Truncated         bool                          `json:"truncated,omitempty"`
	LowerBound        *int                          `json:"lower_bound"`
}

// GraphPath is an ordered graph traversal path.
type GraphPath struct {
	NodeIDs          []string   `json:"node_ids"`
	Edges            []EdgeInfo `json:"edges,omitempty"`
	Explanations     []string   `json:"explanations,omitempty"`
	Confidence       float64    `json:"confidence,omitempty"`
	ConfidenceSource string     `json:"confidence_source,omitempty"`
	State            string     `json:"state,omitempty"`
	Truncated        bool       `json:"truncated,omitempty"`
	LowerBound       *int       `json:"lower_bound"`
}

// AuditContextRequest configures a bounded audit-navigation context query.
type AuditContextRequest struct {
	Entry           string `json:"entry,omitempty"`
	Symbol          string `json:"symbol,omitempty"`
	FilePath        string `json:"file_path,omitempty"`
	WorkspaceID     string `json:"workspace_id,omitempty"`
	RepoPrefix      string `json:"repo_prefix,omitempty"`
	ProjectID       string `json:"project_id,omitempty"`
	ScopeID         string `json:"scope_id,omitempty"`
	Package         string `json:"package,omitempty"`
	Language        string `json:"language,omitempty"`
	MaxDepth        int    `json:"max_depth,omitempty"`
	Limit           int    `json:"limit,omitempty"`
	ScanBudget      int    `json:"scan_budget,omitempty"`
	IncludeDataflow bool   `json:"include_dataflow,omitempty"`
}

// AuditContextResult aggregates bounded graph evidence for an audit anchor.
type AuditContextResult struct {
	Anchor        *NodeInfo               `json:"anchor,omitempty"`
	SymbolContext *SymbolContextResult    `json:"symbol_context,omitempty"`
	FileSummary   *FileSummaryResult      `json:"file_summary,omitempty"`
	Callers       *CallQueryResult        `json:"callers,omitempty"`
	Callees       *CallQueryResult        `json:"callees,omitempty"`
	Impact        *DependencyImpactResult `json:"impact,omitempty"`
	Entrypoints   []EntrypointFinding     `json:"entrypoints,omitempty"`
	Truncated     bool                    `json:"truncated"`
	Uncertainties []string                `json:"uncertainties,omitempty"`
}

// ReachableSinksRequest finds caller-specified sink patterns reachable by calls.
type ReachableSinksRequest struct {
	Entry        string           `json:"entry"`
	SinkPatterns []string         `json:"sink_patterns"`
	WorkspaceID  string           `json:"workspace_id,omitempty"`
	RepoPrefix   string           `json:"repo_prefix,omitempty"`
	ProjectID    string           `json:"project_id,omitempty"`
	ScopeID      string           `json:"scope_id,omitempty"`
	Package      string           `json:"package,omitempty"`
	Language     string           `json:"language,omitempty"`
	MaxDepth     int              `json:"max_depth,omitempty"`
	Limit        int              `json:"limit,omitempty"`
	ScanBudget   int              `json:"scan_budget,omitempty"`
	Confidence   ConfidenceFilter `json:"confidence,omitempty"`
}

// ReachableSinksResult contains reachable sink symbols and call paths.
type ReachableSinksResult struct {
	Root              NodeInfo               `json:"root"`
	Sinks             []NodeInfo             `json:"sinks,omitempty"`
	Paths             []GraphPath            `json:"paths,omitempty"`
	PotentialFindings []PotentialSinkFinding `json:"potential_findings,omitempty"`
	Gaps              []Gap                  `json:"gaps,omitempty"`
	ScannedNodes      int                    `json:"scanned_nodes"`
	ScannedEdges      int                    `json:"scanned_edges"`
	Truncated         bool                   `json:"truncated"`
	TruncationReason  string                 `json:"truncation_reason,omitempty"`
}

// SourceSinkCandidatesRequest finds paths for caller-specified source and sink patterns.
type SourceSinkCandidatesRequest struct {
	SourcePatterns []string         `json:"source_patterns"`
	SinkPatterns   []string         `json:"sink_patterns"`
	WorkspaceID    string           `json:"workspace_id,omitempty"`
	RepoPrefix     string           `json:"repo_prefix,omitempty"`
	ProjectID      string           `json:"project_id,omitempty"`
	ScopeID        string           `json:"scope_id,omitempty"`
	Package        string           `json:"package,omitempty"`
	Language       string           `json:"language,omitempty"`
	MaxDepth       int              `json:"max_depth,omitempty"`
	Limit          int              `json:"limit,omitempty"`
	ScanBudget     int              `json:"scan_budget,omitempty"`
	Confidence     ConfidenceFilter `json:"confidence,omitempty"`
	CandidateLimit int              `json:"candidate_limit,omitempty"`
}

// SourceSinkCandidate is one source/sink pair with static data-flow evidence.
type SourceSinkCandidate struct {
	Source NodeInfo        `json:"source"`
	Sink   NodeInfo        `json:"sink"`
	Paths  []dataflow.Path `json:"paths,omitempty"`
}

// SourceSinkCandidatesResult contains bounded caller-defined source/sink matches.
type SourceSinkCandidatesResult struct {
	Candidates       []SourceSinkCandidate `json:"candidates,omitempty"`
	ScannedNodes     int                   `json:"scanned_nodes"`
	ScannedEdges     int                   `json:"scanned_edges"`
	Truncated        bool                  `json:"truncated"`
	TruncationReason string                `json:"truncation_reason,omitempty"`
}

// FlowBetweenRequest configures data-flow path lookup.
type FlowBetweenRequest struct {
	SourceID    string           `json:"source_id"`
	SinkID      string           `json:"sink_id"`
	WorkspaceID string           `json:"workspace_id,omitempty"`
	RepoPrefix  string           `json:"repo_prefix,omitempty"`
	ProjectID   string           `json:"project_id,omitempty"`
	ScopeID     string           `json:"scope_id,omitempty"`
	Package     string           `json:"package,omitempty"`
	Language    string           `json:"language,omitempty"`
	MaxDepth    int              `json:"max_depth,omitempty"`
	Limit       int              `json:"limit,omitempty"`
	ScanBudget  int              `json:"scan_budget,omitempty"`
	Confidence  ConfidenceFilter `json:"confidence,omitempty"`
}

// FlowBetweenResult contains data-flow paths.
type FlowBetweenResult struct {
	Paths            []dataflow.Path `json:"paths,omitempty"`
	ScannedNodes     int             `json:"scanned_nodes"`
	ScannedEdges     int             `json:"scanned_edges"`
	Truncated        bool            `json:"truncated"`
	TruncationReason string          `json:"truncation_reason,omitempty"`
}

// DataflowPathsRequest configures a multi-source to multi-target data-flow query.
type DataflowPathsRequest struct {
	SourceIDs   []string         `json:"source_ids"`
	TargetIDs   []string         `json:"target_ids"`
	WorkspaceID string           `json:"workspace_id,omitempty"`
	RepoPrefix  string           `json:"repo_prefix,omitempty"`
	ProjectID   string           `json:"project_id,omitempty"`
	ScopeID     string           `json:"scope_id,omitempty"`
	Package     string           `json:"package,omitempty"`
	Language    string           `json:"language,omitempty"`
	MaxDepth    int              `json:"max_depth,omitempty"`
	Limit       int              `json:"limit,omitempty"`
	ScanBudget  int              `json:"scan_budget,omitempty"`
	Confidence  ConfidenceFilter `json:"confidence,omitempty"`
}

// DataflowPathsResult contains paths, scan counters, and truncation state.
type DataflowPathsResult struct {
	Paths            []dataflow.Path `json:"paths,omitempty"`
	ScannedNodes     int             `json:"scanned_nodes"`
	ScannedEdges     int             `json:"scanned_edges"`
	Truncated        bool            `json:"truncated"`
	TruncationReason string          `json:"truncation_reason,omitempty"`
}

// FindEntrypointsRequest configures entry point discovery.
type FindEntrypointsRequest struct {
	RepoPrefix   string `json:"repo_prefix,omitempty"`
	WorkspaceID  string `json:"workspace_id,omitempty"`
	ProjectID    string `json:"project_id,omitempty"`
	ScopeID      string `json:"scope_id,omitempty"`
	Package      string `json:"package,omitempty"`
	Language     string `json:"language,omitempty"`
	IncludeTests bool   `json:"include_tests,omitempty"`
	Limit        int    `json:"limit,omitempty"`
	ScanBudget   int    `json:"scan_budget,omitempty"`
}

// EntrypointEvidence explains the persisted parser fact used to derive an entry point.
type EntrypointEvidence struct {
	Type       string `json:"type"`
	Detail     string `json:"detail,omitempty"`
	SourceNode string `json:"source_node,omitempty"`
	EdgeKind   string `json:"edge_kind,omitempty"`
}

// EntrypointFinding describes one derived code entry point.
type EntrypointFinding struct {
	Node     NodeInfo             `json:"node"`
	Kinds    []string             `json:"kinds"`
	Evidence []EntrypointEvidence `json:"evidence,omitempty"`
}

// FindEntrypointsResult contains discovered entry points.
type FindEntrypointsResult struct {
	Findings         []EntrypointFinding `json:"findings,omitempty"`
	ScannedNodes     int                 `json:"scanned_nodes"`
	Truncated        bool                `json:"truncated"`
	TruncationReason string              `json:"truncation_reason,omitempty"`
}

// DeadCodeCandidatesRequest configures structural dead-code discovery.
type DeadCodeCandidatesRequest struct {
	RepoPrefix   string `json:"repo_prefix,omitempty"`
	WorkspaceID  string `json:"workspace_id,omitempty"`
	ProjectID    string `json:"project_id,omitempty"`
	ScopeID      string `json:"scope_id,omitempty"`
	Package      string `json:"package,omitempty"`
	Language     string `json:"language,omitempty"`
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
	Candidates       []DeadCodeCandidate `json:"candidates,omitempty"`
	ScannedNodes     int                 `json:"scanned_nodes"`
	Truncated        bool                `json:"truncated"`
	TruncationReason string              `json:"truncation_reason,omitempty"`
}

// RiskHotspotsRequest configures function and method hotspot discovery.
type RiskHotspotsRequest struct {
	RepoPrefix     string `json:"repo_prefix,omitempty"`
	WorkspaceID    string `json:"workspace_id,omitempty"`
	ProjectID      string `json:"project_id,omitempty"`
	ScopeID        string `json:"scope_id,omitempty"`
	Package        string `json:"package,omitempty"`
	Language       string `json:"language,omitempty"`
	File           string `json:"file,omitempty"`
	NodeKind       string `json:"node_kind,omitempty"`
	EntrypointOnly bool   `json:"entrypoint_only,omitempty"`
	Limit          int    `json:"limit,omitempty"`
	Page           int    `json:"page,omitempty"`
	PageSize       int    `json:"page_size,omitempty"`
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
	Node                NodeInfo              `json:"node"`
	Score               float64               `json:"score"`
	FanIn               int                   `json:"fan_in"`
	FanOut              int                   `json:"fan_out"`
	EntrypointReachable bool                  `json:"entrypoint_reachable"`
	Factors             []string              `json:"factors"`
	FactorDetails       []HotspotFactorDetail `json:"factor_details"`
}

// RiskHotspotsResult contains ranked, explainable static-analysis priorities.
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

// DependencyImpactRequest configures bounded reverse dependency traversal.
type DependencyImpactRequest struct {
	Target      string `json:"target"`
	WorkspaceID string `json:"workspace_id,omitempty"`
	RepoPrefix  string `json:"repo_prefix,omitempty"`
	ProjectID   string `json:"project_id,omitempty"`
	ScopeID     string `json:"scope_id,omitempty"`
	Package     string `json:"package,omitempty"`
	Language    string `json:"language,omitempty"`
	MaxDepth    int    `json:"max_depth,omitempty"`
	Limit       int    `json:"limit,omitempty"`
	ScanBudget  int    `json:"scan_budget,omitempty"`
}

// DependencyImpactResult contains affected nodes, evidence paths, and budget state.
type DependencyImpactResult struct {
	Root             NodeInfo    `json:"root"`
	Affected         []NodeInfo  `json:"affected,omitempty"`
	Paths            []GraphPath `json:"paths,omitempty"`
	ScannedNodes     int         `json:"scanned_nodes"`
	ScannedEdges     int         `json:"scanned_edges"`
	Truncated        bool        `json:"truncated"`
	TruncationReason string      `json:"truncation_reason,omitempty"`
}

// ExplainNodeEdgesRequest identifies a node and bounds its adjacent edge output.
type ExplainNodeEdgesRequest struct {
	ID          string `json:"id,omitempty"`
	Query       string `json:"query,omitempty"`
	WorkspaceID string `json:"workspace_id,omitempty"`
	RepoPrefix  string `json:"repo_prefix,omitempty"`
	ProjectID   string `json:"project_id,omitempty"`
	ScopeID     string `json:"scope_id,omitempty"`
	Package     string `json:"package,omitempty"`
	Language    string `json:"language,omitempty"`
	MaxEdges    int    `json:"max_edges,omitempty"`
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
