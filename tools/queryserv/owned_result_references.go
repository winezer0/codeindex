package queryserv

import (
	"context"
	"sync"
	"time"

	"github.com/winezer0/codeindex/tools/resultrefs"
	"github.com/winezer0/codeindex/tools/toolscontract"
)

// ownedResultReferences creates the process-local registry on the first publication.
type ownedResultReferences struct {
	mu       sync.Mutex
	registry *resultrefs.Registry
}

// PublishResultRefs opens the registry lazily, retrying initialization after an error.
func (r *ownedResultReferences) PublishResultRefs(ctx context.Context, request toolscontract.ResultReferenceRequest) (toolscontract.ResultReferences, error) {
	registry, err := r.open(ctx)
	if err != nil {
		return toolscontract.ResultReferences{}, err
	}
	return registry.PublishResultRefs(ctx, request)
}

// open allocates bounded storage only in sessions that publish results.
func (r *ownedResultReferences) open(ctx context.Context) (*resultrefs.Registry, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.registry == nil {
		registry, err := resultrefs.Open(ctx, ":memory:", resultrefs.Limits{
			Entries: 32768, IdentityBytes: 32 << 20, Retention: 15 * time.Minute,
		})
		if err != nil {
			return nil, err
		}
		r.registry = registry
	}
	return r.registry, nil
}

// Namespace returns an empty namespace before the first publication.
func (r *ownedResultReferences) Namespace() string {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.registry == nil {
		return ""
	}
	return r.registry.Namespace()
}

// ResolveRefs resolves only previously published results and never creates storage.
func (r *ownedResultReferences) ResolveRefs(ctx context.Context, scope toolscontract.ReferenceScope, requests []toolscontract.ReferenceLookup) ([]toolscontract.ReferenceBinding, error) {
	r.mu.Lock()
	registry := r.registry
	r.mu.Unlock()
	if registry == nil {
		return nil, toolscontract.ErrRevisionMismatch
	}
	return registry.ResolveRefs(ctx, scope, requests)
}

// LeaseResultRefs holds existing results without creating a new registry.
func (r *ownedResultReferences) LeaseResultRefs(ctx context.Context, scope toolscontract.ReferenceScope, requests []toolscontract.ReferenceLookup) (toolscontract.ResultReferenceLease, error) {
	r.mu.Lock()
	registry := r.registry
	r.mu.Unlock()
	if registry == nil {
		return nil, toolscontract.ErrRevisionMismatch
	}
	return registry.LeaseResultRefs(ctx, scope, requests)
}

// Close releases the registry after all owning session callbacks finish.
func (r *ownedResultReferences) Close() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.registry == nil {
		return nil
	}
	return r.registry.Close()
}
