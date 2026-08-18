package graph_sqlite

import "context"

func (s *Store) AcquireResolution(ctx context.Context) (func(), error) {
	if ctx == nil {
		ctx = context.Background()
	}
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-s.resolutionGate:
		return func() { s.resolutionGate <- struct{}{} }, nil
	}
}
