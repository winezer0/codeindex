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
	{kind: basetypes.EdgeMemberOf, weight: 1},
	{kind: basetypes.EdgeValueFlow, weight: 1},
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
	reader        graph_store.ContextStructuredQueryReader
	scored        map[string]*scoredCandidate
	scannedEdges  int
	maxEdges      int
	truncated     bool
	visited       map[string]bool
	seeds         map[string]bool
	seenEdges     map[basetypes.EdgeKey]bool
	seenNodes     map[string]bool
	fanout        map[string]map[string]bool
	maxNodes      int
	maxFanout     int
	reasons       []string
	depthBoundary bool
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
	seedIDs, seedsTruncated := boundedSeeds(endpointIDs, budget.MaxNodes)
	endpoints, err := reader.GetNodesByIDsContext(ctx, seedIDs)
	if err != nil {
		return Result{}, err
	}
	collector := candidateCollector{reader: reader, scored: make(map[string]*scoredCandidate), maxEdges: budget.MaxEdges, visited: map[string]bool{}, seeds: map[string]bool{}, seenEdges: map[basetypes.EdgeKey]bool{}}
	collector.seenNodes = map[string]bool{}
	collector.fanout = map[string]map[string]bool{}
	collector.maxNodes, collector.maxFanout = budget.MaxNodes, budget.MaxFanout
	for _, id := range seedIDs {
		collector.seeds[id] = true
		collector.seenNodes[id] = true
	}
	for _, endpointID := range seedIDs {
		if collector.truncated {
			break
		}
		endpoint := endpoints[endpointID]
		if endpoint == nil {
			continue
		}
		if !collector.admitNode(endpointID) {
			break
		}
		collector.visited[endpointID] = true
		if err := collector.collectEndpoint(ctx, endpointID, endpoint); err != nil {
			return Result{}, err
		}
	}
	if err := collector.collectDependencies(ctx, budget.MaxDepth); err != nil {
		return Result{}, err
	}
	if seedsTruncated {
		collector.truncate(graphquery.TruncationMaxNodes)
	}
	if err := ctx.Err(); err != nil {
		return Result{}, err
	}
	candidatesTruncated := len(collector.scored) > budget.MaxCandidates
	result := Result{Candidates: finalize(collector.scored, budget.MaxCandidates), Truncation: graphquery.Truncation{Truncated: collector.truncated || candidatesTruncated, ScannedEdges: collector.scannedEdges, ScannedNodes: len(collector.seenNodes), Reasons: collector.reasons}}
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

// queryEdges requests the global edge bound plus one sentinel because queries can overlap.
func (c *candidateCollector) queryEdges(ctx context.Context, query graph_store.EdgeQuery) ([]*basetypes.Edge, error) {
	query.Limit = c.maxEdges + 1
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
		key := basetypes.EdgeKeyOf(edge)
		if c.seenEdges[key] {
			continue
		}
		if c.scannedEdges >= c.maxEdges {
			c.truncate(graphquery.TruncationMaxEdges)
			return nil
		}
		c.seenEdges[key] = true
		nodeID := edge.To
		if incoming {
			nodeID = edge.From
		}
		if err := c.addEdge(ctx, candidateInput{nodeID, endpointID, endpoint, edge, relation.kind, relation.weight}); err != nil || c.truncated {
			return err
		}
	}
	return nil
}

// addEdge merges one eligible edge into the candidate index.
func (c *candidateCollector) addEdge(ctx context.Context, input candidateInput) error {
	c.scannedEdges++
	if !c.admitNode(input.nodeID) {
		return nil
	}
	node, err := c.reader.GetNodeContext(ctx, input.nodeID)
	if err != nil {
		return err
	}
	if c.seeds[input.nodeID] {
		return nil
	}
	if node == nil || !sameScope(node, input.endpoint) || !isCallable(node.Kind) {
		return nil
	}
	if !c.admitFanout(input.endpointID, node.ID) {
		return nil
	}
	if c.depthBoundary && c.scored[node.ID] == nil {
		c.truncate(graphquery.TruncationMaxDepth)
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
	if budget.MaxNodes <= 0 {
		budget.MaxNodes = 256
	}
	if budget.MaxFanout <= 0 {
		budget.MaxFanout = 32
	}
	if budget.MaxDepth <= 0 {
		budget.MaxDepth = 1
	}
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
	return left.RepoPrefix == right.RepoPrefix && left.WorkspaceID == right.WorkspaceID && left.ProjectID == right.ProjectID &&
		left.ScopeID == right.ScopeID && left.Language == right.Language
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
