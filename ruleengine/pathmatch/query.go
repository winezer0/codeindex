// Package pathmatch compiles portable Rule endpoint selections into public flow queries.
package pathmatch

import (
	"context"
	"errors"

	"github.com/winezer0/codeindex/ruleengine/rule"
	"github.com/winezer0/codeindex/ruleengine/valueendpoint"
	"github.com/winezer0/codeindex/tools/toolscontract"
)

const (
	contextRequired = "rule path: context is required"
	sourceRequired  = "rule path: query source is required"
	ruleRequired    = "rule path: rule is required"
	unsupportedMode = "rule path: only call and taint rules support flow queries"
)

// Source borrows the existing public flow operations without owning a graph runtime.
type Source interface {
	QueryFlowPaths(context.Context, toolscontract.FlowPathRequest) (toolscontract.FlowPathResult, error)
	QueryFlowNeighborhood(context.Context, toolscontract.FlowNeighborhoodRequest) (toolscontract.FlowNeighborhoodResult, error)
}

// Endpoint retains source context separately from the native query node identity.
type Endpoint struct {
	valueendpoint.Endpoint
	Incomplete bool
}

// PairRequest contains already prepared endpoints and caller-bounded query options.
type PairRequest struct {
	Rule    *rule.Rule
	Sources []Endpoint
	Sinks   []Endpoint
	Options toolscontract.FlowQueryOptions
}

// PairResult preserves native evidence and endpoint-selection loss independently.
type PairResult struct {
	toolscontract.FlowPathResult
	EndpointsIncomplete bool
}

// NeighborhoodRequest explores one known side without inventing the missing endpoint.
type NeighborhoodRequest struct {
	Rule       *rule.Rule
	Endpoints  []Endpoint
	SourceSide bool
	Options    toolscontract.FlowQueryOptions
}

// NeighborhoodResult preserves native root outcomes and endpoint-selection loss.
type NeighborhoodResult struct {
	toolscontract.FlowNeighborhoodResult
	EndpointsIncomplete bool
}

// QueryPair executes one native multi-endpoint query and retains partial evidence on errors.
func QueryPair(ctx context.Context, source Source, request PairRequest) (PairResult, error) {
	if err := validate(ctx, source); err != nil {
		return PairResult{}, err
	}
	query, err := CompilePair(request)
	result := PairResult{EndpointsIncomplete: incompleteEndpoints(request.Sources) || incompleteEndpoints(request.Sinks)}
	if err != nil || len(query.SourceIDs) == 0 || len(query.TargetIDs) == 0 {
		return result, err
	}
	result.FlowPathResult, err = source.QueryFlowPaths(ctx, query)
	return result, err
}

// QueryNeighborhood executes the existing native one-sided flow capability.
func QueryNeighborhood(ctx context.Context, source Source, request NeighborhoodRequest) (NeighborhoodResult, error) {
	if err := validate(ctx, source); err != nil {
		return NeighborhoodResult{}, err
	}
	query, err := CompileNeighborhood(request)
	result := NeighborhoodResult{EndpointsIncomplete: incompleteEndpoints(request.Endpoints)}
	if err != nil || len(query.RootIDs) == 0 {
		return result, err
	}
	result.FlowNeighborhoodResult, err = source.QueryFlowNeighborhood(ctx, query)
	return result, err
}

// validate rejects absent or canceled execution boundaries before making query calls.
func validate(ctx context.Context, source Source) error {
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

// incompleteEndpoints preserves discovery loss even when it yielded no usable node.
func incompleteEndpoints(endpoints []Endpoint) bool {
	for _, endpoint := range endpoints {
		if endpoint.Incomplete {
			return true
		}
	}
	return false
}
