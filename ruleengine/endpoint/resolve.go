// Package endpoint resolves rule selectors through public CodeIndex queries.
package endpoint

import (
	"context"
	"errors"

	"github.com/winezer0/codeindex/ruleengine/rule"
	"github.com/winezer0/codeindex/tools/toolscontract"
)

const (
	contextRequired = "rule endpoint: context is required"
	sourceRequired  = "rule endpoint: query source is required"
)

// Source is the existing native query capability needed for endpoint selection.
// Callers borrow a Service inside Session.WithService for a fixed snapshot.
type Source interface {
	ResolveSymbolCandidates(context.Context, toolscontract.ResolveSymbolCandidatesRequest) (toolscontract.ResolveSymbolCandidatesResult, error)
	QueryNodes(context.Context, toolscontract.NodeCatalogRequest) (toolscontract.NodeCatalogResult, error)
	GetNodes(context.Context, toolscontract.NodeBatchRequest) (toolscontract.NodeBatchResult, error)
}

// Request configures one rule selector without treating fuzzy text as identity.
type Request struct {
	Selector string
	Scope    toolscontract.ScopeFilter
	Limit    int
	// PatternLanguages filters a single catalog scan when Scope.Language is empty.
	// Literal identity resolution uses the singular native Scope.Language contract.
	PatternLanguages []string
	Filters          *rule.EndpointFilters
}

// Discover enumerates declared call patterns without requiring one globally unique symbol.
// The result admits exploration roots, not proof of a source, reachability or vulnerability.
func Discover(ctx context.Context, source Source, request Request) (Result, error) {
	if err := validateSource(ctx, source); err != nil {
		return Result{}, err
	}
	selector, err := rule.CompileEndpointDiscoverySelector(request.Selector)
	if err != nil {
		return Result{}, err
	}
	return resolvePattern(ctx, source, selector, request)
}

// validateSource rejects invalid read boundaries before accessing the native catalog.
func validateSource(ctx context.Context, source Source) error {
	if ctx == nil {
		return errors.New(contextRequired)
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if source == nil {
		return errors.New(sourceRequired)
	}
	return nil
}

// Result separates candidates eligible for path validation from diagnostic suggestions.
// Admission never confirms reachability or a vulnerability.
type Result struct {
	Resolution toolscontract.ResolveSymbolCandidatesResult
	Candidates []toolscontract.SymbolCandidate
	Incomplete bool
}

// Resolve uses native language-constrained identity resolution or bounded pattern enumeration.
func Resolve(ctx context.Context, source Source, request Request) (Result, error) {
	if err := validateSource(ctx, source); err != nil {
		return Result{}, err
	}
	selector, pattern, err := rule.CompileEndpointSelector(request.Selector)
	if err != nil {
		return Result{}, err
	}
	if pattern {
		return resolvePattern(ctx, source, selector, request)
	}
	limit := request.Limit
	if limit <= 0 {
		limit = toolscontract.DefaultSymbolCandidateLimit
	}
	resolution, err := source.ResolveSymbolCandidates(ctx, toolscontract.ResolveSymbolCandidatesRequest{
		Query: request.Selector, Scope: request.Scope, Limit: limit,
	})
	result := admitResolution(resolution)
	if err != nil {
		result.Incomplete = true
	}
	return result, err
}

// CanValidate reports whether identity evidence admits a candidate for later path validation.
func CanValidate(candidate toolscontract.SymbolCandidate, candidateCount int, truncated bool) bool {
	if candidate.QualifiedIdentity || candidate.IdentityConstrained {
		return true
	}
	return candidate.ExactMatch && !truncated && candidateCount == 1
}

// admitResolution retains rejected suggestions and explicit incomplete identity evidence.
func admitResolution(resolution toolscontract.ResolveSymbolCandidatesResult) Result {
	result := Result{Resolution: resolution}
	result.Incomplete = resolution.Truncated || resolution.ResolutionState == "" || resolution.ResolutionState == toolscontract.SymbolResolutionStateIncomplete
	for _, candidate := range resolution.Candidates {
		if candidate.Node.ID == "" {
			result.Incomplete = true
			continue
		}
		if CanValidate(candidate, len(resolution.Candidates), resolution.Truncated) {
			result.Candidates = append(result.Candidates, candidate)
		}
	}
	if len(result.Candidates) == 0 && len(resolution.Candidates) > 0 {
		result.Incomplete = true
	}
	return result
}
