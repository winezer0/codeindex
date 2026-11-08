package codegraph

import (
	"context"
	"errors"

	"github.com/winezer0/codeindex/ruleengine/pathmatch"
	"github.com/winezer0/codeindex/tools/toolscontract"
)

// ExecutionSource borrows range, value and flow capabilities from one read lease.
type ExecutionSource interface {
	Source
	pathmatch.Source
	pathmatch.NodeSource
}

// ExecuteRequest combines occurrence preparation and caller-bounded traversal policy.
type ExecuteRequest struct {
	Request
	Options toolscontract.FlowQueryOptions
}

// FlowExecution retains independent occurrence query outcomes and their contextual evidence.
type FlowExecution struct {
	SourceIndex  int                           `json:"source_index"`
	SinkIndex    int                           `json:"sink_index"`
	Pair         *pathmatch.PairResult         `json:"pair,omitempty"`
	Neighborhood *pathmatch.NeighborhoodResult `json:"neighborhood,omitempty"`
	Candidates   pathmatch.Candidates          `json:"candidates"`
}

// Execution retains every input text occurrence even when no graph candidate can be produced.
type Execution struct {
	Prepared   Prepared        `json:"prepared"`
	Flows      []FlowExecution `json:"flows,omitempty"`
	Incomplete bool            `json:"incomplete"`
}

// Execute queries occurrence pairs independently so slot restrictions cannot bleed across text matches.
func Execute(ctx context.Context, source ExecutionSource, request ExecuteRequest) (Execution, error) {
	prepared, err := Prepare(ctx, source, request.Request)
	result := Execution{Prepared: prepared, Incomplete: prepared.Incomplete}
	if err != nil {
		return result, err
	}
	options := request.Options
	if options.ExpectedSnapshotIdentity != "" && options.ExpectedSnapshotIdentity != prepared.SnapshotIdentity {
		result.Incomplete = true
		return result, toolscontract.ErrRevisionMismatch
	}
	options.ExpectedSnapshotIdentity = prepared.SnapshotIdentity
	if len(prepared.Sources) > 0 && len(prepared.Sinks) > 0 {
		for sourceIndex, start := range prepared.Sources {
			for sinkIndex, end := range prepared.Sinks {
				flow, err := executePair(ctx, source, pathmatch.PairRequest{Rule: request.Rule, Sources: []pathmatch.Endpoint{start.Endpoint}, Sinks: []pathmatch.Endpoint{end.Endpoint}, Options: options})
				flow.SourceIndex, flow.SinkIndex = sourceIndex, sinkIndex
				result.Flows = append(result.Flows, flow)
				result.Incomplete = result.Incomplete || flow.Candidates.Incomplete || err != nil
				if err != nil {
					return result, err
				}
			}
		}
		return result, nil
	}
	endpoints, sourceSide := prepared.Sinks, len(prepared.Sources) > 0
	if sourceSide {
		endpoints = prepared.Sources
	}
	for index, endpoint := range endpoints {
		query := pathmatch.NeighborhoodRequest{Rule: request.Rule, Endpoints: []pathmatch.Endpoint{endpoint.Endpoint}, SourceSide: sourceSide, Options: options}
		paths, queryErr := pathmatch.QueryNeighborhood(ctx, source, query)
		candidates, materializeErr := pathmatch.MaterializeNeighborhood(ctx, source, pathmatch.NeighborhoodMaterialization{Request: query, Result: paths})
		flow := FlowExecution{SourceIndex: -1, SinkIndex: index, Neighborhood: &paths, Candidates: candidates}
		if sourceSide {
			flow.SourceIndex, flow.SinkIndex = index, -1
		}
		result.Flows = append(result.Flows, flow)
		err = errors.Join(queryErr, materializeErr)
		result.Incomplete = result.Incomplete || candidates.Incomplete || err != nil
		if err != nil {
			return result, err
		}
	}
	return result, nil
}

// executePair retains partial native results before propagating an execution error.
func executePair(ctx context.Context, source ExecutionSource, request pathmatch.PairRequest) (FlowExecution, error) {
	paths, queryErr := pathmatch.QueryPair(ctx, source, request)
	candidates, materializeErr := pathmatch.MaterializePair(ctx, source, pathmatch.PairMaterialization{Request: request, Result: paths})
	return FlowExecution{Pair: &paths, Candidates: candidates}, errors.Join(queryErr, materializeErr)
}
