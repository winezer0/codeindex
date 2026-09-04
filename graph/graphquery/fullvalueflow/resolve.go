// Package fullvalueflow selects bounded callable candidates from graph evidence.
package fullvalueflow

import (
	"context"
	"sort"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

var relations = []struct {
	kind   basetypes.EdgeKind
	weight float64
}{
	{kind: basetypes.EdgeProvides, weight: 4},
	{kind: basetypes.EdgeImplements, weight: 3},
	{kind: basetypes.EdgeExtends, weight: 3},
	{kind: basetypes.EdgeCalls, weight: 2},
}

// Budget bounds candidate resolution work and output.
type Budget struct {
	MaxCandidates     int
	MaxTraversalEdges int
}

// Candidate describes one callable selected from graph evidence.
type Candidate struct {
	Node      *basetypes.Node
	Score     float64
	Reason    basetypes.EdgeKind
	Evidence  []string
	Ambiguous bool
}

type scoredCandidate struct {
	candidate Candidate
	endpoints map[string]struct{}
}

type candidateCollector struct {
	reader graph_store.ContextQueryReader
	scored map[string]*scoredCandidate
}

type candidateInput struct {
	nodeID, endpointID string
	endpoint           *basetypes.Node
	edge               *basetypes.Edge
	kind               basetypes.EdgeKind
	weight             float64
}

// Resolve selects deterministic callable candidates related to endpoints.
func Resolve(ctx context.Context, reader graph_store.ContextQueryReader, endpointIDs []string, budget Budget) ([]Candidate, error) {
	if ctx == nil {
		return nil, graph_store.ErrNilContext
	}
	if reader == nil {
		return nil, graph_store.ErrContextReaderUnavailable
	}
	budget = normalizeBudget(budget)
	endpoints, err := reader.GetNodesByIDsContext(ctx, endpointIDs)
	if err != nil {
		return nil, err
	}
	collector := candidateCollector{reader: reader, scored: make(map[string]*scoredCandidate)}
	for _, endpointID := range endpointIDs {
		endpoint := endpoints[endpointID]
		if endpoint == nil {
			continue
		}
		if err := collector.collectEndpoint(ctx, endpointID, endpoint, budget.MaxTraversalEdges); err != nil {
			return nil, err
		}
	}
	return finalize(collector.scored, budget.MaxCandidates), ctx.Err()
}

// collectEndpoint gathers bounded incoming and outgoing candidates.
func (c candidateCollector) collectEndpoint(ctx context.Context, endpointID string, endpoint *basetypes.Node, limit int) error {
	outgoing, err := c.reader.GetOutEdgesContext(ctx, endpointID)
	if err != nil {
		return err
	}
	incoming, err := c.reader.GetInEdgesContext(ctx, endpointID)
	if err != nil {
		return err
	}
	for _, relation := range relations {
		for _, edge := range boundedEdges(outgoing, relation.kind, limit) {
			if err := c.addEdge(ctx, candidateInput{edge.To, endpointID, endpoint, edge, relation.kind, relation.weight}); err != nil {
				return err
			}
		}
		for _, edge := range boundedEdges(incoming, relation.kind, limit) {
			if err := c.addEdge(ctx, candidateInput{edge.From, endpointID, endpoint, edge, relation.kind, relation.weight}); err != nil {
				return err
			}
		}
	}
	return nil
}

// addEdge merges one eligible edge into the candidate index.
func (c candidateCollector) addEdge(ctx context.Context, input candidateInput) error {
	node, err := c.reader.GetNodeContext(ctx, input.nodeID)
	if err != nil {
		return err
	}
	if node == nil || !sameScope(node, input.endpoint) || !isCallable(node.Kind) {
		return nil
	}
	evidence := string(input.kind)
	if input.edge.Origin != "" {
		evidence += ":" + input.edge.Origin
	}
	item := c.scored[node.ID]
	if item == nil {
		item = &scoredCandidate{candidate: Candidate{Node: node, Reason: input.kind}, endpoints: make(map[string]struct{})}
		c.scored[node.ID] = item
	}
	score := basetypes.OriginScore(input.edge.Origin) * input.weight
	if score > item.candidate.Score {
		item.candidate.Score, item.candidate.Reason = score, input.kind
	}
	item.endpoints[input.endpointID] = struct{}{}
	if !contains(item.candidate.Evidence, evidence) {
		item.candidate.Evidence = append(item.candidate.Evidence, evidence)
	}
	return nil
}

// boundedEdges selects at most limit edges of one kind.
func boundedEdges(edges []*basetypes.Edge, kind basetypes.EdgeKind, limit int) []*basetypes.Edge {
	result := make([]*basetypes.Edge, 0, limit)
	for _, edge := range edges {
		if edge != nil && edge.Kind == kind {
			result = append(result, edge)
			if len(result) >= limit {
				break
			}
		}
	}
	return result
}

// finalize sorts candidates, marks top-score ties, and applies the output bound.
func finalize(scored map[string]*scoredCandidate, limit int) []Candidate {
	result := make([]Candidate, 0, len(scored))
	for _, item := range scored {
		sort.Strings(item.candidate.Evidence)
		result = append(result, item.candidate)
	}
	sort.Slice(result, func(i, j int) bool {
		if result[i].Score != result[j].Score {
			return result[i].Score > result[j].Score
		}
		if result[i].Node.FilePath != result[j].Node.FilePath {
			return result[i].Node.FilePath < result[j].Node.FilePath
		}
		return result[i].Node.ID < result[j].Node.ID
	})
	if len(result) > 1 {
		top := result[0].Score
		for i := range result {
			if result[i].Score != top {
				break
			}
			result[i].Ambiguous = true
		}
	}
	if len(result) > limit {
		result = result[:limit]
	}
	return result
}

// normalizeBudget applies conservative production defaults.
func normalizeBudget(budget Budget) Budget {
	if budget.MaxCandidates <= 0 {
		budget.MaxCandidates = 64
	}
	if budget.MaxTraversalEdges <= 0 {
		budget.MaxTraversalEdges = 512
	}
	return budget
}

// sameScope reports whether two nodes belong to one graph scope.
func sameScope(left, right *basetypes.Node) bool {
	return left.RepoPrefix == right.RepoPrefix && left.WorkspaceID == right.WorkspaceID && left.ProjectID == right.ProjectID
}

// isCallable reports whether kind can own value-flow facts.
func isCallable(kind basetypes.NodeKind) bool {
	return kind == basetypes.KindFunction || kind == basetypes.KindMethod || kind == basetypes.KindClosure
}

// contains reports whether values contains target.
func contains(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}
