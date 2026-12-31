package graphview

import (
	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

// Relation owns HTTP relation names; native CodeIndex remains authoritative for facts.
type Relation struct {
	ID                        string                       `json:"id,omitempty"`
	From                      string                       `json:"from"`
	To                        string                       `json:"to"`
	Kind                      string                       `json:"kind"` // calls / value_flow / arg_of / returns_to / reads / returns / ...
	TargetModuleClass         basetypes.ModuleClass        `json:"target_module_class,omitempty"`
	TargetResolutionState     basetypes.ResolutionState    `json:"target_resolution_state,omitempty"`
	TargetRelation            basetypes.TargetRelation     `json:"target_relation,omitempty"`
	ResolutionEvidence        basetypes.ResolutionEvidence `json:"resolution_evidence,omitempty"`
	CallBoundaryKind          basetypes.CallBoundaryKind   `json:"call_boundary_kind,omitempty"`
	CallReceiverMode          string                       `json:"call_receiver_mode,omitempty"`
	DynamicMechanism          string                       `json:"dynamic_mechanism,omitempty"`
	DynamicExpression         string                       `json:"dynamic_expression,omitempty"`
	DynamicKey                string                       `json:"dynamic_key,omitempty"`
	DynamicKeyKind            string                       `json:"dynamic_key_kind,omitempty"`
	DynamicReceiver           string                       `json:"dynamic_receiver,omitempty"`
	FilePath                  string                       `json:"file_path,omitempty"`
	Line                      int                          `json:"line,omitempty"`
	SourceCol                 int                          `json:"source_col,omitempty"`
	ArgIndex                  int                          `json:"arg_index,omitempty"`
	HasArgIndex               bool                         `json:"has_arg_index,omitempty"`
	ReturnPosition            int                          `json:"return_position,omitempty"`
	HasReturnPosition         bool                         `json:"has_return_position,omitempty"`
	CallSiteID                string                       `json:"call_site_id,omitempty"`
	OccurrenceID              string                       `json:"occurrence_id,omitempty"`
	CallerCallable            string                       `json:"caller_callable,omitempty"`
	FrameworkBindingKind      string                       `json:"framework_binding_kind,omitempty"`
	FrameworkRegistrationID   string                       `json:"framework_registration_id,omitempty"`
	FrameworkRuntimeEntryID   string                       `json:"framework_runtime_entry_id,omitempty"`
	FrameworkSourceContractID string                       `json:"framework_source_contract_id,omitempty"`
	FrameworkTargetCallableID string                       `json:"framework_target_callable_id,omitempty"`
	FrameworkTargetValueID    string                       `json:"framework_target_value_id,omitempty"`
	FrameworkTargetSlot       int                          `json:"framework_target_slot,omitempty"`
	HasFrameworkTargetSlot    bool                         `json:"has_framework_target_slot,omitempty"`
	FrameworkDispatchID       string                       `json:"framework_dispatch_id,omitempty"`
	FrameworkBindingStatus    string                       `json:"framework_binding_status,omitempty"`
	FrameworkBindingEvidence  string                       `json:"framework_binding_evidence,omitempty"`
	// Meta carries lossless parser-owned edge metadata for query projections.
	Meta  map[string]any `json:"meta,omitempty"`
	Vias  []string       `json:"vias,omitempty"`
	Alias string         `json:"alias,omitempty"`
	// TraversalDirection is transient analysis evidence and is never persisted.
	TraversalDirection toolscontract.FlowDirection `json:"traversal_direction,omitempty"`

	// Accuracy attributes mapped from the codeindex edges table.
	Origin         string                         `json:"origin,omitempty"` // ast_resolved / lsp_resolved / ast_inferred / speculative
	State          basetypes.QueryResolutionState `json:"state,omitempty"`
	ResolverReason string                         `json:"resolver_reason,omitempty"`
	SemanticSource string                         `json:"semantic_source,omitempty"`
	CandidateCount int                            `json:"candidate_count,omitempty"`
	// Candidate is an explicit review-only marker. CandidateStatus is a
	// resolver decision and must never be interpreted as confidence.
	Candidate           bool                           `json:"candidate,omitempty"`
	CandidateStatus     string                         `json:"candidate_status,omitempty"`
	CandidateNodeIDs    []string                       `json:"candidate_node_ids,omitempty"`
	CandidateEvidence   []basetypes.CandidateEvidence  `json:"candidate_evidence,omitempty"`
	CandidateExclusions []basetypes.CandidateExclusion `json:"candidate_exclusions,omitempty"`
	ResolutionSupports  []basetypes.CandidateSupport   `json:"resolution_supports,omitempty"`
	ResolutionSource    string                         `json:"resolution_source,omitempty"`
	CrossRepo           bool                           `json:"cross_repo,omitempty"` // whether this is a cross-repository edge
	FactOrigin          string                         `json:"fact_origin,omitempty"`
	AnalysisRevision    string                         `json:"analysis_revision,omitempty"`
	unresolvedTarget    *basetypes.ToNode
}

// HasUnresolvedTarget reports whether the relation references a virtual endpoint.
func (edge *Relation) HasUnresolvedTarget() bool {
	return edge != nil && (toolscontract.EdgeInfo{To: edge.To, UnresolvedTarget: edge.unresolvedTarget}).HasUnresolvedTarget()
}

// UnresolvedIdentity returns the structured endpoint used by graph presentation.
func (edge *Relation) UnresolvedIdentity() (basetypes.ToNode, bool) {
	if edge == nil {
		return basetypes.ToNode{}, false
	}
	target, err := (toolscontract.EdgeInfo{To: edge.To, UnresolvedTarget: edge.unresolvedTarget}).TargetIdentity()
	return target, err == nil && target.ID != "" && !target.IsResolved
}

// setFrameworkBinding projects one framework binding onto a query edge.
func (edge *Relation) setFrameworkBinding(binding basetypes.FrameworkBinding) {
	if edge == nil {
		return
	}
	edge.FrameworkBindingKind = string(binding.Kind)
	edge.FrameworkRegistrationID = binding.RegistrationID
	edge.FrameworkRuntimeEntryID = binding.RuntimeEntryID
	edge.FrameworkSourceContractID = binding.SourceContractID
	edge.FrameworkTargetCallableID = binding.TargetCallableID
	edge.FrameworkTargetValueID = binding.TargetValueID
	edge.FrameworkTargetSlot = binding.TargetSlot
	edge.HasFrameworkTargetSlot = binding.HasTargetSlot
	edge.FrameworkDispatchID = binding.DispatchID
	edge.FrameworkBindingStatus = string(binding.Status)
	edge.FrameworkBindingEvidence = binding.Evidence
}

// FrameworkBindingOf returns the lossless framework binding carried by an edge.
func FrameworkBindingOf(edge *Relation) (basetypes.FrameworkBinding, bool) {
	if edge == nil {
		return basetypes.FrameworkBinding{}, false
	}
	metadataBinding, metadataOK := basetypes.FrameworkBindingFromMeta(edge.Meta)
	if metadataOK {
		return metadataBinding, true
	}
	binding := basetypes.FrameworkBinding{
		Kind: basetypes.FrameworkBindingKind(edge.FrameworkBindingKind), RegistrationID: edge.FrameworkRegistrationID,
		RuntimeEntryID: edge.FrameworkRuntimeEntryID, SourceContractID: edge.FrameworkSourceContractID,
		TargetCallableID: edge.FrameworkTargetCallableID, TargetValueID: edge.FrameworkTargetValueID,
		TargetSlot: edge.FrameworkTargetSlot, HasTargetSlot: edge.HasFrameworkTargetSlot,
		DispatchID: edge.FrameworkDispatchID, Status: basetypes.FrameworkBindingStatus(edge.FrameworkBindingStatus),
		Evidence: edge.FrameworkBindingEvidence,
	}
	if binding.Kind != "" {
		return binding, true
	}
	return basetypes.FrameworkBinding{}, false
}

// PresentRelation detaches native evidence into the remaining application DTO without owning a query.
func PresentRelation(value toolscontract.EdgeInfo) *Relation {
	value = toolscontract.CloneEdgeInfo(value)
	result := &Relation{
		TraversalDirection: value.TraversalDirection,
		unresolvedTarget:   value.UnresolvedTarget,
		ID:                 value.ID,
		Alias:              value.Alias, CrossRepo: value.CrossRepo, FactOrigin: value.FactOrigin, AnalysisRevision: value.AnalysisRevision,
		TargetModuleClass: value.TargetModuleClass, TargetResolutionState: value.TargetResolutionState,
		TargetRelation: value.TargetRelation, ResolutionEvidence: value.ResolutionEvidence, CallBoundaryKind: value.CallBoundaryKind,
		CallReceiverMode: value.CallReceiverMode, DynamicMechanism: value.DynamicMechanism, DynamicExpression: value.DynamicExpression,
		DynamicKey: value.DynamicKey, DynamicKeyKind: value.DynamicKeyKind, DynamicReceiver: value.DynamicReceiver,
		CandidateEvidence: value.CandidateEvidence,
		Meta:              value.Meta,
		From:              value.From, To: value.To, Kind: string(value.Kind), FilePath: value.SourceFile, Line: value.Line, SourceCol: value.SourceCol,
		ArgIndex: value.ArgIndex, HasArgIndex: value.HasArgIndex, ReturnPosition: value.ReturnPosition, HasReturnPosition: value.HasReturnPosition,
		CallSiteID: value.CallSiteID, OccurrenceID: value.OccurrenceID,
		CallerCallable: value.CallerCallable,
		Origin:         value.Origin, Vias: value.Vias, State: basetypes.QueryResolutionState(value.ResolutionState),
		ResolverReason: value.ResolverReason, SemanticSource: value.SemanticSource, CandidateCount: value.CandidateCount, Candidate: value.Candidate, CandidateStatus: value.CandidateStatus, CandidateNodeIDs: value.CandidateNodeIDs,
	}
	result.setFrameworkBinding(value.FrameworkBinding())
	return result
}
