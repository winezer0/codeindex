package qualitybaseline

import (
	"context"
	"fmt"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// GraphInvariantViolation records one structural or provenance contract failure.
type GraphInvariantViolation struct {
	Code string             `json:"code"`
	From string             `json:"from,omitempty"`
	To   string             `json:"to,omitempty"`
	Kind basetypes.EdgeKind `json:"kind,omitempty"`
}

// GraphInvariantReport summarizes full-graph checks without mutating graph data.
type GraphInvariantReport struct {
	NodeCount  int                       `json:"node_count"`
	EdgeCount  int                       `json:"edge_count"`
	Violations []GraphInvariantViolation `json:"violations,omitempty"`
}

// ValidateGraphInvariantsContext reads one graph snapshot and validates its contracts.
func ValidateGraphInvariantsContext(ctx context.Context, reader graph_store.ContextSnapshotReader) (GraphInvariantReport, error) {
	if ctx == nil {
		return GraphInvariantReport{}, graph_store.ErrNilContext
	}
	if reader == nil {
		return GraphInvariantReport{}, fmt.Errorf("graph snapshot reader is required")
	}
	nodes, err := graph_store.ReadAllNodesStrict(ctx, reader)
	if err != nil {
		return GraphInvariantReport{}, err
	}
	edges, err := graph_store.ReadAllEdgesStrict(ctx, reader)
	if err != nil {
		return GraphInvariantReport{}, err
	}
	return ValidateGraphInvariants(nodes, edges), nil
}

// ValidateGraphInvariants checks endpoint, edge kind, Origin, and low-confidence contracts.
func ValidateGraphInvariants(nodes []*basetypes.Node, edges []*basetypes.Edge) GraphInvariantReport {
	report := GraphInvariantReport{NodeCount: len(nodes), EdgeCount: len(edges)}
	nodeIDs := make(map[string]struct{}, len(nodes))
	for _, node := range nodes {
		if node != nil && node.ID != "" {
			nodeIDs[node.ID] = struct{}{}
		}
	}
	for _, edge := range edges {
		if edge == nil {
			report.addViolation(GraphInvariantViolation{Code: "nil_edge"})
			continue
		}
		if edge.From == "" {
			report.addViolation(edgeViolation("missing_from", edge))
		} else if _, ok := nodeIDs[edge.From]; !ok {
			report.addViolation(edgeViolation("missing_from_node", edge))
		}
		if edge.To == "" {
			report.addViolation(edgeViolation("missing_to", edge))
		} else if !basetypes.IsUnresolvedTarget(edge.To) {
			if _, ok := nodeIDs[edge.To]; !ok {
				report.addViolation(edgeViolation("missing_to_node", edge))
			}
		}
		if edge.Kind == "" {
			report.addViolation(edgeViolation("missing_edge_kind", edge))
		}
		if edge.Origin == "" {
			report.addViolation(edgeViolation("missing_origin", edge))
		}
		if basetypes.IsUnresolvedTarget(edge.To) && edgeStringMeta(edge, basetypes.MetaResolverReason) == "" {
			report.addViolation(edgeViolation("unresolved_missing_reason", edge))
		}
		if lowConfidenceMetadataMissing(ChainHopFromEdge(edge)) {
			report.addViolation(edgeViolation("low_confidence_missing_metadata", edge))
		}
	}
	return report
}

// Valid reports whether no graph invariant violations were found.
func (report GraphInvariantReport) Valid() bool {
	return len(report.Violations) == 0
}
func (report *GraphInvariantReport) addViolation(violation GraphInvariantViolation) {
	report.Violations = append(report.Violations, violation)
}
func edgeViolation(code string, edge *basetypes.Edge) GraphInvariantViolation {
	return GraphInvariantViolation{Code: code, From: edge.From, To: edge.To, Kind: edge.Kind}
}
