package queryserv

import (
	"context"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/shortref"
	"github.com/winezer0/codeindex/tools/toolscontract"
)

// nativeResultBindings returns display references for an already selected read result.
// Durable replay is provided by archive publication.
func (s *Service) nativeResultBindings(ctx context.Context, request toolscontract.ResultReferenceRequest) (toolscontract.ResultReferences, error) {
	scope := toolscontract.ReferenceScope{Namespace: request.Snapshot, Snapshot: request.Snapshot}
	result := toolscontract.ResultReferences{Paths: make([]toolscontract.ReferenceBinding, len(request.Paths))}
	seen := make(map[string]toolscontract.GraphPath, len(request.Paths))
	for i, path := range request.Paths {
		if path.Truncated {
			return toolscontract.ResultReferences{}, graph_store.ErrArchiveInput
		}
		id, err := toolscontract.EvidencePathID(path)
		if err != nil {
			return toolscontract.ResultReferences{}, err
		}
		if path.ID != "" && path.ID != id {
			return toolscontract.ResultReferences{}, toolscontract.ErrRevisionMismatch
		}
		if previous, ok := seen[id]; ok {
			same, err := toolscontract.SameEvidencePath(previous, path)
			if err != nil {
				return toolscontract.ResultReferences{}, err
			}
			if !same {
				return toolscontract.ResultReferences{}, graph_store.ErrArchiveCollision
			}
		}
		seen[id] = path
		result.Paths[i] = toolscontract.ReferenceBinding{
			Reference:   toolscontract.ShortReference{Scope: scope, Value: id},
			CanonicalID: id, NativeKind: shortref.Path,
		}
	}
	if len(request.EndpointIDs) > 0 {
		lookups := make([]toolscontract.ReferenceLookup, len(request.EndpointIDs))
		for i, id := range request.EndpointIDs {
			lookups[i] = toolscontract.ReferenceLookup{Reference: toolscontract.ShortReference{Scope: scope, Value: id}, Kind: shortref.Endpoint}
		}
		var err error
		result.Endpoints, err = s.resolveNativeGraphRefs(ctx, scope, lookups)
		if err != nil {
			return toolscontract.ResultReferences{}, err
		}
	}
	if _, err := s.querySnapshotIdentity(ctx, request.Snapshot); err != nil {
		return toolscontract.ResultReferences{}, err
	}
	return result, nil
}
