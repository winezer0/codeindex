package graph_sqlite

import (
	"context"

	"github.com/winezer0/codeindex/graph/graph_store"
)

func (s *Store) AcquireResolution(ctx context.Context) (func(), error) {
	if ctx == nil {
		return nil, graph_store.ErrNilContext
	}
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-s.resolutionGate:
		return func() { s.resolutionGate <- struct{}{} }, nil
	}
}
