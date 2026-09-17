package queryserv

import (
	"context"

	"github.com/winezer0/codeindex/tools/pathcontext"
	toolscontract "github.com/winezer0/codeindex/tools/toolscontract"
)

// QueryPathContext returns whole-callable source for canonical flow evidence.
func (s *Service) QueryPathContext(ctx context.Context, req toolscontract.PathContextRequest) (toolscontract.PathContextResult, error) {
	service, err := pathcontext.New(s, s, s)
	if err != nil {
		return toolscontract.PathContextResult{}, err
	}
	return service.Query(ctx, req)
}
