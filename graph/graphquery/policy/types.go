package policy

import "github.com/winezer0/parser/basetypes"

// Direction controls graph traversal orientation.
type Direction string

const (
	// DirectionForward follows outgoing edges from start nodes.
	DirectionForward Direction = "forward"
	// DirectionReverse follows incoming edges from sink nodes.
	DirectionReverse Direction = "reverse"
	// DirectionBidirectional searches between source and target frontiers.
	DirectionBidirectional Direction = "bidirectional"
)

// ReturnMode controls how paths sharing endpoints are returned.
type ReturnMode string

const (
	// ReturnBestPairs keeps one deterministic best path for each endpoint pair.
	ReturnBestPairs ReturnMode = "best_pairs"
	// ReturnShortestPair keeps one shortest path for each endpoint pair.
	ReturnShortestPair ReturnMode = "shortest_pair"
	// ReturnTopPaths keeps multiple paths up to the configured path budget.
	ReturnTopPaths ReturnMode = "top_paths"
)

// ProjectionMode controls query-time projected edges.
type ProjectionMode string

const (
	// ProjectionAuto derives projection availability from profile defaults.
	ProjectionAuto ProjectionMode = "auto"
	// ProjectionPersistedOnly restricts traversal to persisted edges.
	ProjectionPersistedOnly ProjectionMode = "persisted_only"
	// ProjectionEnabled enables standard query-time projections.
	ProjectionEnabled ProjectionMode = "enabled"
)

// ResolutionState describes the query-time target shape of a relation.
type ResolutionState string

const (
	// StateResolved identifies an edge with one resolved target.
	StateResolved ResolutionState = "resolved"
	// StateCandidate identifies a query-time candidate branch.
	StateCandidate ResolutionState = "candidate"
	// StateUnresolved identifies an unresolved target.
	StateUnresolved ResolutionState = "unresolved"
)

// ResolutionStates returns every supported target state.
func ResolutionStates() []ResolutionState {
	return []ResolutionState{StateResolved, StateCandidate, StateUnresolved}
}

// IsResolutionState reports whether state belongs to the policy contract.
func IsResolutionState(state ResolutionState) bool {
	for _, known := range ResolutionStates() {
		if state == known {
			return true
		}
	}
	return false
}

// ConfidenceFilter selects evidence origins and resolution states.
type ConfidenceFilter struct {
	Origins []string
	States  []ResolutionState
}

// Policy controls filtering, projections, seed matching, and work budgets.
type Policy struct {
	Budget                   Budget
	Profile                  basetypes.FlowProfile
	Projection               ProjectionMode
	AllowedKinds             []basetypes.EdgeKind
	AllowedFamilies          []basetypes.RelationFamily
	AllowedLayers            []basetypes.RelationLayer
	IncludeRouteHandlers     bool
	IncludeMethodDispatch    bool
	IncludeDynamicCandidates bool
	Confidence               ConfidenceFilter
	ReturnMode               ReturnMode
	AllowFuzzySeeds          bool
	MinSeedConfidence        float64
	MaxSeedCandidates        int
	SeedRelations            []basetypes.EdgeKind
}

// Normalize applies the canonical graph-query defaults.
func Normalize(value Policy) Policy {
	if value.Projection == "" {
		value.Projection = ProjectionAuto
	}
	defaults := ForProfile(value.Profile)
	if len(value.AllowedKinds) == 0 && len(value.AllowedFamilies) == 0 {
		value.AllowedKinds = defaults.AllowedKinds
	}
	if value.Projection == ProjectionEnabled || value.Projection == ProjectionAuto {
		value.IncludeRouteHandlers = value.IncludeRouteHandlers || defaults.IncludeRouteHandlers || value.Projection == ProjectionEnabled
		value.IncludeMethodDispatch = value.IncludeMethodDispatch || defaults.IncludeMethodDispatch || value.Projection == ProjectionEnabled
	}
	if value.Projection == ProjectionPersistedOnly {
		value.IncludeRouteHandlers = false
		value.IncludeMethodDispatch = false
	}
	if value.Profile == basetypes.FlowTaint {
		value.ReturnMode = ReturnTopPaths
	}
	value.Budget = value.Budget.WithDefaults(Budget{
		MaxDepth: 32, MaxPaths: DefaultMaxPaths, MaxFanout: 100,
		MaxStates: 10000, MaxCandidates: 8,
	})
	if value.ReturnMode != ReturnBestPairs && value.ReturnMode != ReturnShortestPair && value.ReturnMode != ReturnTopPaths {
		value.ReturnMode = ReturnBestPairs
	}
	if len(value.SeedRelations) == 0 {
		value.SeedRelations = []basetypes.EdgeKind{basetypes.EdgeCalls}
	}
	return value
}

// ForFlowProfile builds the canonical policy for a flow profile.
func ForFlowProfile(profile basetypes.FlowProfile, budget Budget) Policy {
	return Normalize(Policy{Profile: profile, Budget: budget, Projection: ProjectionAuto})
}

// ProjectionsEnabled reports whether policy admits query-time projection edges.
func ProjectionsEnabled(value Policy) bool {
	if value.Projection == ProjectionPersistedOnly {
		return false
	}
	if value.IncludeRouteHandlers || value.IncludeMethodDispatch || value.Profile != "" {
		return true
	}
	for _, kind := range value.AllowedKinds {
		if basetypes.IsProjectionEdge(kind) {
			return true
		}
	}
	return false
}
