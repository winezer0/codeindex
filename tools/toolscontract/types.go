package toolscontract

import "github.com/winezer0/parser/basetypes"

const (
	// DefaultSymbolEdgeLimit bounds each direction of symbol search context.
	DefaultSymbolEdgeLimit = 80
	// QueryContractVersion is the consumer contract version.
	QueryContractVersion = "codeindex-query-v86-full-file-snapshots"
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
	AccessScopeState  basetypes.AccessScopeState  `json:"access_scope_state,omitempty"`
	AccessScopes      []basetypes.AccessScopeFact `json:"access_scopes,omitempty"`
	ResolutionState   basetypes.ResolutionState   `json:"resolution_state,omitempty"`
	DeclarationOrigin basetypes.DeclarationOrigin `json:"declaration_origin,omitempty"`
	CallBoundaryKind  basetypes.CallBoundaryKind  `json:"call_boundary_kind,omitempty"`
	UnitID            string                      `json:"unit_id,omitempty"`
	UnitKind          string                      `json:"unit_kind,omitempty"`
	TypeName          string                      `json:"type_name,omitempty"`
	Ecosys            string                      `json:"ecosys,omitempty"`
	Version           string                      `json:"version,omitempty"`
	SystemLayer       basetypes.SystemLayer       `json:"system_layer,omitempty"`
	ArgCount          *basetypes.ArityRange       `json:"arg_count,omitempty"`
	Meta              map[string]any              `json:"meta,omitempty"`
	// StartCol and EndCol use one-based UTF-8 byte columns; zero means unknown.
	StartCol            int                   `json:"start_col,omitempty"` // One-based UTF-8 byte column; zero is unknown.
	EndCol              int                   `json:"end_col,omitempty"`   // One-based UTF-8 byte column; zero is unknown.
	ReferenceMode       string                `json:"reference_mode,omitempty"`
	ReceiverBinding     string                `json:"receiver_binding,omitempty"`
	ParameterPosition   int                   `json:"parameter_position,omitempty"`
	ParameterKind       string                `json:"parameter_kind,omitempty"`
	ParameterSourceName string                `json:"parameter_source_name,omitempty"`
	Variadic            bool                  `json:"variadic,omitempty"`
	ModuleClass         basetypes.ModuleClass `json:"module_class,omitempty"`
	ID                  string                `json:"id"`
	Kind                basetypes.NodeKind    `json:"kind"`
	Name                string                `json:"name"`
	QualName            string                `json:"qual_name,omitempty"`
	Package             string                `json:"package,omitempty"`
	FilePath            string                `json:"file_path,omitempty"`
	StartLine           int                   `json:"start_line,omitempty"`
	EndLine             int                   `json:"end_line,omitempty"`
	Language            string                `json:"language,omitempty"`
	RepoPrefix          string                `json:"repo_prefix,omitempty"`
	WorkspaceID         string                `json:"workspace_id,omitempty"`
	ProjectID           string                `json:"project_id,omitempty"`
	ScopeID             string                `json:"scope_id,omitempty"`
}

// EdgeInfo is the compact edge shape returned by query tools.
type EdgeInfo struct {
	// TraversalDirection describes transient query orientation, never a persisted relation.
	TraversalDirection    FlowDirection                `json:"traversal_direction,omitempty"`
	Alias                 string                       `json:"alias,omitempty"`
	CrossRepo             bool                         `json:"cross_repo,omitempty"`
	TargetModuleClass     basetypes.ModuleClass        `json:"target_module_class,omitempty"`
	TargetResolutionState basetypes.ResolutionState    `json:"target_resolution_state,omitempty"`
	TargetRelation        basetypes.TargetRelation     `json:"target_relation,omitempty"`
	ResolutionEvidence    basetypes.ResolutionEvidence `json:"resolution_evidence,omitempty"`
	CallBoundaryKind      basetypes.CallBoundaryKind   `json:"call_boundary_kind,omitempty"`
	ID                    string                       `json:"id,omitempty"`
	// Meta retains parser-owned model and value evidence across query consumers.
	Meta                      map[string]any     `json:"meta,omitempty"`
	CallReceiverMode          string             `json:"call_receiver_mode,omitempty"`
	From                      string             `json:"from"`
	To                        string             `json:"to"`
	UnresolvedTarget          *basetypes.ToNode  `json:"unresolved_target,omitempty"`
	Kind                      basetypes.EdgeKind `json:"kind"`
	SourceFile                string             `json:"source_file,omitempty"`
	Line                      int                `json:"line,omitempty"`
	SourceCol                 int                `json:"source_col,omitempty"` // One-based UTF-8 byte column; zero is unknown.
	ArgIndex                  int                `json:"arg_index,omitempty"`
	HasArgIndex               bool               `json:"has_arg_index,omitempty"`
	ReturnPosition            int                `json:"return_position,omitempty"`
	HasReturnPosition         bool               `json:"has_return_position,omitempty"`
	CallSiteID                string             `json:"call_site_id,omitempty"`
	OccurrenceID              string             `json:"occurrence_id,omitempty"`
	CallerCallable            string             `json:"caller_callable,omitempty"`
	FrameworkBindingKind      string             `json:"framework_binding_kind,omitempty"`
	FrameworkRegistrationID   string             `json:"framework_registration_id,omitempty"`
	FrameworkRuntimeEntryID   string             `json:"framework_runtime_entry_id,omitempty"`
	FrameworkSourceContractID string             `json:"framework_source_contract_id,omitempty"`
	FrameworkTargetCallableID string             `json:"framework_target_callable_id,omitempty"`
	FrameworkTargetValueID    string             `json:"framework_target_value_id,omitempty"`
	FrameworkTargetSlot       int                `json:"framework_target_slot,omitempty"`
	HasFrameworkTargetSlot    bool               `json:"has_framework_target_slot,omitempty"`
	FrameworkDispatchID       string             `json:"framework_dispatch_id,omitempty"`
	FrameworkBindingStatus    string             `json:"framework_binding_status,omitempty"`
	FrameworkBindingEvidence  string             `json:"framework_binding_evidence,omitempty"`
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

// TargetIdentity reads attached facts or a historical encoded identity.
// A resolved native endpoint without attached facts requires the corresponding node row.
func (e EdgeInfo) TargetIdentity() (basetypes.ToNode, error) {
	edge := basetypes.Edge{To: e.To, UnresolvedTarget: e.UnresolvedTarget}
	if err := edge.ValidateUnresolvedTarget(); err != nil {
		return basetypes.ToNode{}, err
	}
	return edge.TargetIdentity(), nil
}

// HasUnresolvedTarget reports whether the query edge leads to a virtual endpoint.
func (e EdgeInfo) HasUnresolvedTarget() bool {
	return (&basetypes.Edge{To: e.To, UnresolvedTarget: e.UnresolvedTarget}).HasUnresolvedTarget()
}

// SetFrameworkBinding projects one framework binding onto the query DTO.
func (e *EdgeInfo) SetFrameworkBinding(binding basetypes.FrameworkBinding) {
	if e == nil {
		return
	}
	e.FrameworkBindingKind = string(binding.Kind)
	e.FrameworkRegistrationID = binding.RegistrationID
	e.FrameworkRuntimeEntryID = binding.RuntimeEntryID
	e.FrameworkSourceContractID = binding.SourceContractID
	e.FrameworkTargetCallableID = binding.TargetCallableID
	e.FrameworkTargetValueID = binding.TargetValueID
	e.FrameworkTargetSlot = binding.TargetSlot
	e.HasFrameworkTargetSlot = binding.HasTargetSlot
	e.FrameworkDispatchID = binding.DispatchID
	e.FrameworkBindingStatus = string(binding.Status)
	e.FrameworkBindingEvidence = binding.Evidence
}

// FrameworkBinding returns the framework binding projected onto the query DTO.
func (e EdgeInfo) FrameworkBinding() basetypes.FrameworkBinding {
	return basetypes.FrameworkBinding{
		Kind: basetypes.FrameworkBindingKind(e.FrameworkBindingKind), RegistrationID: e.FrameworkRegistrationID,
		RuntimeEntryID: e.FrameworkRuntimeEntryID, SourceContractID: e.FrameworkSourceContractID,
		TargetCallableID: e.FrameworkTargetCallableID, TargetValueID: e.FrameworkTargetValueID,
		TargetSlot: e.FrameworkTargetSlot, HasTargetSlot: e.HasFrameworkTargetSlot,
		DispatchID: e.FrameworkDispatchID, Status: basetypes.FrameworkBindingStatus(e.FrameworkBindingStatus),
		Evidence: e.FrameworkBindingEvidence,
	}
}
