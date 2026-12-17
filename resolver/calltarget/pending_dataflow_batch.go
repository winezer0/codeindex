package calltarget

import (
	"context"
	"sync"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// PendingDataflowBatchProcessor reuses read-only lookup structures only across
// unresolved batches of one pass with an unchanged graph revision. The caller
// must discard the callback after the pass; successful writes never retain
// the previous context.
func (r *Resolver) PendingDataflowBatchProcessor(ctx context.Context) func([]basetypes.DataflowFact) ([]basetypes.DataflowFact, int, error) {
	var mu sync.Mutex
	var cached *ResolverContext
	var cachedRevision uint64
	return func(facts []basetypes.DataflowFact) ([]basetypes.DataflowFact, int, error) {
		if r == nil || r.graph == nil || len(facts) == 0 {
			return facts, 0, nil
		}
		if ctx == nil {
			return facts, 0, graph_store.ErrNilContext
		}
		mu.Lock()
		defer mu.Unlock()
		if err := ctx.Err(); err != nil {
			cached = nil
			return facts, 0, err
		}
		revision, revErr := r.graph.ProjectionRevisionContext(ctx)
		if revErr != nil || cachedRevision != revision {
			cached = nil
		}
		working := cached
		if working == nil {
			fresh, err := r.buildPendingResolverContext(ctx)
			if err != nil {
				return facts, 0, err
			}
			working = fresh
			after, afterErr := r.graph.ProjectionRevisionContext(ctx)
			if revErr == nil && afterErr == nil && after == revision {
				cached = working
				cachedRevision = revision
			}
		}
		remaining, count, err := r.resolvePendingDataflowFactsInContext(ctx, facts, working)
		if count != 0 || err != nil {
			cached = nil
		}
		return remaining, count, err
	}
}
