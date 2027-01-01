package queryserv

import (
	"context"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/tools/toolscontract"
)

var _ toolscontract.ReferenceReader = (*Service)(nil)
var _ toolscontract.ResultReferencePublisher = (*Service)(nil)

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
	return s.nativeResultBindings(ctx, request)
}

// LookupNodeRefs resolves canonical native node identities for the exact query snapshot.
func (s *Service) LookupNodeRefs(ctx context.Context, expected toolscontract.ReferenceScope, ids []string) ([]toolscontract.ReferenceBinding, error) {
	return s.lookupNativeNodeRefs(ctx, expected, ids)
}

// ResolveRefs validates native references without allocating aliases.
func (s *Service) ResolveRefs(ctx context.Context, expected toolscontract.ReferenceScope, requests []toolscontract.ReferenceLookup) ([]toolscontract.ReferenceBinding, error) {
	if expected.Namespace == "" || expected.Namespace != expected.Snapshot {
		return nil, toolscontract.ErrRevisionMismatch
	}
	return s.resolveNativeGraphRefs(ctx, expected, requests)
}
