package queryserv

import (
	"context"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/shortref"
	"github.com/winezer0/codeindex/tools/toolscontract"
)

var _ toolscontract.ReferenceReader = (*Service)(nil)
var _ toolscontract.ResultReferencePublisher = (*Service)(nil)
var _ toolscontract.ResultReferenceLeaser = (*Service)(nil)

// PublishResultRefs publishes selected paths and endpoints from the current query snapshot.
func (s *Service) PublishResultRefs(ctx context.Context, request toolscontract.ResultReferenceRequest) (toolscontract.ResultReferences, error) {
	if request.ArchiveOwner != "" && !request.ArchivePaths {
		return toolscontract.ResultReferences{}, graph_store.ErrArchiveInput
	}
	if request.Snapshot == "" {
		return toolscontract.ResultReferences{}, toolscontract.ErrRevisionMismatch
	}
	if _, err := s.querySnapshotIdentity(ctx, request.Snapshot); err != nil {
		return toolscontract.ResultReferences{}, err
	}
	if request.ArchivePaths {
		return s.publishArchivedPaths(ctx, request)
	}
	if s.resultReferences == nil {
		return toolscontract.ResultReferences{}, toolscontract.ErrCapabilityUnavailable
	}
	return s.resultReferences.PublishResultRefs(ctx, request)
}

// LeaseResultRefs retains a published result batch under the current query snapshot.
// It changes only the dedicated result registry.
func (s *Service) LeaseResultRefs(ctx context.Context, scope toolscontract.ReferenceScope, requests []toolscontract.ReferenceLookup) (toolscontract.ResultReferenceLease, error) {
	registry, ok := s.resultReferences.(toolscontract.ResultReferenceLeaser)
	if !ok {
		return nil, toolscontract.ErrCapabilityUnavailable
	}
	if scope.Snapshot == "" || scope.Namespace == "" || scope.Namespace != s.resultReferences.Namespace() {
		return nil, toolscontract.ErrRevisionMismatch
	}
	if _, err := s.querySnapshotIdentity(ctx, scope.Snapshot); err != nil {
		return nil, err
	}
	return registry.LeaseResultRefs(ctx, scope, requests)
}

// LookupNodeRefs returns published node references in input order.
// An empty expected scope requests the current scope.
func (s *Service) LookupNodeRefs(ctx context.Context, expected toolscontract.ReferenceScope, ids []string) ([]toolscontract.ReferenceBinding, error) {
	if native, handled, err := s.lookupNativeNodeRefs(ctx, expected, ids); handled || err != nil {
		return native, err
	}
	reader, base, snapshot, err := s.nodeReferenceView(ctx)
	if err != nil {
		return nil, err
	}
	scope, ordinals, err := reader.NodeOrdinalsContext(ctx, ids)
	if err != nil {
		return nil, err
	}
	current, err := s.checkedNodeReferenceScope(ctx, scope, base, snapshot)
	if err != nil {
		return nil, err
	}
	if expected != (toolscontract.ReferenceScope{}) {
		if err := expected.Validate(current); err != nil {
			return nil, err
		}
	}
	bindings := make([]toolscontract.ReferenceBinding, len(ids))
	for i, ordinal := range ordinals {
		if ordinal == 0 {
			bindings[i].Err = toolscontract.ErrNodeNotFound
			continue
		}
		value, err := shortref.Encode(shortref.Node, ordinal)
		if err != nil {
			return nil, err
		}
		bindings[i] = toolscontract.ReferenceBinding{
			Reference:   toolscontract.ShortReference{Scope: current, Value: value},
			CanonicalID: ids[i],
		}
	}
	return bindings, nil
}

// ResolveRefs resolves references in the specified namespace without writes.
func (s *Service) ResolveRefs(ctx context.Context, expected toolscontract.ReferenceScope, requests []toolscontract.ReferenceLookup) ([]toolscontract.ReferenceBinding, error) {
	if expected.Namespace != "" && expected.Namespace == expected.Snapshot {
		return s.resolveNativeGraphRefs(ctx, expected, requests)
	}
	if s.resultReferences != nil && expected.Namespace != "" && expected.Namespace == s.resultReferences.Namespace() {
		if expected.Snapshot == "" {
			return nil, toolscontract.ErrRevisionMismatch
		}
		if _, err := s.querySnapshotIdentity(ctx, expected.Snapshot); err != nil {
			return nil, err
		}
		return s.resultReferences.ResolveRefs(ctx, expected, requests)
	}
	reader, base, snapshot, err := s.nodeReferenceView(ctx)
	if err != nil {
		return nil, err
	}
	if expected.Snapshot != snapshot || expected.Namespace == "" {
		return nil, toolscontract.ErrRevisionMismatch
	}
	bindings := make([]toolscontract.ReferenceBinding, len(requests))
	ordinals := make([]int64, 0, len(requests))
	positions := make([]int, 0, len(requests))
	for i, request := range requests {
		bindings[i].Reference = request.Reference
		if request.Kind != shortref.Node {
			bindings[i].Err = toolscontract.ErrCapabilityUnavailable
			continue
		}
		ordinal, err := request.Reference.Ordinal(expected, shortref.Node)
		if err != nil {
			bindings[i].Err = err
			continue
		}
		ordinals = append(ordinals, ordinal)
		positions = append(positions, i)
	}
	scope, ids, err := reader.NodeIDsByOrdinalContext(ctx, ordinals)
	if err != nil {
		return nil, err
	}
	current, err := s.checkedNodeReferenceScope(ctx, scope, base, snapshot)
	if err != nil {
		return nil, err
	}
	if err := expected.Validate(current); err != nil {
		return nil, err
	}
	for i, id := range ids {
		result := &bindings[positions[i]]
		if id == "" {
			result.Err = toolscontract.ErrNodeNotFound
			continue
		}
		result.CanonicalID = id
	}
	return bindings, nil
}

// nodeReferenceView captures the base store and the possibly overlaid query snapshot.
func (s *Service) nodeReferenceView(ctx context.Context) (graph_store.NodeOrdinalReader, string, string, error) {
	reader, ok := s.persistedStore.(graph_store.NodeOrdinalReader)
	if !ok {
		return nil, "", "", toolscontract.ErrCapabilityUnavailable
	}
	base, err := graph_store.CurrentSnapshotIdentity(ctx, s.persistedStore)
	if err != nil {
		return nil, "", "", err
	}
	snapshot, err := s.SnapshotIdentity(ctx)
	return reader, base, snapshot, err
}

// checkedNodeReferenceScope rejects writes racing a non-leased query service.
func (s *Service) checkedNodeReferenceScope(ctx context.Context, stored graph_store.NodeOrdinalScope, base, snapshot string) (toolscontract.ReferenceScope, error) {
	if stored.Snapshot != base || stored.Namespace == "" {
		return toolscontract.ReferenceScope{}, toolscontract.ErrRevisionMismatch
	}
	if _, err := s.querySnapshotIdentity(ctx, snapshot); err != nil {
		return toolscontract.ReferenceScope{}, err
	}
	return toolscontract.ReferenceScope{Namespace: stored.Namespace, Snapshot: snapshot}, nil
}
