package graphmatch

import (
	"context"
	"errors"

	"github.com/winezer0/codeindex/ruleengine/pathmatch"
	"github.com/winezer0/codeindex/tools/toolscontract"
)

// ExecutionSource composes preparation, flow and node reads from one leased service.
type ExecutionSource interface {
	Source
	pathmatch.Source
}

// ExecuteRequest configures NODE selection and the canonical bounded flow query.
type ExecuteRequest struct {
	Request
	Options toolscontract.FlowQueryOptions
}

// Execution preserves query evidence even when preparation or materialization is incomplete.
type Execution struct {
	Prepared     Prepared                      `json:"prepared"`
	Pair         *pathmatch.PairResult         `json:"pair,omitempty"`
	Neighborhood *pathmatch.NeighborhoodResult `json:"neighborhood,omitempty"`
	Candidates   pathmatch.Candidates          `json:"candidates"`
}

// Execute prepares identities, queries flow and materializes candidates on the same borrowed service.
// The caller owns the lease and performs any index publication after this function returns.
func Execute(ctx context.Context, source ExecutionSource, request ExecuteRequest) (Execution, error) {
	prepared, err := Prepare(ctx, source, request.Request)
	result := Execution{Prepared: prepared}
	if err != nil {
		result.Candidates.Incomplete = true
		return result, err
	}
	var preparationError error
	if prepared.Incomplete {
		preparationError = &PreparationError{Result: prepared}
	}
	options := request.Options
	if options.ExpectedSnapshotIdentity != "" && options.ExpectedSnapshotIdentity != prepared.SnapshotIdentity {
		result.Candidates.Incomplete = true
		return result, toolscontract.ErrRevisionMismatch
	}
	options.ExpectedSnapshotIdentity = prepared.SnapshotIdentity
	if len(request.Rule.Sources) > 0 && len(request.Rule.Sinks) > 0 {
		query := pathmatch.PairRequest{Rule: request.Rule, Sources: prepared.Sources, Sinks: prepared.Sinks, Options: options}
		if !hasIdentity(prepared.Sources) || !hasIdentity(prepared.Sinks) {
			result.Candidates.Incomplete = prepared.Incomplete
			return result, preparationError
		}
		paths, queryErr := pathmatch.QueryPair(ctx, source, query)
		result.Pair = &paths
		candidates, materializeErr := pathmatch.MaterializePair(ctx, source, pathmatch.PairMaterialization{Request: query, Result: paths})
		result.Candidates = candidates
		result.Candidates.Incomplete = candidates.Incomplete || prepared.Incomplete || queryErr != nil
		return result, errors.Join(preparationError, queryErr, materializeErr)
	}
	endpoints, sourceSide := prepared.Sinks, len(request.Rule.Sources) > 0
	if sourceSide {
		endpoints = prepared.Sources
	}
	if !hasIdentity(endpoints) {
		result.Candidates.Incomplete = prepared.Incomplete
		return result, preparationError
	}
	query := pathmatch.NeighborhoodRequest{Rule: request.Rule, Endpoints: endpoints, SourceSide: sourceSide, Options: options}
	paths, queryErr := pathmatch.QueryNeighborhood(ctx, source, query)
	result.Neighborhood = &paths
	candidates, materializeErr := pathmatch.MaterializeNeighborhood(ctx, source, pathmatch.NeighborhoodMaterialization{Request: query, Result: paths})
	result.Candidates = candidates
	result.Candidates.Incomplete = candidates.Incomplete || prepared.Incomplete || queryErr != nil
	return result, errors.Join(preparationError, queryErr, materializeErr)
}

// hasIdentity excludes diagnostic-only placeholders from native queries.
func hasIdentity(endpoints []pathmatch.Endpoint) bool {
	for _, endpoint := range endpoints {
		if endpoint.ID != "" {
			return true
		}
	}
	return false
}
