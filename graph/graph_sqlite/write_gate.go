package graph_sqlite

import (
	"context"
	"sync"
)

// writeGate is a zero-value mutex with cancellable admission for maintenance and shutdown.
type writeGate struct {
	once  sync.Once
	token chan struct{}
}

// initialize creates the single admission token exactly once.
func (gate *writeGate) initialize() {
	gate.once.Do(func() { gate.token = make(chan struct{}, 1); gate.token <- struct{}{} })
}

// Lock preserves ordinary backend write serialization.
func (gate *writeGate) Lock() { gate.initialize(); <-gate.token }

// Unlock returns the admission token.
func (gate *writeGate) Unlock() { gate.token <- struct{}{} }

// TryLock admits low-priority maintenance without queuing behind a writer.
func (gate *writeGate) TryLock() bool {
	gate.initialize()
	select {
	case <-gate.token:
		return true
	default:
		return false
	}
}

// lockContext admits a foreground request within its caller's deadline.
func (gate *writeGate) lockContext(ctx context.Context) error {
	if err := contextErr(ctx); err != nil {
		return err
	}
	gate.initialize()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-gate.token:
		return nil
	}
}
