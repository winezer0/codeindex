package toolscontract

import (
	"github.com/winezer0/codeindex/others/dataflow"
	"github.com/winezer0/parser/basetypes"
)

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
