package seed

import (
	"context"

	"github.com/winezer0/codeindex/graph/graph_store"
	querypolicy "github.com/winezer0/codeindex/graph/graphquery/policy"
	"github.com/winezer0/codeindex/graph/graphquery/traverse"
	"github.com/winezer0/parser/basetypes"
)

// Service combines seed resolution with generic traversal.
type Service struct {
	reader    graph_store.ContextQueryReader
	traversal TraversalQuery
	resolver  *SeedResolver
}

// NewService creates seed-backed queries over one graph reader and traversal engine.
func NewService(reader graph_store.ContextQueryReader, traversal TraversalQuery) *Service {
	return &Service{reader: reader, traversal: traversal, resolver: NewSeedResolver(reader)}
}

// QueryForward resolves source expressions and follows outgoing paths.
func (e *Service) QueryForward(ctx context.Context, sources []SeedQuery, policy Policy) (SeedQueryResult, error) {
	policy = querypolicy.Normalize(policy)
	candidates, err := e.resolveSeedQueries(ctx, sources, policy)
	if err != nil {
		return SeedQueryResult{}, err
	}
	result := SeedQueryResult{Sources: candidates}
	if len(candidates) == 0 {
		return result, nil
	}
	result.QueryResult, err = e.traversal.QueryContext(ctx, QueryRequest{
		Starts: candidateIDs(candidates), Direction: querypolicy.DirectionForward, Policy: policy,
	})
	if err != nil {
		return SeedQueryResult{}, err
	}
	result.Nodes, err = e.collectResultNodes(ctx, result.QueryResult, candidates)
	if err != nil {
		return SeedQueryResult{}, err
	}
	result.QueryResult = applySeedConfidence(result.QueryResult, candidateScores(candidates), nil)
	return result, nil
}

// QueryReverse resolves sink expressions and follows incoming paths.
func (e *Service) QueryReverse(ctx context.Context, sinks []SeedQuery, policy Policy) (SeedQueryResult, error) {
	policy = querypolicy.Normalize(policy)
	candidates, err := e.resolveSeedQueries(ctx, sinks, policy)
	if err != nil {
		return SeedQueryResult{}, err
	}
	result := SeedQueryResult{Targets: candidates}
	if len(candidates) == 0 {
		return result, nil
	}
	result.QueryResult, err = e.traversal.QueryContext(ctx, QueryRequest{
		Starts: candidateIDs(candidates), Direction: querypolicy.DirectionReverse, Policy: policy,
	})
	if err != nil {
		return SeedQueryResult{}, err
	}
	result.Nodes, err = e.collectResultNodes(ctx, result.QueryResult, candidates)
	if err != nil {
		return SeedQueryResult{}, err
	}
	result.QueryResult = applySeedConfidence(result.QueryResult, nil, candidateScores(candidates))
	return result, nil
}

// QueryBetween resolves source and sink expressions and searches candidate pairs.
func (e *Service) QueryBetween(ctx context.Context, sources, sinks []SeedQuery, policy Policy) (SeedQueryResult, error) {
	policy = querypolicy.Normalize(policy)
	sourceCandidates, err := e.resolveSeedQueries(ctx, sources, policy)
	if err != nil {
		return SeedQueryResult{}, err
	}
	targetCandidates, err := e.resolveSeedQueries(ctx, sinks, policy)
	if err != nil {
		return SeedQueryResult{}, err
	}
	result := SeedQueryResult{Sources: sourceCandidates, Targets: targetCandidates}
	if len(sourceCandidates) == 0 || len(targetCandidates) == 0 {
		return result, nil
	}
	result.QueryResult, err = e.traversal.QueryContext(ctx, QueryRequest{
		Starts: candidateIDs(sourceCandidates), Targets: candidateIDs(targetCandidates),
		Direction: querypolicy.DirectionBidirectional, Policy: policy,
	})
	if err != nil {
		return SeedQueryResult{}, err
	}
	result.Nodes, err = e.collectResultNodes(ctx, result.QueryResult, sourceCandidates, targetCandidates)
	if err != nil {
		return SeedQueryResult{}, err
	}
	result.QueryResult = applySeedConfidence(
		result.QueryResult,
		candidateScores(sourceCandidates),
		candidateScores(targetCandidates),
	)
	return result, nil
}
func (e *Service) collectResultNodes(ctx context.Context, result QueryResult, candidates ...[]SeedCandidate) (map[string]*basetypes.Node, error) {
	if e == nil || e.reader == nil {
		return nil, nil
	}
	return traverse.CollectResultNodesContext(ctx, e.reader, result, candidates...)
}
func (e *Service) resolveSeedQueries(ctx context.Context, queries []SeedQuery, policy Policy) ([]SeedCandidate, error) {
	if e == nil || e.resolver == nil {
		return nil, nil
	}
	resolvePolicy := SeedResolvePolicy{
		AllowFuzzy:    policy.AllowFuzzySeeds,
		MinScore:      policy.MinSeedConfidence,
		MaxCandidates: policy.MaxSeedCandidates,
		Relations:     policy.SeedRelations,
	}
	resolvePolicy = normalizeSeedPolicy(resolvePolicy)
	merged := make(map[string]SeedCandidate)
	for _, query := range queries {
		candidates, err := e.resolver.Resolve(ctx, query, resolvePolicy)
		if err != nil {
			return nil, err
		}
		for _, candidate := range candidates {
			mergeCandidate(merged, candidate)
		}
	}
	result := rankedCandidates(merged, resolvePolicy)
	markAmbiguous(result)
	return result, nil
}
func candidateIDs(candidates []SeedCandidate) []string {
	ids := make([]string, 0, len(candidates))
	seen := make(map[string]struct{}, len(candidates))
	for _, candidate := range candidates {
		if candidate.Node == nil || candidate.Node.ID == "" {
			continue
		}
		if _, exists := seen[candidate.Node.ID]; exists {
			continue
		}
		seen[candidate.Node.ID] = struct{}{}
		ids = append(ids, candidate.Node.ID)
	}
	return ids
}
func candidateScores(candidates []SeedCandidate) map[string]float64 {
	scores := make(map[string]float64, len(candidates))
	for _, candidate := range candidates {
		if candidate.Node == nil || candidate.Node.ID == "" {
			continue
		}
		scores[candidate.Node.ID] = candidate.Score
	}
	return scores
}
func applySeedConfidence(result QueryResult, starts, targets map[string]float64) QueryResult {
	for index := range result.Paths {
		path := &result.Paths[index]
		confidence := traverse.PathConfidence(*path)
		if score, ok := starts[firstPathNode(*path)]; ok {
			confidence = minConfidence(confidence, score)
		}
		if score, ok := targets[lastPathNode(*path)]; ok {
			confidence = minConfidence(confidence, score)
		}
		path.Confidence = confidence
	}
	return result
}
func firstPathNode(path Path) string {
	if len(path.Nodes) == 0 {
		return ""
	}
	return path.Nodes[0]
}
func lastPathNode(path Path) string {
	if len(path.Nodes) == 0 {
		return ""
	}
	return path.Nodes[len(path.Nodes)-1]
}
func minConfidence(left, right float64) float64 {
	if right > 0 && right < left {
		return right
	}
	return left
}
