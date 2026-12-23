package queryserv

import (
	"context"

	"github.com/winezer0/codeindex/graph/graphquery"
	"github.com/winezer0/codeindex/tools/flowquery"
	toolscontract "github.com/winezer0/codeindex/tools/toolscontract"
)

// QueryFlowPaths is the canonical profile-driven path-query entry point.
func (s *Service) QueryFlowPaths(ctx context.Context, req toolscontract.FlowPathRequest) (toolscontract.FlowPathResult, error) {
	result, _, err := CachedQuery(ctx, s, toolscontract.QueryFlowPathsName, req, func() (toolscontract.FlowPathResult, error) { return s.queryFlowPaths(ctx, req) })
	return result, err
}

// queryFlowPaths executes a cache miss through the canonical flow service.
func (s *Service) queryFlowPaths(ctx context.Context, req toolscontract.FlowPathRequest) (toolscontract.FlowPathResult, error) {
	if !req.ResultDedup.Valid() {
		return toolscontract.FlowPathResult{}, toolscontract.ErrInvalidCatalogQuery
	}
	service, err := s.flowQueryService()
	if err != nil {
		return toolscontract.FlowPathResult{}, err
	}
	result, err := service.Query(ctx, req)
	if err == nil {
		err = s.selectFlowPaths(ctx, &result.FlowEvidence, req.ResultDedup)
	}
	return result, err
}

// QueryFlowNeighborhood exposes the same flow executor used by pair queries.
func (s *Service) QueryFlowNeighborhood(ctx context.Context, req toolscontract.FlowNeighborhoodRequest) (toolscontract.FlowNeighborhoodResult, error) {
	result, _, err := CachedQuery(ctx, s, toolscontract.QueryFlowNeighborhoodName, req, func() (toolscontract.FlowNeighborhoodResult, error) { return s.queryFlowNeighborhood(ctx, req) })
	return result, err
}

// queryFlowNeighborhood executes a cache miss through the canonical neighborhood service.
func (s *Service) queryFlowNeighborhood(ctx context.Context, req toolscontract.FlowNeighborhoodRequest) (toolscontract.FlowNeighborhoodResult, error) {
	if !req.ResultDedup.Valid() {
		return toolscontract.FlowNeighborhoodResult{}, toolscontract.ErrInvalidCatalogQuery
	}
	service, err := s.flowQueryService()
	if err != nil {
		return toolscontract.FlowNeighborhoodResult{}, err
	}
	result, err := service.QueryFlowNeighborhood(ctx, req)
	if err == nil {
		err = s.selectFlowPaths(ctx, &result.FlowEvidence, req.ResultDedup)
	}
	return result, err
}

func (s *Service) flowQueryService() (*flowquery.Service, error) {
	return flowquery.New(s.store, func(ctx context.Context) (graphquery.TraversalQuery, error) {
		engine, engineErr := s.graphQueryEngine(ctx)
		if engineErr != nil {
			return nil, engineErr
		}
		return engine.Traverse, nil
	})
}
