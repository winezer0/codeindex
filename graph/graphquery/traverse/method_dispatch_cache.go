package traverse

import (
	"context"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/internal/snapshotcache"
)

// MethodDispatchCache owns one detached immutable projection, never a reader or transaction.
type MethodDispatchCache struct {
	values    *snapshotcache.Cache[*MethodDispatchProjector]
	namespace string
}

// NewMethodDispatchCache scopes projection reuse to the owning query contract and Session lifetime.
func NewMethodDispatchCache(namespace string) *MethodDispatchCache {
	return &MethodDispatchCache{values: snapshotcache.New[*MethodDispatchProjector](1, 1), namespace: namespace}
}

// load builds with the caller's live reader while retaining only detached relation indexes.
func (cache *MethodDispatchCache) load(ctx context.Context, reader graph_store.ContextQueryReader) (*MethodDispatchProjector, error) {
	identityReader, ok := reader.(graph_store.ContextSnapshotIdentityReader)
	if !ok {
		return newContextMethodDispatchProjector(ctx, reader)
	}
	identity, err := identityReader.SnapshotIdentityContext(ctx)
	if err != nil {
		return nil, err
	}
	projection, _, err := cache.values.Load(ctx, cache.namespace+":"+identity, func() (*MethodDispatchProjector, int64, error) {
		value, err := newContextMethodDispatchProjector(ctx, reader)
		return value, 1, err
	})
	return projection, err
}

// Close releases the retained projection after the Session's active leases have returned.
func (cache *MethodDispatchCache) Close() { cache.values.Close() }

type engineOptions struct{ dispatch *MethodDispatchCache }

// EngineOption supplies shared, explicitly owned resources without retaining another reader lease.
type EngineOption func(*engineOptions)

// WithMethodDispatchCache borrows an owner-scoped immutable projection cache.
func WithMethodDispatchCache(cache *MethodDispatchCache) EngineOption {
	return func(options *engineOptions) { options.dispatch = cache }
}
