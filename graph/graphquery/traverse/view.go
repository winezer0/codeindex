package traverse

import (
	"context"
	"sort"
	"strconv"

	"github.com/winezer0/codeindex/graph/graph_store"
	querypolicy "github.com/winezer0/codeindex/graph/graphquery/policy"
	"github.com/winezer0/parser/basetypes"
)

// QueryCandidateBranchMeta marks a transient candidate edge materialized only
// for one query; it is never persisted.
const QueryCandidateBranchMeta = basetypes.MetaQueryCandidateBranch

// GraphView merges persisted graph edges with optional query-time projections.
type GraphView struct {
	contextReader graph_store.ContextQueryReader
	projectors    []ContextProjector
}

// newContextGraphView creates a query view over the minimal context-only
// graph reader contract.
func newContextGraphView(reader graph_store.ContextQueryReader, projectors ...ContextProjector) *GraphView {
	if reader == nil {
		return &GraphView{}
	}
	return &GraphView{contextReader: reader, projectors: projectors}
}

// NewGraphView creates a canonical persisted-and-projected graph view.
func NewGraphView(reader graph_store.ContextQueryReader, projectors ...ContextProjector) *GraphView {
	return newContextGraphView(reader, projectors...)
}

// OutgoingContext returns outgoing edges and preserves backend query errors.
func (v *GraphView) OutgoingContext(ctx context.Context, nodeID string, policy Policy) ([]*basetypes.Edge, error) {
	if v == nil || v.contextReader == nil {
		return nil, nil
	}
	policy = querypolicy.Normalize(policy)
	edges, err := v.flowEdgesContext(ctx, nodeID, policy, false)
	if err != nil {
		return nil, err
	}
	if querypolicy.ProjectionsEnabled(policy) {
		for _, projector := range v.projectors {
			projected, projectErr := projectorOutgoing(ctx, projector, nodeID, policy)
			if projectErr != nil {
				return nil, projectErr
			}
			edges = append(edges, projected...)
		}
	}
	edges, err = expandPotentialEdges(ctx, v.contextReader, edges, policy)
	if err != nil {
		return nil, err
	}
	return uniqueEdges(filterEdges(edges, policy)), nil
}

// expandPotentialEdges materializes candidate targets only in the query view.
// The persisted unresolved edge remains untouched; each clone is explicitly
// marked so path results remain potential rather than confirmed.
func expandPotentialEdges(ctx context.Context, reader graph_store.ContextQueryReader, edges []*basetypes.Edge, policy Policy) ([]*basetypes.Edge, error) {
	if reader == nil || !candidateExpansionEnabled(policy) {
		return edges, nil
	}
	maxCandidates := policy.Budget.MaxCandidates
	if maxCandidates <= 0 {
		maxCandidates = 8
	}
	out := append([]*basetypes.Edge(nil), edges...)
	for _, edge := range edges {
		if edge == nil || !basetypes.IsUnresolvedTarget(edge.To) {
			continue
		}
		ids := CandidateNodeIDsFromEdge(edge)
		if len(ids) == 0 {
			continue
		}
		if len(ids) > maxCandidates {
			ids = ids[:maxCandidates]
		}
		nodes, err := reader.GetNodesByIDsContext(ctx, ids)
		if err != nil {
			return nil, err
		}
		for _, id := range ids {
			if id == "" || nodes[id] == nil {
				continue
			}
			clone := *edge
			clone.To = id
			clone.Meta = CloneQueryMeta(edge.Meta)
			clone.Meta[QueryCandidateBranchMeta] = true
			out = append(out, &clone)
		}
	}
	return out, nil
}

// ContainsResolutionState reports whether states contains wanted.
func ContainsResolutionState(states []ResolutionState, wanted ResolutionState) bool {
	for _, state := range states {
		if state == wanted {
			return true
		}
	}
	return false
}

// CloneQueryMeta copies query-time edge metadata.
func CloneQueryMeta(meta map[string]any) map[string]any {
	if len(meta) == 0 {
		return make(map[string]any)
	}
	clone := make(map[string]any, len(meta)+1)
	for key, value := range meta {
		clone[key] = value
	}
	return clone
}

// IncomingContext returns incoming edges and preserves backend query errors.
func (v *GraphView) IncomingContext(ctx context.Context, nodeID string, policy Policy) ([]*basetypes.Edge, error) {
	if v == nil || v.contextReader == nil {
		return nil, nil
	}
	policy = querypolicy.Normalize(policy)
	edges, err := v.flowEdgesContext(ctx, nodeID, policy, true)
	if err != nil {
		return nil, err
	}
	edges = filterEdges(edges, policy)
	if querypolicy.ProjectionsEnabled(policy) {
		for _, projector := range v.projectors {
			projected, projectErr := projectorIncoming(ctx, projector, nodeID, policy)
			if projectErr != nil {
				return nil, projectErr
			}
			edges = append(edges, filterEdges(projected, policy)...)
		}
	}
	edges, err = expandIncomingPotentialEdges(ctx, v.contextReader, nodeID, edges, policy)
	if err != nil {
		return nil, err
	}
	return uniqueEdges(edges), nil
}

type incomingCandidateProjection struct {
	edge *basetypes.Edge
	id   string
}

func expandIncomingPotentialEdges(ctx context.Context, reader graph_store.ContextQueryReader, nodeID string, edges []*basetypes.Edge, policy Policy) ([]*basetypes.Edge, error) {
	if reader == nil || nodeID == "" || !candidateExpansionEnabled(policy) {
		return edges, nil
	}
	all, err := graph_store.ReadAllEdgesStrict(ctx, reader)
	if err != nil {
		return nil, err
	}
	maxCandidates := policy.Budget.MaxCandidates
	if maxCandidates <= 0 {
		maxCandidates = 8
	}
	projections := make([]incomingCandidateProjection, 0)
	for _, edge := range all {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if edge == nil || !basetypes.IsUnresolvedTarget(edge.To) {
			continue
		}
		candidateIDs := CandidateNodeIDsFromEdge(edge)
		if len(candidateIDs) > maxCandidates {
			candidateIDs = candidateIDs[:maxCandidates]
		}
		for _, candidateID := range candidateIDs {
			if candidateID == nodeID {
				projections = append(projections, incomingCandidateProjection{edge: edge, id: candidateID})
				break
			}
		}
	}
	if len(projections) == 0 {
		return edges, nil
	}
	nodes, err := reader.GetNodesByIDsContext(ctx, []string{nodeID})
	if err != nil {
		return nil, err
	}
	if nodes[nodeID] == nil {
		return edges, nil
	}
	for _, projection := range projections {
		clone := *projection.edge
		clone.To = projection.id
		clone.Meta = CloneQueryMeta(projection.edge.Meta)
		clone.Meta[QueryCandidateBranchMeta] = true
		if !Evaluate(&clone, filterOptions(policy)).Allowed {
			continue
		}
		edges = append(edges, &clone)
	}
	return edges, nil
}
func candidateExpansionEnabled(policy Policy) bool {
	if !policy.IncludeDynamicCandidates {
		return false
	}
	return len(policy.Confidence.States) == 0 || ContainsResolutionState(policy.Confidence.States, StateCandidate)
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
		edges, err = graph_store.ReadInEdgesByNodeIDsStrict(ctx, v.contextReader, nodeIDs)
	} else {
		edges, err = graph_store.ReadOutEdgesByNodeIDsStrict(ctx, v.contextReader, nodeIDs)
	}
	if err != nil {
		return nil, err
	}
	if policy.Profile != "" {
		var opposite map[string][]*basetypes.Edge
		if reverse {
			opposite, err = graph_store.ReadOutEdgesByNodeIDsStrict(ctx, v.contextReader, nodeIDs)
		} else {
			opposite, err = graph_store.ReadInEdgesByNodeIDsStrict(ctx, v.contextReader, nodeIDs)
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
		if !querypolicy.ProjectionsEnabled(policy) {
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
		if profileAllowsEdge(profile, edge) && basetypes.FlowDirOf(profile, edge.Kind) == basetypes.FlowForward {
			out = append(out, edge)
		}
	}
	for _, edge := range opposite {
		if !profileAllowsEdge(profile, edge) || basetypes.FlowDirOf(profile, edge.Kind) != basetypes.FlowReverse {
			continue
		}
		clone := *edge
		clone.From, clone.To = edge.To, edge.From
		out = append(out, &clone)
	}
	return out
}

func profileAllowsEdge(profile basetypes.FlowProfile, edge *basetypes.Edge) bool {
	if edge == nil {
		return false
	}
	if profile != basetypes.FlowEvent {
		return true
	}
	switch edge.Kind {
	case basetypes.EdgeProvides, basetypes.EdgeConsumes, basetypes.EdgeMatches:
		contractType, _ := edge.Meta[basetypes.MetaType].(string)
		return contractType == basetypes.ContractTopic
	default:
		return true
	}
}
func projectorOutgoing(ctx context.Context, projector ContextProjector, nodeID string, policy Policy) ([]*basetypes.Edge, error) {
	return projector.OutgoingContext(ctx, nodeID, policy)
}
func projectorIncoming(ctx context.Context, projector ContextProjector, nodeID string, policy Policy) ([]*basetypes.Edge, error) {
	return projector.IncomingContext(ctx, nodeID, policy)
}
func (v *GraphView) outgoingContext(ctx context.Context, nodeID string) ([]*basetypes.Edge, error) {
	if v.contextReader != nil {
		return graph_store.ReadOutEdgesStrict(ctx, v.contextReader, nodeID)
	}
	return nil, nil
}
func (v *GraphView) incomingContext(ctx context.Context, nodeID string) ([]*basetypes.Edge, error) {
	if v.contextReader != nil {
		return graph_store.ReadInEdgesStrict(ctx, v.contextReader, nodeID)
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
	return edge != nil && edge.Meta != nil && edge.Meta[basetypes.MetaDerivedFrom] != nil
}
func edgeEvidenceKey(edge *basetypes.Edge) string {
	if edge == nil {
		return ""
	}
	return edge.From + "\x00" + edge.To + "\x00" + string(edge.Kind) + "\x00" + edge.SourceFile + "\x00" + strconv.Itoa(edge.Line) + "\x00" + edge.Origin
}
