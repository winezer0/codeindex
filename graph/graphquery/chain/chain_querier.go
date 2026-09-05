package chain

import (
	"context"
	"errors"

	"github.com/winezer0/codeindex/graph/graph_store"
)

var errChainQueryUnavailable = errors.New("chain: query service is unavailable")

// ChainQuerier provides one entry point for hydrated vulnerability-chain queries.
type ChainQuerier interface {
	QueryChains(context.Context, QueryRequest, HydrateOptions) ([]VulnerabilityChain, error)
}

// ChainQueryService combines graph traversal with optional path hydration.
type Service struct {
	traversal TraversalQuery
	hydrator  *PathHydrator
}

// NewService creates a hydrated-chain query service over generic traversal.
func NewService(ctx context.Context, reader graph_store.ContextQueryReader, traversal TraversalQuery, source SourceProvider, options ...HydrateOptions) (*Service, error) {
	if err := contextError(ctx); err != nil {
		return nil, err
	}
	contextReader, err := graph_store.RequireContextQueryReader(reader)
	if err != nil {
		return nil, err
	}
	if traversal == nil {
		return nil, errChainQueryUnavailable
	}
	return &Service{
		traversal: traversal,
		hydrator:  NewPathHydrator(contextReader, source, options...),
	}, nil
}

// QueryChains executes one graph query and hydrates every returned path.
func (s *Service) QueryChains(ctx context.Context, request QueryRequest, options HydrateOptions) ([]VulnerabilityChain, error) {
	if err := contextError(ctx); err != nil {
		return nil, err
	}
	if s == nil || s.traversal == nil || s.hydrator == nil {
		return nil, errChainQueryUnavailable
	}
	result, err := s.traversal.QueryContext(ctx, request)
	if err != nil {
		return nil, err
	}
	return newHydrator(s.hydrator, options).HydrateResult(ctx, RawVulnerabilityResult{QueryResult: result})
}

// newHydrator creates a request-local hydrator so concurrent queries do not share mutable options.
func newHydrator(base *PathHydrator, options HydrateOptions) *PathHydrator {
	copyValue := *base
	copyValue.options = options
	return &copyValue
}
