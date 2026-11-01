package toolscontract

import "github.com/winezer0/parser/basetypes"

// GapRouteNotFound reports that no requested route endpoint exists.
const GapRouteNotFound = "route_not_found"

// RouteQueryRequest selects routes within one frozen source scope.
type RouteQueryRequest struct {
	ScopeFilter
	Paths     []string `json:"paths"`
	Languages []string `json:"languages,omitempty"`
	Limit     int      `json:"limit,omitempty"`
}

// RouteInfo contains one route and its authoritative handler bindings.
type RouteInfo struct {
	Route                   NodeInfo                       `json:"route"`
	Methods                 []string                       `json:"methods,omitempty"`
	Path                    string                         `json:"path,omitempty"`
	Parameters              []string                       `json:"parameters,omitempty"`
	ParameterBindings       []RouteParameterInfo           `json:"parameter_bindings,omitempty"`
	Middleware              []NodeInfo                     `json:"middleware,omitempty"`
	Participants            []basetypes.RouteParticipant   `json:"participants,omitempty"`
	ParticipantState        string                         `json:"participant_state"`
	ParticipantAlternatives [][]basetypes.RouteParticipant `json:"participant_alternatives,omitempty"`
	Handlers                []NodeInfo                     `json:"handlers,omitempty"`
	Relations               []EdgeInfo                     `json:"relations,omitempty"`
}

// RouteParameterInfo binds one HTTP parameter to frozen source evidence.
type RouteParameterInfo struct {
	Name     string   `json:"name"`
	Location string   `json:"location,omitempty"`
	Anchor   NodeInfo `json:"anchor"`
}

// RouteCapabilityInfo summarizes deterministic route coverage by language.
type RouteCapabilityInfo struct {
	Language   string `json:"language"`
	Status     string `json:"status"`
	RouteCount int    `json:"route_count"`
	GapCount   int    `json:"gap_count"`
}

// RouteGapInfo records one route that lacks an authoritative handler binding.
type RouteGapInfo struct {
	RouteID  string `json:"route_id"`
	FilePath string `json:"file_path,omitempty"`
	Line     int    `json:"line,omitempty"`
	Reason   string `json:"reason"`
}

// RouteConflictInfo preserves one deterministic route-binding conflict.
type RouteConflictInfo struct {
	RouteID    string     `json:"route_id,omitempty"`
	Reason     string     `json:"reason"`
	Candidates []NodeInfo `json:"candidates,omitempty"`
}

// RouteDiagnosticInfo records a stable route-query diagnostic.
type RouteDiagnosticInfo struct {
	RouteID string `json:"route_id,omitempty"`
	Code    string `json:"code"`
	Message string `json:"message,omitempty"`
}

// RouteQueryResult is a version-bound deterministic route snapshot input.
type RouteQueryResult struct {
	Routes               []RouteInfo           `json:"routes"`
	Capabilities         []RouteCapabilityInfo `json:"capabilities"`
	Gaps                 []RouteGapInfo        `json:"gaps,omitempty"`
	Conflicts            []RouteConflictInfo   `json:"conflicts,omitempty"`
	Diagnostics          []RouteDiagnosticInfo `json:"diagnostics,omitempty"`
	Truncated            bool                  `json:"truncated"`
	TruncationReason     string                `json:"truncation_reason,omitempty"`
	GraphVersion         string                `json:"graph_version"`
	AnalysisContract     string                `json:"analysis_contract"`
	QueryContractVersion string                `json:"query_contract_version"`
}

// RouteSinkRequest asks for direct route-to-sink execution paths.
type RouteSinkRequest struct {
	RouteIDs                   []string         `json:"route_ids"`
	SinkIDs                    []string         `json:"sink_ids"`
	Scope                      ScopeFilter      `json:"scope"`
	Paths                      []string         `json:"paths,omitempty"`
	Languages                  []string         `json:"languages,omitempty"`
	IncludePotentialCandidates bool             `json:"include_potential_candidates,omitempty"`
	IncludeDynamicCandidates   bool             `json:"include_dynamic_candidates,omitempty"`
	Confidence                 ConfidenceFilter `json:"confidence,omitempty"`
	IncludeEvidenceEdges       bool             `json:"include_evidence_edges,omitempty"`
	MaxDepth                   int              `json:"max_depth,omitempty"`
	Limit                      int              `json:"limit,omitempty"`
	ScanBudget                 int              `json:"scan_budget,omitempty"`
	MaxCandidateBranches       int              `json:"max_candidate_branches,omitempty"`
}

// RouteSinkBinding identifies the route, projected handler, and sink proven by
// one confirmed forward execution path.
type RouteSinkBinding struct {
	RouteID   string    `json:"route_id"`
	HandlerID string    `json:"handler_id,omitempty"`
	SinkID    string    `json:"sink_id"`
	Path      GraphPath `json:"path"`
}

// RouteSinkResult combines confirmed bindings with complete bounded-query
// diagnostics from the canonical FlowCall query.
type RouteSinkResult struct {
	Bindings []RouteSinkBinding `json:"bindings,omitempty"`
	Flow     FlowPathResult     `json:"flow"`
}
