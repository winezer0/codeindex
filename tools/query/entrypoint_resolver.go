package query

import (
	"context"

	toolscontract "github.com/winezer0/codeindex/tools/contract"
	"github.com/winezer0/codeindex/tools/entrypoint"
)

func (s *Service) resolveCodeEntrypoints(ctx context.Context, req toolscontract.FindEntrypointsRequest) ([]toolscontract.EntrypointFinding, int, bool, error) {
	resolver := s.entrypointResolver
	if resolver == nil {
		resolver = entrypoint.NewResolver(s.store)
	}
	return resolver.Resolve(ctx, req)
}
