package queryserv

import (
	"context"

	"github.com/winezer0/codeindex/graph/graphquery"
	"github.com/winezer0/codeindex/tools/flowquery"
	toolscontract "github.com/winezer0/codeindex/tools/toolscontract"
)

// QueryFlowPaths is the canonical profile-driven path-query entry point.
func (s *Service) QueryFlowPaths(ctx context.Context, req toolscontract.FlowPathRequest) (toolscontract.FlowPathResult, error) {
	service, err := s.flowQueryService()
	if err != nil {
		return toolscontract.FlowPathResult{}, err
	}
	return service.Query(ctx, req)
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
