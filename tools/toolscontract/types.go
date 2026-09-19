package toolscontract

import "github.com/winezer0/parser/basetypes"

const (
	// QueryContractVersion is the consumer contract version.
	QueryContractVersion = "codeindex-query-v4"
	// TruncationReasonLimit indicates that the result limit was reached.
	TruncationReasonLimit = "limit"
	// TruncationReasonMaxDepth indicates traversal depth truncation.
	TruncationReasonMaxDepth = "max_depth"
	// TruncationReasonScanBudget indicates that the scan budget was reached.
	TruncationReasonScanBudget = "scan_budget"
)

// QueryEnvironment describes the query backend and optional read capabilities.
type QueryEnvironment struct {
	Backend      string
	Capabilities map[string]bool
}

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
	Package     string             `json:"package,omitempty"`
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
	From                      string             `json:"from"`
	To                        string             `json:"to"`
	Kind                      basetypes.EdgeKind `json:"kind"`
	SourceFile                string             `json:"source_file,omitempty"`
	Line                      int                `json:"line,omitempty"`
	SourceCol                 int                `json:"source_col,omitempty"`
	ArgIndex                  int                `json:"arg_index,omitempty"`
	HasArgIndex               bool               `json:"has_arg_index,omitempty"`
	ReturnPosition            int                `json:"return_position,omitempty"`
	HasReturnPosition         bool               `json:"has_return_position,omitempty"`
	CallSiteID                string             `json:"call_site_id,omitempty"`
	OccurrenceID              string             `json:"occurrence_id,omitempty"`
	CallerCallable            string             `json:"caller_callable,omitempty"`
	FrameworkBindingKind      string             `json:"framework_binding_kind,omitempty"`
	FrameworkRuntimeEntryID   string             `json:"framework_runtime_entry_id,omitempty"`
	FrameworkTargetCallableID string             `json:"framework_target_callable_id,omitempty"`
	FrameworkTargetValueID    string             `json:"framework_target_value_id,omitempty"`
	FrameworkTargetSlot       int                `json:"framework_target_slot,omitempty"`
	HasFrameworkTargetSlot    bool               `json:"has_framework_target_slot,omitempty"`
	FrameworkBindingStatus    string             `json:"framework_binding_status,omitempty"`
	Origin                    string             `json:"origin,omitempty"`
	Vias                      []string           `json:"vias,omitempty"`
	Confidence                float64            `json:"confidence,omitempty"`
	ConfidenceSource          string             `json:"confidence_source,omitempty"`
	SemanticSource            string             `json:"semantic_source,omitempty"`
	ResolverReason            string             `json:"resolver_reason,omitempty"`
	Speculative               bool               `json:"speculative,omitempty"`
	ResolutionState           string             `json:"resolution_state,omitempty"`
	FactOrigin                string             `json:"fact_origin,omitempty"`
	AnalysisRevision          string             `json:"analysis_revision,omitempty"`
	// CandidateNodeIDs contains explicit resolver candidates for an unresolved
	// or ambiguous relation; it never contains the unresolved endpoint itself.
	CandidateNodeIDs  []string                      `json:"candidate_node_ids,omitempty"`
	CandidateEvidence []basetypes.CandidateEvidence `json:"candidate_evidence,omitempty"`
	CandidateCount    int                           `json:"candidate_count,omitempty"`
	Candidate         bool                          `json:"candidate,omitempty"`
	CandidateStatus   string                        `json:"candidate_status,omitempty"`
	DynamicMechanism  string                        `json:"dynamic_mechanism,omitempty"`
	DynamicExpression string                        `json:"dynamic_expression,omitempty"`
	DynamicKey        string                        `json:"dynamic_key,omitempty"`
	DynamicKeyKind    string                        `json:"dynamic_key_kind,omitempty"`
	DynamicReceiver   string                        `json:"dynamic_receiver,omitempty"`
}
