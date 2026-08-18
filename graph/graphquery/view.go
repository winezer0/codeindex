package graphquery

import (
	"context"
	"sort"
	"strconv"
	"strings"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// GraphView merges persisted graph edges with optional query-time projections.
type GraphView struct {
	contextReader graph_store.ContextQueryReader
	projectors    []ContextProjector
}

// NewContextGraphView creates a query view over the minimal context-only
// graph reader contract.
func NewContextGraphView(reader graph_store.ContextQueryReader, projectors ...ContextProjector) *GraphView {
	if reader == nil {
		return &GraphView{}
	}
	return &GraphView{contextReader: reader, projectors: projectors}
}

// OutgoingContext returns outgoing edges and preserves backend query errors.
func (v *GraphView) OutgoingContext(ctx context.Context, nodeID string, policy Policy) ([]*basetypes.Edge, error) {
	if v == nil || v.contextReader == nil {
		return nil, nil
	}
	edges, err := v.flowEdgesContext(ctx, nodeID, policy, false)
	if err != nil {
		return nil, err
	}
	edges = filterEdges(edges, policy)
	if projectionsEnabled(policy) {
		for _, projector := range v.projectors {
			projected, projectErr := projectorOutgoing(ctx, projector, nodeID, policy)
			if projectErr != nil {
				return nil, projectErr
			}
			edges = append(edges, filterEdges(projected, policy)...)
		}
	}
	return uniqueEdges(edges), nil
}

// IncomingContext returns incoming edges and preserves backend query errors.
func (v *GraphView) IncomingContext(ctx context.Context, nodeID string, policy Policy) ([]*basetypes.Edge, error) {
	if v == nil || v.contextReader == nil {
		return nil, nil
	}
	edges, err := v.flowEdgesContext(ctx, nodeID, policy, true)
	if err != nil {
		return nil, err
	}
	edges = filterEdges(edges, policy)
	if projectionsEnabled(policy) {
		for _, projector := range v.projectors {
			projected, projectErr := projectorIncoming(ctx, projector, nodeID, policy)
			if projectErr != nil {
				return nil, projectErr
			}
			edges = append(edges, filterEdges(projected, policy)...)
		}
	}
	return uniqueEdges(edges), nil
}

// OutgoingEvidenceContext returns persisted and enabled projected edges before
// policy filtering so bounded callers can explain rejected relations.
func (v *GraphView) OutgoingEvidenceContext(ctx context.Context, nodeID string, policy Policy) ([]*basetypes.Edge, error) {
	return v.evidenceContext(ctx, nodeID, policy, false)
}

// IncomingEvidenceContext returns persisted and enabled projected edges before
// policy filtering so bounded callers can explain rejected relations.
func (v *GraphView) IncomingEvidenceContext(ctx context.Context, nodeID string, policy Policy) ([]*basetypes.Edge, error) {
	return v.evidenceContext(ctx, nodeID, policy, true)
}

// OutgoingEvidenceContextBatch returns raw and projected outgoing evidence for
// a frontier in one backend adjacency query.
func (v *GraphView) OutgoingEvidenceContextBatch(ctx context.Context, nodeIDs []string, policy Policy) (map[string][]*basetypes.Edge, error) {
	return v.evidenceContextBatch(ctx, nodeIDs, policy, false)
}

// IncomingEvidenceContextBatch returns raw and projected incoming evidence for
// a frontier in one backend adjacency query.
func (v *GraphView) IncomingEvidenceContextBatch(ctx context.Context, nodeIDs []string, policy Policy) (map[string][]*basetypes.Edge, error) {
	return v.evidenceContextBatch(ctx, nodeIDs, policy, true)
}

func (v *GraphView) evidenceContext(ctx context.Context, nodeID string, policy Policy, reverse bool) ([]*basetypes.Edge, error) {
	all, err := v.evidenceContextBatch(ctx, []string{nodeID}, policy, reverse)
	if err != nil {
		return nil, err
	}
	return all[nodeID], nil
}

func (v *GraphView) evidenceContextBatch(ctx context.Context, nodeIDs []string, policy Policy, reverse bool) (map[string][]*basetypes.Edge, error) {
	result := make(map[string][]*basetypes.Edge, len(nodeIDs))
	if v == nil || v.contextReader == nil || len(nodeIDs) == 0 {
		return result, nil
	}
	var (
		edges map[string][]*basetypes.Edge
		err   error
	)
	if reverse {
		edges, err = v.contextReader.GetInEdgesByNodeIDsContext(ctx, nodeIDs)
	} else {
		edges, err = v.contextReader.GetOutEdgesByNodeIDsContext(ctx, nodeIDs)
	}
	if err != nil {
		return nil, err
	}
	if policy.Profile != "" {
		var opposite map[string][]*basetypes.Edge
		if reverse {
			opposite, err = v.contextReader.GetOutEdgesByNodeIDsContext(ctx, nodeIDs)
		} else {
			opposite, err = v.contextReader.GetInEdgesByNodeIDsContext(ctx, nodeIDs)
		}
		if err != nil {
			return nil, err
		}
		for _, nodeID := range nodeIDs {
			edges[nodeID] = normalizedProfileEdges(policy.Profile, edges[nodeID], opposite[nodeID])
		}
	}
	for _, nodeID := range nodeIDs {
		result[nodeID] = append(result[nodeID], edges[nodeID]...)
		if !projectionsEnabled(policy) {
			continue
		}
		for _, projector := range v.projectors {
			var projected []*basetypes.Edge
			if reverse {
				projected, err = projectorIncoming(ctx, projector, nodeID, policy)
			} else {
				projected, err = projectorOutgoing(ctx, projector, nodeID, policy)
			}
			if err != nil {
				return nil, err
			}
			result[nodeID] = append(result[nodeID], projected...)
		}
	}
	return result, nil
}

func projectionsEnabled(policy Policy) bool {
	if policy.DisableProjections {
		return false
	}
	if policy.IncludeRoutes || policy.IncludeDispatch || policy.Profile != "" {
		return true
	}
	for _, kind := range policy.AllowedKinds {
		if basetypes.IsProjectionEdge(kind) {
			return true
		}
	}
	return false
}

func (v *GraphView) flowEdgesContext(ctx context.Context, nodeID string, policy Policy, incoming bool) ([]*basetypes.Edge, error) {
	var primary []*basetypes.Edge
	var err error
	if incoming {
		primary, err = v.incomingContext(ctx, nodeID)
	} else {
		primary, err = v.outgoingContext(ctx, nodeID)
	}
	if err != nil || policy.Profile == "" {
		return primary, err
	}
	var opposite []*basetypes.Edge
	if incoming {
		opposite, err = v.outgoingContext(ctx, nodeID)
	} else {
		opposite, err = v.incomingContext(ctx, nodeID)
	}
	if err != nil {
		return nil, err
	}
	return normalizedProfileEdges(policy.Profile, primary, opposite), nil
}

func normalizedProfileEdges(profile basetypes.FlowProfile, primary, opposite []*basetypes.Edge) []*basetypes.Edge {
	out := make([]*basetypes.Edge, 0, len(primary)+len(opposite))
	for _, edge := range primary {
		if edge != nil && basetypes.FlowDirOf(profile, edge.Kind) == basetypes.FlowForward {
			out = append(out, edge)
		}
	}
	for _, edge := range opposite {
		if edge == nil || basetypes.FlowDirOf(profile, edge.Kind) != basetypes.FlowReverse {
			continue
		}
		clone := *edge
		clone.From, clone.To = edge.To, edge.From
		out = append(out, &clone)
	}
	return out
}

func projectorOutgoing(ctx context.Context, projector ContextProjector, nodeID string, policy Policy) ([]*basetypes.Edge, error) {
	return projector.OutgoingContext(ctx, nodeID, policy)
}

func projectorIncoming(ctx context.Context, projector ContextProjector, nodeID string, policy Policy) ([]*basetypes.Edge, error) {
	return projector.IncomingContext(ctx, nodeID, policy)
}

func (v *GraphView) outgoingContext(ctx context.Context, nodeID string) ([]*basetypes.Edge, error) {
	if v.contextReader != nil {
		return v.contextReader.GetOutEdgesContext(ctx, nodeID)
	}
	return nil, nil
}

func (v *GraphView) incomingContext(ctx context.Context, nodeID string) ([]*basetypes.Edge, error) {
	if v.contextReader != nil {
		return v.contextReader.GetInEdgesContext(ctx, nodeID)
	}
	return nil, nil
}

// ContextReader returns the context-aware query source.
func (v *GraphView) ContextReader() graph_store.ContextQueryReader {
	if v == nil {
		return nil
	}
	return v.contextReader
}

func filterEdges(edges []*basetypes.Edge, policy Policy) []*basetypes.Edge {
	return FilterEdges(edges, filterOptions(policy))
}

func uniqueEdges(edges []*basetypes.Edge) []*basetypes.Edge {
	seen := make(map[string]int, len(edges))
	out := make([]*basetypes.Edge, 0, len(edges))
	for _, edge := range edges {
		if edge == nil || edge.From == "" || edge.To == "" {
			continue
		}
		key := edgeEvidenceKey(edge)
		if basetypes.IsProjectionEdge(edge.Kind) {
			key = edge.From + "\x00" + edge.To + "\x00" + string(edge.Kind)
		}
		if index, exists := seen[key]; exists {
			if basetypes.IsProjectionEdge(edge.Kind) && projectionEvidence(edge) {
				out[index] = edge
			}
			continue
		}
		seen[key] = len(out)
		out = append(out, edge)
	}
	sort.SliceStable(out, func(i, j int) bool {
		return edgeEvidenceKey(out[i]) < edgeEvidenceKey(out[j])
	})
	return out
}

func projectionEvidence(edge *basetypes.Edge) bool {
	if edge == nil {
		return false
	}
	return edge.Via == basetypes.ViaRouteProjection || edge.Via == "query-dispatch" || strings.HasPrefix(edge.Via, "query-")
}

func edgeEvidenceKey(edge *basetypes.Edge) string {
	if edge == nil {
		return ""
	}
	return edge.From + "\x00" + edge.To + "\x00" + string(edge.Kind) + "\x00" + edge.SourceFile + "\x00" + strconv.Itoa(edge.Line) + "\x00" + edge.Origin + "\x00" + edge.ResolutionTier() + "\x00" + edge.Via
}
