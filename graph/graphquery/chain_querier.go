package graphquery

import (
	"context"
	"errors"

	"github.com/winezer0/codeindex/graph/graph_store"
)

var errChainQueryUnavailable = errors.New("graphquery: chain query service is unavailable")

// ChainQuerier provides one entry point for hydrated vulnerability-chain queries.
type ChainQuerier interface {
	QueryChains(context.Context, QueryRequest, HydrateOptions) ([]VulnerabilityChain, error)
	QuerySinkOnly(context.Context, []SeedQuery, Policy, HydrateOptions) ([]VulnerabilityChain, error)
}

// ChainQueryService combines graph traversal with optional path hydration.
type ChainQueryService struct {
	engine   *QueryEngine
	hydrator *PathHydrator
}

// NewChainQueryService creates a chain query service over a graph reader.
// Deprecated: use NewContextChainQueryService for production queries.
func NewChainQueryService(reader graph_store.Reader, source SourceProvider, options ...HydrateOptions) *ChainQueryService {
	return &ChainQueryService{
		engine:   NewDefaultQueryEngine(reader),
		hydrator: NewPathHydrator(reader, source, options...),
	}
}

// NewContextChainQueryService creates the production chain service over the
// complete context-aware graph reader contract.
func NewContextChainQueryService(reader any, source SourceProvider, options ...HydrateOptions) (*ChainQueryService, error) {
	contextReader, err := graph_store.RequireContextQueryReader(reader)
	if err != nil {
		return nil, err
	}
	engine, err := NewContextQueryEngineWithContext(context.Background(), contextReader)
	if err != nil {
		return nil, err
	}
	return &ChainQueryService{
		engine:   engine,
		hydrator: NewContextPathHydrator(contextReader, source, options...),
	}, nil
}

// QueryChains executes one graph query and hydrates every returned path.
func (s *ChainQueryService) QueryChains(ctx context.Context, request QueryRequest, options HydrateOptions) ([]VulnerabilityChain, error) {
	if err := contextError(ctx); err != nil {
		return nil, err
	}
	if s == nil || s.engine == nil || s.hydrator == nil {
		return nil, errChainQueryUnavailable
	}
	result := s.engine.Query(ctx, request)
	if err := contextError(ctx); err != nil {
		return nil, err
	}
	return newHydrator(s.hydrator, options).HydrateResult(ctx, result.Raw())
}

// QuerySinkOnly resolves sink seeds and returns caller-to-sink chains.
func (s *ChainQueryService) QuerySinkOnly(ctx context.Context, sinks []SeedQuery, policy Policy, options HydrateOptions) ([]VulnerabilityChain, error) {
	if err := contextError(ctx); err != nil {
		return nil, err
	}
	if s == nil || s.engine == nil || s.hydrator == nil {
		return nil, errChainQueryUnavailable
	}
	result, err := s.engine.QueryReverseSeeds(ctx, sinks, policy)
	if err != nil {
		return nil, err
	}
	return newHydrator(s.hydrator, options).HydrateSeedResult(ctx, result)
}

// newHydrator creates a request-local hydrator so concurrent queries do not share mutable options.
func newHydrator(base *PathHydrator, options HydrateOptions) *PathHydrator {
	copyValue := *base
	copyValue.options = options
	return &copyValue
}
