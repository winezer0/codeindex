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
	edges, err := reader.AllEdgesContext(ctx)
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
	edges, err := reader.GetOutEdgesContext(ctx, nodeID)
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
	edges, err := reader.GetInEdgesContext(ctx, nodeID)
	if err != nil {
		return nil, err
	}
	return FilterEdges(edges, opts), nil
}

// FilterOptions defines query-side edge filtering conditions.
type FilterOptions struct {
	AllowedKinds       []basetypes.EdgeKind
	AllowedFamilies    []basetypes.RelationFamily
	MinConfidence      float64
	IncludeSpeculative bool
	OnlyPrecise        bool
	Origins            []string
	Tiers              []string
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
	Count   int
}

const (
	ReasonEmptyEdge         = "empty_edge"
	ReasonSpeculative       = "speculative"
	ReasonConfidence        = "confidence"
	ReasonRelationKind      = "relation_kind"
	DiagnosticUnknownFamily = "unknown_relation_family"
	DiagnosticEmptyFamily   = "empty_relation_family"
)

// Deprecated: use AllEdgesContext from a context-aware production path.
// AllEdges returns all edges matching the filter conditions.
func AllEdges(reader graph_store.Reader, opts FilterOptions) []*basetypes.Edge {
	if reader == nil {
		return nil
	}
	return FilterEdges(reader.AllEdges(), opts)
}

// Deprecated: use OutEdgesContext from a context-aware production path.
// OutEdges returns outgoing edges matching the filter conditions.
func OutEdges(reader graph_store.Reader, nodeID string, opts FilterOptions) []*basetypes.Edge {
	if reader == nil {
		return nil
	}
	return FilterEdges(reader.GetOutEdges(nodeID), opts)
}

// Deprecated: use InEdgesContext from a context-aware production path.
// InEdges returns incoming edges matching the filter conditions.
func InEdges(reader graph_store.Reader, nodeID string, opts FilterOptions) []*basetypes.Edge {
	if reader == nil {
		return nil
	}
	return FilterEdges(reader.GetInEdges(nodeID), opts)
}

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
	if !opts.IncludeSpeculative && isSpeculative(edge) {
		return Decision{Reason: ReasonSpeculative}
	}
	if opts.OnlyPrecise && !isPrecise(edge) {
		return Decision{Reason: ReasonConfidence}
	}
	if len(opts.Origins) > 0 && !containsFilterString(opts.Origins, edge.Origin) {
		return Decision{Reason: ReasonConfidence}
	}
	if len(opts.Tiers) > 0 && !containsFilterString(opts.Tiers, edge.ResolutionTier()) {
		return Decision{Reason: ReasonConfidence}
	}
	if opts.MinConfidence > 0 && edgeConfidence(edge) < opts.MinConfidence {
		return Decision{Reason: ReasonConfidence}
	}
	allowed, configured := allowedKinds(opts)
	if configured {
		if _, ok := allowed[edge.Kind]; !ok {
			return Decision{Reason: ReasonRelationKind}
		}
	}
	return Decision{Allowed: true}
}

// ExpandedKinds returns the deterministic union of exact and family selectors.
func ExpandedKinds(opts FilterOptions) []basetypes.EdgeKind {
	allowed, configured := allowedKinds(opts)
	if !configured {
		return nil
	}
	result := make([]basetypes.EdgeKind, 0, len(allowed))
	for _, kind := range basetypes.KnownEdgeKinds() {
		if _, ok := allowed[kind]; ok {
			result = append(result, kind)
		}
	}
	return result
}

// ValidateOptions reports unknown and empty relation-family selectors.
func ValidateOptions(opts FilterOptions) []Diagnostic {
	if len(opts.AllowedFamilies) == 0 {
		return nil
	}
	known := make(map[basetypes.RelationFamily]struct{}, len(basetypes.KnownRelationFamilies()))
	for _, family := range basetypes.KnownRelationFamilies() {
		known[family] = struct{}{}
	}
	var result []Diagnostic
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
	return result
}

func isSpeculative(edge *basetypes.Edge) bool {
	if edge.Origin == basetypes.OriginSpeculative {
		return true
	}
	if edge.Meta == nil {
		return false
	}
	value, ok := edge.Meta[basetypes.MetaSpeculative].(bool)
	return ok && value
}

func isPrecise(edge *basetypes.Edge) bool {
	tier := edge.ResolutionTier()
	return tier == basetypes.TierLSP || tier == basetypes.TierAST
}

func edgeConfidence(edge *basetypes.Edge) float64 {
	if edge.Confidence > 0 {
		return edge.Confidence
	}
	return basetypes.EdgeTierScore(edge.Origin, edge.Kind)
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

func containsFilterString(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}
