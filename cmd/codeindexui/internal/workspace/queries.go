package workspace

import (
	"context"

	"github.com/winezer0/codeindex/tools/toolscontract"

	graphapp "github.com/winezer0/codeindex/projectindex"
)

type workspaceQueryKey struct{}

// workspaceQueryLease borrows the current owner for one synchronous request.
// The workspace read lock outlives all native read leases over the immutable published index.
type workspaceQueryLease struct {
	state *State
	index *graphapp.PreparedIndex
}

// borrowedIndex returns only a lease belonging to this workspace.
func (state *State) borrowedIndex(ctx context.Context) *graphapp.PreparedIndex {
	lease, _ := ctx.Value(workspaceQueryKey{}).(workspaceQueryLease)
	if lease.state != state {
		return nil
	}
	return lease.index
}

// PinProjectQueries pins one project owner across endpoint resolution and flow execution.
// The returned context must remain inside the scope of the returned release function.
func (state *State) PinProjectQueries(ctx context.Context) (context.Context, func(), error) {
	if err := ctx.Err(); err != nil {
		return nil, nil, err
	}
	if state.borrowedIndex(ctx) != nil {
		return ctx, func() {}, nil
	}
	if state.closing.Load() {
		return nil, nil, ErrWorkspaceClosed
	}
	state.mu.RLock()
	if state.prepared == nil || state.prepared.Queries == nil {
		state.mu.RUnlock()
		return nil, nil, toolscontract.ErrCapabilityUnavailable
	}
	lease := workspaceQueryLease{state: state, index: state.prepared}
	return context.WithValue(ctx, workspaceQueryKey{}, lease), state.mu.RUnlock, nil
}

// WithPreparedIndex borrows an existing owner without recursively acquiring a pinned lease.
// Recursive read locking would deadlock when a project replacement is already waiting.
func (state *State) WithPreparedIndex(ctx context.Context, query func(*graphapp.PreparedIndex) error) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if index := state.borrowedIndex(ctx); index != nil {
		return query(index)
	}
	if state.closing.Load() {
		return ErrWorkspaceClosed
	}
	state.mu.RLock()
	defer state.mu.RUnlock()
	if state.prepared == nil || state.prepared.Queries == nil {
		return toolscontract.ErrCapabilityUnavailable
	}
	return query(state.prepared)
}
