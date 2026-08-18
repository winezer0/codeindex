package graph_store

import (
	"context"
	"sync"
)

// ResolutionGate serializes graph resolution and supports canceled waiters.
// Its zero value is ready for use.
type ResolutionGate struct {
	once  sync.Once
	token chan struct{}
}

// Acquire waits for ownership and returns an idempotent release function.
func (g *ResolutionGate) Acquire(ctx context.Context) (func(), error) {
	if ctx == nil {
		ctx = context.Background()
	}
	g.once.Do(func() {
		g.token = make(chan struct{}, 1)
		g.token <- struct{}{}
	})
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-g.token:
		var once sync.Once
		return func() { once.Do(func() { g.token <- struct{}{} }) }, nil
	}
}
