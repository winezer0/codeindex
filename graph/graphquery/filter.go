package graphquery

import (
	"context"
	"fmt"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// AllEdgesContext filters a full edge snapshot through a context-aware
// snapshot reader.
func AllEdgesContext(ctx context.Context, reader graph_store.ContextSnapshotReader, opts FilterOptions) ([]*basetypes.Edge, error) {
	if reader == nil {
		return nil, nil
	}
	edges, err := graph_store.ReadAllEdgesStrict(ctx, reader)
	if err != nil {
		return nil, err
	}
	return FilterEdges(edges, opts), nil
}

// OutEdgesContext returns filtered outgoing edges through the narrow edge port.
func OutEdgesContext(ctx context.Context, reader graph_store.ContextEdgeReader, nodeID string, opts FilterOptions) ([]*basetypes.Edge, error) {
	if reader == nil {
		return nil, nil
	}
	edges, err := graph_store.ReadOutEdgesStrict(ctx, reader, nodeID)
	if err != nil {
		return nil, err
	}
	return FilterEdges(edges, opts), nil
}

// InEdgesContext returns filtered incoming edges through the narrow edge port.
func InEdgesContext(ctx context.Context, reader graph_store.ContextEdgeReader, nodeID string, opts FilterOptions) ([]*basetypes.Edge, error) {
	if reader == nil {
		return nil, nil
	}
	edges, err := graph_store.ReadInEdgesStrict(ctx, reader, nodeID)
	if err != nil {
		return nil, err
	}
	return FilterEdges(edges, opts), nil
}

// FilterOptions defines query-side edge filtering conditions.
type FilterOptions struct {
	AllowedKinds    []basetypes.EdgeKind
	AllowedFamilies []basetypes.RelationFamily
	AllowedLayers   []basetypes.RelationLayer
	Confidence      ConfidenceFilter
}

// Decision is the result of evaluating one edge against query filters.
type Decision struct {
	Allowed bool
	Reason  string
}

// Diagnostic describes a filter configuration or selector problem.
type Diagnostic struct {
	Code    string
	Message string
	Family  basetypes.RelationFamily
	Layer   basetypes.RelationLayer
	Count   int
}

const (
	ReasonEmptyEdge         = "empty_edge"
	ReasonConfidence        = "confidence"
	ReasonRelationKind      = "relation_kind"
	ReasonRelationLayer     = "relation_layer"
	DiagnosticUnknownFamily = "unknown_relation_family"
	DiagnosticEmptyFamily   = "empty_relation_family"
	DiagnosticUnknownLayer  = "unknown_relation_layer"
	DiagnosticEmptyLayer    = "empty_relation_layer"
	DiagnosticUnknownOrigin = "unknown_origin"
	DiagnosticUnknownState  = "unknown_resolution_state"
)

// FilterEdges filters the given edge collection while preserving original order.
func FilterEdges(edges []*basetypes.Edge, opts FilterOptions) []*basetypes.Edge {
	if len(edges) == 0 {
		return nil
	}
	out := make([]*basetypes.Edge, 0, len(edges))
	for _, edge := range edges {
		if Evaluate(edge, opts).Allowed {
			out = append(out, edge)
		}
	}
	return out
}

// FilterEdgesWithDiagnostics filters edges and reports selector diagnostics.
func FilterEdgesWithDiagnostics(edges []*basetypes.Edge, opts FilterOptions) ([]*basetypes.Edge, []Diagnostic) {
	return FilterEdges(edges, opts), ValidateOptions(opts)
}

// Evaluate determines whether one edge satisfies all configured filters.
func Evaluate(edge *basetypes.Edge, opts FilterOptions) Decision {
	if edge == nil {
		return Decision{Reason: ReasonEmptyEdge}
	}
	if !ConfidenceAllows(edge, opts.Confidence) {
		return Decision{Reason: ReasonConfidence}
	}
	allowed, configured := allowedKinds(opts)
	if configured {
		if _, ok := allowed[edge.Kind]; !ok {
			return Decision{Reason: ReasonRelationKind}
		}
	}
	allowedLayers, layersConfigured := allowedLayers(opts)
	if layersConfigured {
		descriptor, _ := basetypes.DescribeRelation(edge.Kind)
		if _, ok := allowedLayers[descriptor.Layer]; !ok {
			return Decision{Reason: ReasonRelationLayer}
		}
	}
	return Decision{Allowed: true}
}

// ExpandedKinds returns the deterministic union of exact and family selectors.
func ExpandedKinds(opts FilterOptions) []basetypes.EdgeKind {
	allowed, configured := allowedKinds(opts)
	if !configured {
		if len(opts.AllowedLayers) == 0 {
			return nil
		}
		return filterKindsByLayers(basetypes.EdgeKindsForLayers(opts.AllowedLayers), opts.AllowedLayers)
	}
	result := make([]basetypes.EdgeKind, 0, len(allowed))
	for _, kind := range basetypes.KnownEdgeKinds() {
		if _, ok := allowed[kind]; ok {
			result = append(result, kind)
		}
	}
	return filterKindsByLayers(result, opts.AllowedLayers)
}

func filterKindsByLayers(kinds []basetypes.EdgeKind, layers []basetypes.RelationLayer) []basetypes.EdgeKind {
	if len(layers) == 0 {
		return kinds
	}
	allowed := make(map[basetypes.RelationLayer]struct{}, len(layers))
	for _, layer := range layers {
		allowed[layer] = struct{}{}
	}
	result := make([]basetypes.EdgeKind, 0, len(kinds))
	for _, kind := range kinds {
		descriptor, ok := basetypes.DescribeRelation(kind)
		if ok {
			if _, selected := allowed[descriptor.Layer]; selected {
				result = append(result, kind)
			}
		}
	}
	return result
}

// ValidateOptions reports unsupported relation and confidence selectors.
func ValidateOptions(opts FilterOptions) []Diagnostic {
	result := validateConfidenceFilter(opts.Confidence)
	if len(opts.AllowedFamilies) > 0 {
		known := make(map[basetypes.RelationFamily]struct{}, len(basetypes.KnownRelationFamilies()))
		for _, family := range basetypes.KnownRelationFamilies() {
			known[family] = struct{}{}
		}
		for _, family := range uniqueFamilies(opts.AllowedFamilies) {
			if _, ok := known[family]; !ok {
				result = append(result, Diagnostic{
					Code: DiagnosticUnknownFamily, Family: family,
					Message: fmt.Sprintf("relation family %q is not supported", family), Count: 1,
				})
			}
		}
		if len(basetypes.EdgeKindsForFamilies(opts.AllowedFamilies)) == 0 {
			result = append(result, Diagnostic{
				Code:    DiagnosticEmptyFamily,
				Message: "relation family selection expanded to no edge kinds", Count: 1,
			})
		}
	}
	if len(opts.AllowedLayers) > 0 {
		known := make(map[basetypes.RelationLayer]struct{}, len(basetypes.KnownRelationLayers()))
		for _, layer := range basetypes.KnownRelationLayers() {
			known[layer] = struct{}{}
		}
		for _, layer := range uniqueLayers(opts.AllowedLayers) {
			if _, ok := known[layer]; !ok {
				result = append(result, Diagnostic{
					Code: DiagnosticUnknownLayer, Layer: layer,
					Message: fmt.Sprintf("relation layer %q is not supported", layer), Count: 1,
				})
			}
		}
		if len(basetypes.EdgeKindsForLayers(opts.AllowedLayers)) == 0 {
			result = append(result, Diagnostic{
				Code:    DiagnosticEmptyLayer,
				Message: "relation layer selection expanded to no edge kinds", Count: 1,
			})
		}
	}
	return result
}
func validateConfidenceFilter(filter ConfidenceFilter) []Diagnostic {
	var result []Diagnostic
	for _, origin := range uniqueFilterStrings(filter.Origins) {
		if !basetypes.IsKnownOrigin(origin) {
			result = append(result, Diagnostic{Code: DiagnosticUnknownOrigin, Message: fmt.Sprintf("edge origin %q is not supported", origin), Count: 1})
		}
	}
	seenStates := make(map[ResolutionState]struct{}, len(filter.States))
	for _, state := range filter.States {
		if _, exists := seenStates[state]; exists {
			continue
		}
		seenStates[state] = struct{}{}
		if !IsResolutionState(state) {
			result = append(result, Diagnostic{Code: DiagnosticUnknownState, Message: fmt.Sprintf("resolution state %q is not supported", state), Count: 1})
		}
	}
	return result
}

// ResolutionStateOf derives target shape without storing state on an edge.
func ResolutionStateOf(edge *basetypes.Edge) ResolutionState {
	if edge == nil {
		return StateUnresolved
	}
	if edge.Meta != nil {
		if candidate, ok := edge.Meta[QueryCandidateBranchMeta].(bool); ok && candidate {
			return StateCandidate
		}
	}
	if basetypes.IsUnresolvedTarget(edge.To) {
		return StateUnresolved
	}
	return StateResolved
}

// ConfidenceAllows applies the unified origin, score, and state policy.
func ConfidenceAllows(edge *basetypes.Edge, filter ConfidenceFilter) bool {
	if edge == nil {
		return false
	}
	if len(filter.Origins) > 0 && !containsFilterString(filter.Origins, edge.Origin) {
		return false
	}
	if len(filter.States) > 0 {
		state := ResolutionStateOf(edge)
		allowed := false
		for _, candidate := range filter.States {
			if candidate == state {
				allowed = true
				break
			}
		}
		if !allowed {
			return false
		}
	}
	return true
}
func allowedKinds(opts FilterOptions) (map[basetypes.EdgeKind]struct{}, bool) {
	if len(opts.AllowedKinds) == 0 && len(opts.AllowedFamilies) == 0 {
		return nil, false
	}
	allowed := make(map[basetypes.EdgeKind]struct{}, len(opts.AllowedKinds))
	for _, kind := range opts.AllowedKinds {
		allowed[kind] = struct{}{}
	}
	for _, kind := range basetypes.EdgeKindsForFamilies(opts.AllowedFamilies) {
		allowed[kind] = struct{}{}
	}
	return allowed, true
}

func allowedLayers(opts FilterOptions) (map[basetypes.RelationLayer]struct{}, bool) {
	if len(opts.AllowedLayers) == 0 {
		return nil, false
	}
	allowed := make(map[basetypes.RelationLayer]struct{}, len(opts.AllowedLayers))
	for _, layer := range opts.AllowedLayers {
		allowed[layer] = struct{}{}
	}
	return allowed, true
}
func uniqueFamilies(values []basetypes.RelationFamily) []basetypes.RelationFamily {
	seen := make(map[basetypes.RelationFamily]struct{}, len(values))
	result := make([]basetypes.RelationFamily, 0, len(values))
	for _, value := range values {
		if _, ok := seen[value]; ok {
			continue
		}
		seen[value] = struct{}{}
		result = append(result, value)
	}
	return result
}

func uniqueLayers(values []basetypes.RelationLayer) []basetypes.RelationLayer {
	seen := make(map[basetypes.RelationLayer]struct{}, len(values))
	result := make([]basetypes.RelationLayer, 0, len(values))
	for _, value := range values {
		if _, ok := seen[value]; ok {
			continue
		}
		seen[value] = struct{}{}
		result = append(result, value)
	}
	return result
}
func uniqueFilterStrings(values []string) []string {
	seen := make(map[string]struct{}, len(values))
	result := make([]string, 0, len(values))
	for _, value := range values {
		if _, exists := seen[value]; exists {
			continue
		}
		seen[value] = struct{}{}
		result = append(result, value)
	}
	return result
}
func containsFilterString(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}
