package toolscontract

import (
	"github.com/winezer0/codeindex/analysiscontract"
	"github.com/winezer0/codeindex/graph/graphquery/chaindedup"
	"github.com/winezer0/parser/basetypes"
)

// TypeEvidenceQueryMode controls which type evidence is returned.
type TypeEvidenceQueryMode string

const (
	TypeEvidenceQueryAll      TypeEvidenceQueryMode = "all"
	TypeEvidenceQueryDeclared TypeEvidenceQueryMode = "declared"
	TypeEvidenceQueryInferred TypeEvidenceQueryMode = "inferred"
	TypeEvidenceQueryFallback TypeEvidenceQueryMode = "fallback"
)

// TypeResolutionRequest selects one source type slot.
type TypeResolutionRequest struct {
	SourceID       string                      `json:"source_id"`
	Role           basetypes.TypeCandidateRole `json:"role"`
	ReturnPosition int                         `json:"return_position,omitempty"`
	Mode           TypeEvidenceQueryMode       `json:"mode,omitempty"`
}

// TypeCandidateInfo is the transport representation of one type candidate.
type TypeCandidateInfo struct {
	SourceID       string                        `json:"source_id"`
	Target         basetypes.ToNode              `json:"target"`
	Role           basetypes.TypeCandidateRole   `json:"role"`
	ReturnPosition int                           `json:"return_position,omitempty"`
	Raw            string                        `json:"raw,omitempty"`
	Annotation     basetypes.TypeAnnotationState `json:"annotation,omitempty"`
	Evidence       basetypes.TypeEvidence        `json:"evidence"`
	Classification TypeClassificationInfo        `json:"classification"`
	Reason         basetypes.TypeDecisionReason  `json:"reason,omitempty"`
}

// TypeClassificationInfo is the transport representation of target binding state.
type TypeClassificationInfo struct {
	ModuleClass basetypes.ModuleClass        `json:"module_class,omitempty"`
	State       string                       `json:"state,omitempty"`
	Relation    basetypes.TargetRelation     `json:"relation,omitempty"`
	Evidence    basetypes.ResolutionEvidence `json:"evidence,omitempty"`
	Boundary    basetypes.CallBoundaryKind   `json:"boundary,omitempty"`
}

// TypeConflictInfo preserves conflicting canonical type keys and evidence.
type TypeConflictInfo struct {
	CanonicalKeys []string            `json:"canonical_keys"`
	Candidates    []TypeCandidateInfo `json:"candidates"`
}

// TypeResolutionResult returns selected and diagnostic type evidence.
type TypeResolutionResult struct {
	Candidates   []TypeCandidateInfo                   `json:"candidates"`
	Effective    []TypeCandidateInfo                   `json:"effective"`
	Slots        []basetypes.TypeSlotFact              `json:"slots,omitempty"`
	Capacity     []basetypes.TypeCandidateCapacityFact `json:"capacity,omitempty"`
	Conflicts    []TypeConflictInfo                    `json:"conflicts,omitempty"`
	UsedFallback bool                                  `json:"used_fallback"`
}

const ConfidenceSourceOriginPolicy = "origin_policy"

// GraphQueryRequest selects one bounded graph query operation.
type GraphQueryRequest struct {
	QueryType                  string           `json:"query_type"`
	Symbol                     string           `json:"symbol"`
	Budget                     FlowQueryBudget  `json:"budget,omitempty"`
	Target                     string           `json:"target,omitempty"`
	WorkspaceID                string           `json:"workspace_id,omitempty"`
	RepoPrefix                 string           `json:"repo_prefix,omitempty"`
	ProjectID                  string           `json:"project_id,omitempty"`
	ScopeID                    string           `json:"scope_id,omitempty"`
	Package                    string           `json:"package,omitempty"`
	Language                   string           `json:"language,omitempty"`
	Depth                      int              `json:"depth,omitempty"`
	Confidence                 ConfidenceFilter `json:"confidence,omitempty"`
	SourceReturnIndexes        map[string][]int `json:"source_return_indexes,omitempty"`
	TargetArgIndexes           map[string][]int `json:"target_arg_indexes,omitempty"`
	IncludePotentialCandidates bool             `json:"include_potential_candidates,omitempty"`
	IncludeDynamicCandidates   bool             `json:"include_dynamic_candidates,omitempty"`
}

// GraphQueryResult contains structured graph evidence for one operation.
// Boundaries carries unresolved call sites and their known target facts.
type GraphQueryResult struct {
	QueryType        string              `json:"query_type"`
	Node             *NodeInfo           `json:"node,omitempty"`
	Nodes            []NodeInfo          `json:"nodes,omitempty"`
	Edges            []EdgeInfo          `json:"edges,omitempty"`
	Boundaries       []PotentialSinkInfo `json:"boundaries,omitempty"`
	Paths            []GraphPath         `json:"paths,omitempty"`
	PotentialPaths   []PotentialPath     `json:"potential_paths,omitempty"`
	Gaps             []Gap               `json:"gaps,omitempty"`
	ScannedNodes     int                 `json:"scanned_nodes"`
	ScannedEdges     int                 `json:"scanned_edges"`
	Truncated        bool                `json:"truncated"`
	TruncationReason string              `json:"truncation_reason,omitempty"`
}

// ConfidenceFilter selects target shapes and evidence origins.
type ConfidenceFilter struct {
	Origins []string `json:"origins,omitempty"`
	States  []string `json:"states,omitempty"`
}

// TraversalBoundaryFilter controls non-local node and edge admission.
type TraversalBoundaryFilter struct {
	ExternalModules string `json:"external_modules,omitempty"`
	StandardLibrary string `json:"standard_library,omitempty"`
	CrossLanguage   string `json:"cross_language,omitempty"`
	SyntheticNodes  string `json:"synthetic_nodes,omitempty"`
	ContractNodes   string `json:"contract_nodes,omitempty"`
	ProjectionNodes string `json:"projection_nodes,omitempty"`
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
	FilePath         string               `json:"file_path"`
	FileNode         *NodeInfo            `json:"file_node,omitempty"`
	Symbols          []NodeInfo           `json:"symbols,omitempty"`
	Imports          []ImportRelationInfo `json:"imports,omitempty"`
	Calls            []EdgeInfo           `json:"calls,omitempty"`
	DataFlows        []EdgeInfo           `json:"data_flows,omitempty"`
	KindCounts       map[string]int       `json:"kind_counts,omitempty"`
	ScannedNodes     int                  `json:"scanned_nodes"`
	ScannedEdges     int                  `json:"scanned_edges"`
	Truncated        bool                 `json:"truncated"`
	TruncationReason string               `json:"truncation_reason,omitempty"`
}

// ImportRelationInfo describes a query-only relation derived from an import binding.
type ImportRelationInfo struct {
	Kind             string   `json:"kind"`
	FilePath         string   `json:"file_path"`
	ImportSiteID     string   `json:"import_site_id"`
	ImportPath       string   `json:"import_path"`
	LocalName        string   `json:"local_name,omitempty"`
	ImportedName     string   `json:"imported_name,omitempty"`
	ExportedName     string   `json:"exported_name,omitempty"`
	TargetUnitID     string   `json:"target_unit_id,omitempty"`
	CandidateUnitIDs []string `json:"candidate_unit_ids,omitempty"`
	Line             int      `json:"line"`
	ResolutionState  string   `json:"resolution_state"`
}

// CallQueryRequest configures caller or callee lookup.
type CallQueryRequest struct {
	Symbol                     string           `json:"symbol"`
	Budget                     FlowQueryBudget  `json:"budget,omitempty"`
	WorkspaceID                string           `json:"workspace_id,omitempty"`
	RepoPrefix                 string           `json:"repo_prefix,omitempty"`
	ProjectID                  string           `json:"project_id,omitempty"`
	ScopeID                    string           `json:"scope_id,omitempty"`
	Package                    string           `json:"package,omitempty"`
	Language                   string           `json:"language,omitempty"`
	Depth                      int              `json:"depth,omitempty"`
	Limit                      int              `json:"limit,omitempty"`
	ScanBudget                 int              `json:"scan_budget,omitempty"`
	Confidence                 ConfidenceFilter `json:"confidence,omitempty"`
	IncludePotentialCandidates bool             `json:"include_potential_candidates,omitempty"`
	IncludeDynamicCandidates   bool             `json:"include_dynamic_candidates,omitempty"`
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

// FlowPathRequest asks for bounded paths under one canonical flow profile.
// SourceIDs and TargetIDs are graph node IDs; symbol resolution remains a
// separate concern so callers can reuse one resolved candidate set.
type FlowPathRequest struct {
	FlowQueryOptions
	SourceIDs []string `json:"source_ids"`
	TargetIDs []string `json:"target_ids"`
}

// FlowQueryOptions is the shared policy and endpoint-slot contract for pair and neighborhood queries.
type FlowQueryOptions struct {
	// ResultDedup requests a selection view; original paths and pair/root references stay authoritative.
	ResultDedup chaindedup.QueryScheme `json:"result_dedup,omitempty"`
	// ResultDedupSteps runs primitive steps in order; nil keeps the existing default.
	ResultDedupSteps []chaindedup.Step `json:"result_dedup_steps,omitzero"`
	// BoundaryNodeIDs stop one-sided traversal without excluding other source branches.
	BoundaryNodeIDs []string `json:"boundary_node_ids,omitempty"`
	// TargetOrigins binds each discovered sink to alternative original query roots.
	TargetOrigins              map[string][]string     `json:"target_origins,omitempty"`
	SourceReturnIndexes        map[string][]int        `json:"source_return_indexes,omitempty"`
	TargetArgIndexes           map[string][]int        `json:"target_arg_indexes,omitempty"`
	Profile                    basetypes.FlowProfile   `json:"profile"`
	WorkspaceID                string                  `json:"workspace_id,omitempty"`
	RepoPrefix                 string                  `json:"repo_prefix,omitempty"`
	ProjectID                  string                  `json:"project_id,omitempty"`
	ScopeID                    string                  `json:"scope_id,omitempty"`
	Package                    string                  `json:"package,omitempty"`
	Language                   string                  `json:"language,omitempty"`
	Packages                   []string                `json:"packages,omitempty"`
	Languages                  []string                `json:"languages,omitempty"`
	NodeKinds                  []basetypes.NodeKind    `json:"node_kinds,omitempty"`
	EdgeKinds                  []basetypes.EdgeKind    `json:"edge_kinds,omitempty"`
	RouteHandlersProjection    string                  `json:"route_handlers_projection,omitempty"`
	MethodDispatchProjection   string                  `json:"method_dispatch_projection,omitempty"`
	IncludePotentialCandidates bool                    `json:"include_potential_candidates,omitempty"`
	IncludeDynamicCandidates   bool                    `json:"include_dynamic_candidates,omitempty"`
	Confidence                 ConfidenceFilter        `json:"confidence,omitempty"`
	IncludeEvidenceEdges       bool                    `json:"include_evidence_edges,omitempty"`
	MaxDepth                   int                     `json:"max_depth,omitempty"`
	Limit                      int                     `json:"limit,omitempty"`
	ScanBudget                 int                     `json:"scan_budget,omitempty"`
	MaxNodes                   int                     `json:"max_nodes,omitempty"`
	MaxStates                  int                     `json:"max_states,omitempty"`
	MaxFanout                  int                     `json:"max_fanout,omitempty"`
	MaxCandidateBranches       int                     `json:"max_candidate_branches,omitempty"`
	ExpectedRevision           string                  `json:"expected_revision,omitempty"`
	ExpectedSnapshotIdentity   string                  `json:"expected_snapshot_identity,omitempty"`
	TraversalBoundary          TraversalBoundaryFilter `json:"traversal_boundary,omitempty"`

	// MaxNodeOccurrences limits exact node visits per path; non-positive values use the default of two.
	MaxNodeOccurrences int `json:"max_node_occurrences,omitempty"`
}

// FlowPairState describes one requested source-target pair without treating a
// bounded negative result as proof of non-reachability.
type FlowPairState string

const (
	FlowPairFound         FlowPairState = "found"
	FlowPairNoPath        FlowPairState = "no_path"
	FlowPairNotEvaluated  FlowPairState = "not_evaluated"
	FlowPairIncomplete    FlowPairState = "incomplete"
	FlowPairSourceMissing FlowPairState = "source_missing"
	FlowPairTargetMissing FlowPairState = "target_missing"
	FlowPairFailed        FlowPairState = "failed"
)

// FlowPairResult records the outcome for one requested source-target pair.
type FlowPairResult struct {
	SourceID    string        `json:"source_id"`
	TargetID    string        `json:"target_id"`
	State       FlowPairState `json:"state"`
	PathIDs     []string      `json:"path_ids,omitempty"`
	GapIDs      []string      `json:"gap_ids,omitempty"`
	BoundaryIDs []string      `json:"boundary_ids,omitempty"`
}

// FlowQueryBudget is the effective bounded-query policy returned to callers.
type FlowQueryBudget struct {
	MaxNodes           int `json:"max_nodes"`
	MaxEdges           int `json:"max_edges"`
	MaxDepth           int `json:"max_depth"`
	MaxPaths           int `json:"max_paths"`
	MaxStates          int `json:"max_states"`
	MaxNodeOccurrences int `json:"max_node_occurrences"`
	MaxFanout          int `json:"max_fanout"`
	MaxCandidates      int `json:"max_candidates"`
}

// FlowQueryStats reports traversal and query-time projection work.
type FlowQueryStats struct {
	VisitedStates     int `json:"visited_states"`
	TraversedEdges    int `json:"traversed_edges"`
	ExpandedEdgeKinds int `json:"expanded_edge_kinds"`
	MaxFanout         int `json:"max_fanout"`
	UnresolvedEdges   int `json:"unresolved_edges"`
	ProjectionEdges   int `json:"projection_edges"`
	ProjectionInputs  int `json:"projection_inputs"`
	CandidateBranches int `json:"candidate_branches"`
	ReadEdges         int `json:"read_edges"`
	EvaluatedEdges    int `json:"evaluated_edges"`
	MaterializedEdges int `json:"materialized_edges"`
}

// FlowPathResult contains confirmed paths and explicit incomplete evidence.
// An empty, non-truncated result means only that no path was found within the
// selected profile and policy; it is not proof of non-reachability.
type FlowPathResult struct {
	FlowEvidence
	Pairs []FlowPairResult `json:"pairs"`
}

// FlowEvidence materializes shared flow evidence once, referenced by pair or root outcomes.
type FlowEvidence struct {
	// PathSelection contains selected original path IDs, never rewritten evidence.
	PathSelection       []SelectedFlowPath          `json:"path_selection,omitempty"`
	EntrypointDiscovery *EntrypointDiscoveryReceipt `json:"entrypoint_discovery,omitempty"`
	Profile             basetypes.FlowProfile       `json:"profile"`
	Budget              FlowQueryBudget             `json:"budget"`
	AnalysisRevision    analysiscontract.Revision   `json:"analysis_revision"`
	SnapshotIdentity    string                      `json:"snapshot_identity"`
	EffectiveOptions    FlowQueryOptions            `json:"effective_options"`
	Nodes               []NodeInfo                  `json:"nodes,omitempty"`
	Edges               []EdgeInfo                  `json:"edges,omitempty"`
	Stats               FlowQueryStats              `json:"stats"`
	Paths               []GraphPath                 `json:"paths,omitempty"`
	PotentialPaths      []PotentialPath             `json:"potential_paths,omitempty"`
	Gaps                []Gap                       `json:"gaps,omitempty"`
	ScannedNodes        int                         `json:"scanned_nodes"`
	ScannedEdges        int                         `json:"scanned_edges"`
	Truncated           bool                        `json:"truncated"`
	LowerBound          *int                        `json:"lower_bound"`
	TruncationReason    string                      `json:"truncation_reason,omitempty"`
	TruncationReasons   []string                    `json:"truncation_reasons,omitempty"`
	TruncationDepth     int                         `json:"truncation_depth,omitempty"`
}
