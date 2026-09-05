// Package fullvalueflow selects bounded callable candidates from graph evidence.
package fullvalueflow

import (
	"context"
	"sort"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/graph/graphquery"
	querypolicy "github.com/winezer0/codeindex/graph/graphquery/policy"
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

// Candidate describes one callable selected from graph evidence.
type Candidate struct {
	Node      *basetypes.Node
	Score     float64
	Reason    basetypes.EdgeKind
	Evidence  []string
	Ambiguous bool
}

// Result contains candidates and bounded-query diagnostics.
type Result struct {
	Candidates []Candidate
	Truncation graphquery.Truncation
}

type scoredCandidate struct {
	candidate Candidate
	endpoints map[string]struct{}
}

type candidateCollector struct {
	reader       graph_store.ContextStructuredQueryReader
	scored       map[string]*scoredCandidate
	scannedEdges int
	maxEdges     int
	truncated    bool
}

type candidateInput struct {
	nodeID, endpointID string
	endpoint           *basetypes.Node
	edge               *basetypes.Edge
	kind               basetypes.EdgeKind
	weight             float64
}

// Resolve selects deterministic callable candidates related to endpoints.
func Resolve(ctx context.Context, reader graph_store.ContextStructuredQueryReader, endpointIDs []string, budget querypolicy.Budget) (Result, error) {
	if ctx == nil {
		return Result{}, graph_store.ErrNilContext
	}
	if reader == nil {
		return Result{}, graph_store.ErrContextReaderUnavailable
	}
	budget = normalizeBudget(budget)
	endpoints, err := reader.GetNodesByIDsContext(ctx, endpointIDs)
	if err != nil {
		return Result{}, err
	}
	collector := candidateCollector{reader: reader, scored: make(map[string]*scoredCandidate), maxEdges: budget.MaxEdges}
	for _, endpointID := range endpointIDs {
		if collector.truncated {
			break
		}
		endpoint := endpoints[endpointID]
		if endpoint == nil {
			continue
		}
		if err := collector.collectEndpoint(ctx, endpointID, endpoint); err != nil {
			return Result{}, err
		}
	}
	if err := ctx.Err(); err != nil {
		return Result{}, err
	}
	candidatesTruncated := len(collector.scored) > budget.MaxCandidates
	result := Result{Candidates: finalize(collector.scored, budget.MaxCandidates), Truncation: graphquery.Truncation{Truncated: collector.truncated || candidatesTruncated, ScannedEdges: collector.scannedEdges}}
	if collector.truncated {
		result.Truncation.Reasons = append(result.Truncation.Reasons, graphquery.TruncationMaxEdges)
	}
	if candidatesTruncated {
		result.Truncation.Reasons = append(result.Truncation.Reasons, graphquery.TruncationMaxCandidates)
	}
	return result, nil
}

// collectEndpoint gathers bounded incoming and outgoing candidates.
func (c *candidateCollector) collectEndpoint(ctx context.Context, endpointID string, endpoint *basetypes.Node) error {
	for _, relation := range relations {
		outgoing, err := c.queryEdges(ctx, graph_store.EdgeQuery{FromIDs: []string{endpointID}, Kinds: []basetypes.EdgeKind{relation.kind}})
		if err != nil {
			return err
		}
		if err := c.collectEdges(ctx, outgoing, endpointID, endpoint, relation, false); err != nil || c.truncated {
			return err
		}
		incoming, err := c.queryEdges(ctx, graph_store.EdgeQuery{ToIDs: []string{endpointID}, Kinds: []basetypes.EdgeKind{relation.kind}})
		if err != nil {
			return err
		}
		if err := c.collectEdges(ctx, incoming, endpointID, endpoint, relation, true); err != nil || c.truncated {
			return err
		}
	}
	return nil
}

// queryEdges requests only the remaining budget plus one overflow sentinel.
func (c *candidateCollector) queryEdges(ctx context.Context, query graph_store.EdgeQuery) ([]*basetypes.Edge, error) {
	query.Limit = c.maxEdges - c.scannedEdges + 1
	return c.reader.QueryEdgesContext(ctx, query)
}

// collectEdges consumes eligible edges while enforcing the request-wide edge budget.
func (c *candidateCollector) collectEdges(ctx context.Context, edges []*basetypes.Edge, endpointID string, endpoint *basetypes.Node, relation struct {
	kind   basetypes.EdgeKind
	weight float64
}, incoming bool) error {
	for _, edge := range edges {
		if edge == nil || edge.Kind != relation.kind {
			continue
		}
		if c.scannedEdges >= c.maxEdges {
			c.truncated = true
			return nil
		}
		nodeID := edge.To
		if incoming {
			nodeID = edge.From
		}
		if err := c.addEdge(ctx, candidateInput{nodeID, endpointID, endpoint, edge, relation.kind, relation.weight}); err != nil {
			return err
		}
	}
	return nil
}

// addEdge merges one eligible edge into the candidate index.
func (c *candidateCollector) addEdge(ctx context.Context, input candidateInput) error {
	c.scannedEdges++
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
func normalizeBudget(budget querypolicy.Budget) querypolicy.Budget {
	if budget.MaxCandidates <= 0 {
		budget.MaxCandidates = 64
	}
	if budget.MaxEdges <= 0 {
		budget.MaxEdges = 512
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
