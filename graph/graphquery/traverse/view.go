package traverse

import (
	"context"
	"sort"
	"strconv"

	"github.com/winezer0/codeindex/graph/graph_store"
	querypolicy "github.com/winezer0/codeindex/graph/graphquery/policy"
	"github.com/winezer0/parser/basetypes"
)

// GraphView merges persisted graph edges with optional query-time projections.
type GraphView struct {
	contextReader graph_store.ContextQueryReader
	projectors    []ContextProjector
	gapCodes      []string
}

type projectorApplicability interface {
	Applies(Policy) bool
}

type valueFlowGapSource interface {
	ValueFlowGapCodes() []string
}

// ValueFlowGapCodes preserves immutable overlay completeness when callers rebuild a query view.
func (r *factsOverlayReader) ValueFlowGapCodes() []string {
	return append([]string(nil), r.gapCodes...)
}

// newContextGraphView creates a query view over the minimal context-only
// graph reader contract.
func newContextGraphView(reader graph_store.ContextQueryReader, projectors ...ContextProjector) *GraphView {
	if reader == nil {
		return &GraphView{}
	}
	view := &GraphView{contextReader: reader, projectors: projectors}
	if source, ok := reader.(valueFlowGapSource); ok {
		view.gapCodes = source.ValueFlowGapCodes()
	}
	return view
}

// OutgoingContext returns outgoing edges and preserves backend query errors.
func (v *GraphView) OutgoingContext(ctx context.Context, nodeID string, policy Policy) ([]*basetypes.Edge, error) {
	result, err := v.OutgoingContextBatch(ctx, []string{nodeID}, policy)
	return result[nodeID], err
}

// OutgoingContextBatch returns filtered outgoing edges for one frontier.
func (v *GraphView) OutgoingContextBatch(ctx context.Context, nodeIDs []string, policy Policy) (map[string][]*basetypes.Edge, error) {
	return v.contextBatch(ctx, nodeIDs, policy, false)
}

func expandPotentialEdgesBatch(ctx context.Context, reader graph_store.ContextQueryReader, edgesByNode map[string][]*basetypes.Edge, policy Policy) (map[string][]*basetypes.Edge, error) {
	if reader == nil || !candidateExpansionEnabled(policy) {
		return edgesByNode, nil
	}
	maxCandidates := policy.Budget.MaxCandidates
	if maxCandidates <= 0 {
		maxCandidates = basetypes.DefaultPersistedCandidateLimit
	}
	ids := make([]string, 0)
	seen := make(map[string]struct{})
	for _, edges := range edgesByNode {
		for _, edge := range edges {
			if edge == nil || !basetypes.IsUnresolvedTarget(edge.To) {
				continue
			}
			if !candidateEdgeExpansionEnabled(policy, edge) {
				continue
			}
			candidates := CandidateNodeIDsFromEdge(edge)
			if len(candidates) > maxCandidates {
				recordCandidateOverflow(ctx, len(candidates))
				continue
			}
			for _, id := range candidates {
				if id != "" {
					if _, exists := seen[id]; !exists {
						seen[id] = struct{}{}
						ids = append(ids, id)
					}
				}
			}
		}
	}
	nodes, err := reader.GetNodesByIDsContext(ctx, ids)
	if err != nil {
		return nil, err
	}
	materialized := 0
	for nodeID, edges := range edgesByNode {
		out := append([]*basetypes.Edge(nil), edges...)
		for _, edge := range edges {
			if edge == nil || !basetypes.IsUnresolvedTarget(edge.To) {
				continue
			}
			if !candidateEdgeExpansionEnabled(policy, edge) {
				continue
			}
			candidates := CandidateNodeIDsFromEdge(edge)
			if len(candidates) > maxCandidates {
				continue
			}
			for _, id := range candidates {
				if id == "" || nodes[id] == nil {
					continue
				}
				clone := *edge
				clone.To = id
				clone.Meta = CloneQueryMeta(edge.Meta)
				clone.Meta[basetypes.MetaCandidateEvidence] = candidateEvidenceForID(edge, id)
				clone.Meta[basetypes.MetaQueryCandidateBranch] = true
				out = append(out, &clone)
				materialized++
			}
		}
		edgesByNode[nodeID] = out
	}
	recordQueryWork(ctx, 0, materialized, materialized)
	return edgesByNode, nil
}

func candidateEvidenceForID(edge *basetypes.Edge, candidateID string) []basetypes.CandidateEvidence {
	for _, evidence := range CandidateEvidenceFromEdge(edge) {
		if evidence.CandidateID == candidateID {
			return []basetypes.CandidateEvidence{evidence}
		}
	}
	return nil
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
	result, err := v.IncomingContextBatch(ctx, []string{nodeID}, policy)
	return result[nodeID], err
}

// IncomingContextBatch returns filtered incoming edges for one frontier.
func (v *GraphView) IncomingContextBatch(ctx context.Context, nodeIDs []string, policy Policy) (map[string][]*basetypes.Edge, error) {
	return v.contextBatch(ctx, nodeIDs, policy, true)
}

func (v *GraphView) contextBatch(ctx context.Context, nodeIDs []string, policy Policy, reverse bool) (map[string][]*basetypes.Edge, error) {
	result := make(map[string][]*basetypes.Edge, len(nodeIDs))
	if v == nil || v.contextReader == nil || len(nodeIDs) == 0 {
		return result, nil
	}
	policy = querypolicy.Normalize(policy)
	evidence, err := v.evidenceContextBatch(ctx, nodeIDs, policy, reverse)
	if err != nil {
		return nil, err
	}
	callbacks := callbackFlowQuery{reader: v.contextReader, policy: policy, reverse: reverse}
	if err := callbacks.expand(ctx, nodeIDs, evidence); err != nil {
		return nil, err
	}
	recordQueryWork(ctx, 0, edgeMapSize(evidence), 0)
	if reverse {
		for _, nodeID := range nodeIDs {
			evidence[nodeID] = filterEdges(evidence[nodeID], policy)
		}
		evidence, err = expandIncomingPotentialEdgesBatch(ctx, v.contextReader, nodeIDs, evidence, policy)
	} else {
		evidence, err = expandPotentialEdgesBatch(ctx, v.contextReader, evidence, policy)
	}
	if err != nil {
		return nil, err
	}
	for _, nodeID := range nodeIDs {
		edges := evidence[nodeID]
		if !reverse {
			edges = filterEdges(edges, policy)
		}
		result[nodeID] = uniqueEdges(edges)
	}
	return result, nil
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
	recordQueryWork(ctx, edgeMapSize(edges), 0, 0)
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
		recordQueryWork(ctx, edgeMapSize(opposite), 0, 0)
		for _, nodeID := range nodeIDs {
			edges[nodeID] = normalizedProfileEdges(policy.Profile, edges[nodeID], opposite[nodeID])
		}
	}
	for _, nodeID := range nodeIDs {
		result[nodeID] = append(result[nodeID], edges[nodeID]...)
	}
	if !querypolicy.ProjectionsEnabled(policy) {
		return result, nil
	}
	for _, projector := range v.projectors {
		if applicable, ok := projector.(projectorApplicability); ok && !applicable.Applies(policy) {
			continue
		}
		var projected map[string][]*basetypes.Edge
		if reverse {
			projected, err = projector.IncomingContextBatch(ctx, nodeIDs, policy)
		} else {
			projected, err = projector.OutgoingContextBatch(ctx, nodeIDs, policy)
		}
		if err != nil {
			return nil, err
		}
		recordQueryWork(ctx, 0, 0, edgeMapSize(projected))
		for _, nodeID := range nodeIDs {
			result[nodeID] = append(result[nodeID], projected[nodeID]...)
		}
	}
	return result, nil
}

func policyAllowsProjection(policy Policy, kinds ...basetypes.EdgeKind) bool {
	allowed := expandedKinds(policy)
	for _, candidate := range kinds {
		for _, kind := range allowed {
			if kind == candidate {
				return true
			}
		}
	}
	return false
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
