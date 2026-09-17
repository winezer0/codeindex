package queryserv

import (
	"context"

	"github.com/winezer0/codeindex/tools/routequery"
	toolscontract "github.com/winezer0/codeindex/tools/toolscontract"
)

// QueryRouteSinkPaths is the canonical direct route-to-sink query entry point.
func (s *Service) QueryRouteSinkPaths(ctx context.Context, req toolscontract.RouteSinkRequest) (toolscontract.RouteSinkResult, error) {
	service, err := routequery.New(s, s)
	if err != nil {
		return toolscontract.RouteSinkResult{}, err
	}
	return service.Query(ctx, req)
}
