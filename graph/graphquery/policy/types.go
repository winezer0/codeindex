package policy

import (
	"context"

	"github.com/winezer0/parser/basetypes"
)

// BoundaryClassifier recognizes bounded frontier nodes inside the query's current snapshot.
type BoundaryClassifier func(context.Context, []string) (map[string]bool, error)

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
	// ProjectionDisabled explicitly disables one projection family.
	ProjectionDisabled ProjectionMode = "disabled"
)

// ResolutionState describes the query-time target shape of a relation.
type ResolutionState = basetypes.QueryResolutionState

const (
	// StateResolved identifies an edge with one resolved target.
	StateResolved ResolutionState = basetypes.QueryStateResolved
	// StatePotential identifies a query-time possible relation branch.
	StatePotential ResolutionState = basetypes.QueryStatePotential
	// StateUnresolved identifies an unresolved target.
	StateUnresolved ResolutionState = basetypes.QueryStateUnresolved
)

// ResolutionStates returns every supported target state.
func ResolutionStates() []ResolutionState {
	return basetypes.QueryResolutionStates()
}

// IsResolutionState reports whether state belongs to the policy contract.
func IsResolutionState(state ResolutionState) bool {
	return basetypes.IsQueryResolutionState(state)
}

// ConfidenceFilter selects evidence origins and resolution states.
type ConfidenceFilter struct {
	Origins []string
	States  []ResolutionState
}

// GraphScope restricts traversal to one persisted graph identity.
type GraphScope struct {
	WorkspaceID string
	RepoPrefix  string
	ProjectID   string
	ScopeID     string
}

// BoundaryMode controls whether one traversal boundary is admitted.
type BoundaryMode string

const (
	BoundaryAuto  BoundaryMode = "auto"
	BoundaryAllow BoundaryMode = "allow"
	BoundaryDeny  BoundaryMode = "deny"
)

// TraversalBoundary controls admission of non-local nodes and projected edges.
type TraversalBoundary struct {
	ExternalModules BoundaryMode
	StandardLibrary BoundaryMode
	CrossLanguage   BoundaryMode
	SyntheticNodes  BoundaryMode
	ContractNodes   BoundaryMode
	ProjectionNodes BoundaryMode
}

// Policy controls filtering, projections, seed matching, and work budgets.
type Policy struct {
	BoundaryClassifier BoundaryClassifier `json:"-"`
	BoundaryNodeIDs    []string
	// PreferBoundaryPaths reserves one-sided path slots for known boundaries before unknown leaves.
	PreferBoundaryPaths        bool
	TargetOrigins              map[string][]string
	Budget                     Budget
	Profile                    basetypes.FlowProfile
	Projection                 ProjectionMode
	RouteHandlersProjection    ProjectionMode
	MethodDispatchProjection   ProjectionMode
	AllowedKinds               []basetypes.EdgeKind
	SourceReturnIndexes        map[string][]int
	TargetArgIndexes           map[string][]int
	AllowedFamilies            []basetypes.RelationFamily
	AllowedLayers              []basetypes.RelationLayer
	IncludeRouteHandlers       bool
	IncludeMethodDispatch      bool
	IncludePotentialCandidates bool
	IncludeDynamicCandidates   bool
	IncludeEvidenceEdges       bool
	Confidence                 ConfidenceFilter
	Scope                      GraphScope
	TraversalBoundary          TraversalBoundary
	ReturnMode                 ReturnMode
	AllowFuzzySeeds            bool
	MinSeedConfidence          float64
	MaxSeedCandidates          int
	SeedRelations              []basetypes.EdgeKind
}

// Normalize applies the canonical graph-query defaults.
func Normalize(value Policy) Policy {
	if value.Projection == "" {
		value.Projection = ProjectionAuto
	}
	if value.RouteHandlersProjection == "" {
		value.RouteHandlersProjection = ProjectionAuto
	}
	if value.MethodDispatchProjection == "" {
		value.MethodDispatchProjection = ProjectionAuto
	}
	defaults := ForProfile(value.Profile)
	if len(value.AllowedKinds) == 0 && len(value.AllowedFamilies) == 0 {
		value.AllowedKinds = defaults.AllowedKinds
	}
	if value.Projection == ProjectionEnabled || value.Projection == ProjectionAuto {
		value.IncludeRouteHandlers = projectionEnabled(value.RouteHandlersProjection, value.IncludeRouteHandlers, defaults.IncludeRouteHandlers, value.Projection == ProjectionEnabled)
		value.IncludeMethodDispatch = projectionEnabled(value.MethodDispatchProjection, value.IncludeMethodDispatch, defaults.IncludeMethodDispatch, value.Projection == ProjectionEnabled)
		value.AllowedKinds = includeProjectionKinds(value.AllowedKinds, value.IncludeRouteHandlers, value.IncludeMethodDispatch)
	}
	if value.Projection == ProjectionPersistedOnly {
		value.IncludeRouteHandlers = false
		value.IncludeMethodDispatch = false
	}
	if value.Profile == basetypes.FlowTaint {
		value.ReturnMode = ReturnTopPaths
	}
	value.Budget = value.Budget.WithDefaults(Budget{
		MaxDepth: 32, MaxPaths: DefaultMaxPaths, MaxEdges: DefaultMaxEdges, MaxFanout: 100,
		MaxStates: 10000, MaxCandidates: basetypes.DefaultPersistedCandidateLimit,
		MaxContextDepth:    DefaultMaxContextDepth,
		MaxNodeOccurrences: DefaultMaxNodeOccurrences,
	})
	if value.ReturnMode != ReturnBestPairs && value.ReturnMode != ReturnShortestPair && value.ReturnMode != ReturnTopPaths {
		value.ReturnMode = ReturnBestPairs
	}
	if len(value.SeedRelations) == 0 {
		value.SeedRelations = []basetypes.EdgeKind{basetypes.EdgeCalls}
	}
	return value
}

func projectionEnabled(mode ProjectionMode, requested, profileDefault, globalEnabled bool) bool {
	switch mode {
	case ProjectionEnabled:
		return true
	case ProjectionDisabled, ProjectionPersistedOnly:
		return false
	default:
		return requested || profileDefault || globalEnabled
	}
}

// includeProjectionKinds admits every projection edge enabled by the normalized policy.
func includeProjectionKinds(kinds []basetypes.EdgeKind, routeHandlers, methodDispatch bool) []basetypes.EdgeKind {
	result := append([]basetypes.EdgeKind(nil), kinds...)
	seen := make(map[basetypes.EdgeKind]struct{}, len(result)+2)
	for _, kind := range result {
		seen[kind] = struct{}{}
	}
	appendKind := func(enabled bool, kind basetypes.EdgeKind) {
		if !enabled {
			return
		}
		if _, ok := seen[kind]; ok {
			return
		}
		seen[kind] = struct{}{}
		result = append(result, kind)
	}
	appendKind(routeHandlers, basetypes.EdgeRouteToHandler)
	appendKind(methodDispatch, basetypes.EdgeMethodDispatchTo)
	return result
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
