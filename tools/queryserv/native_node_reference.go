package queryserv

import (
	"context"
	"slices"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/shortref"
	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

// lookupNativeNodeRefs uses the persisted node key and issues it for the exact query snapshot.
// The snapshot itself owns native node references, so no ordinal namespace is required.
func (s *Service) lookupNativeNodeRefs(ctx context.Context, expected toolscontract.ReferenceScope, ids []string) ([]toolscontract.ReferenceBinding, bool, error) {
	nativeScopeRequested := expected.Namespace != "" && expected.Namespace == expected.Snapshot
	if !nativeScopeRequested && !slices.ContainsFunc(ids, func(id string) bool {
		_, err := basetypes.ParseNativeID(id)
		return err == nil
	}) {
		return nil, false, nil
	}
	snapshot, err := s.querySnapshotIdentity(ctx, expected.Snapshot)
	if err != nil {
		return nil, false, err
	}
	scope := toolscontract.ReferenceScope{Namespace: snapshot, Snapshot: snapshot}
	bindings, native, err := s.nativeNodeBindings(ctx, scope, ids)
	if err != nil || !native && !nativeScopeRequested {
		return nil, native, err
	}
	if expected != (toolscontract.ReferenceScope{}) {
		if err := expected.Validate(scope); err != nil {
			return nil, true, err
		}
	}
	return bindings, true, nil
}

// resolveNativeGraphRefs resolves native declarations and virtual endpoints in query snapshot order.
func (s *Service) resolveNativeGraphRefs(ctx context.Context, current toolscontract.ReferenceScope, requests []toolscontract.ReferenceLookup) ([]toolscontract.ReferenceBinding, error) {
	if _, err := s.querySnapshotIdentity(ctx, current.Snapshot); err != nil {
		return nil, err
	}
	bindings := make([]toolscontract.ReferenceBinding, len(requests))
	positions := make([]int, 0, len(requests))
	ids := make([]string, 0, len(requests))
	var endpointPositions []int
	var endpointIDs []string
	for i, request := range requests {
		bindings[i].Reference = request.Reference
		if request.Kind != shortref.Node && request.Kind != shortref.Endpoint {
			bindings[i].Err = toolscontract.ErrCapabilityUnavailable
			continue
		}
		if err := request.Reference.Scope.Validate(current); err != nil {
			bindings[i].Err = err
			continue
		}
		if _, err := basetypes.ParseNativeID(request.Reference.Value); err != nil {
			bindings[i].Err = shortref.ErrInvalid
			continue
		}
		if request.Kind == shortref.Endpoint {
			endpointPositions = append(endpointPositions, i)
			endpointIDs = append(endpointIDs, request.Reference.Value)
		} else {
			positions = append(positions, i)
			ids = append(ids, request.Reference.Value)
		}
	}
	if len(ids) > 0 {
		found, _, err := s.nativeNodeBindings(ctx, current, ids)
		if err != nil {
			return nil, err
		}
		for i, position := range positions {
			bindings[position] = found[i]
		}
	}
	if len(endpointIDs) > 0 {
		incoming, err := graph_store.ReadInEdgesByNodeIDsStrict(ctx, s.store, endpointIDs)
		if err != nil {
			return nil, err
		}
		if _, err := s.querySnapshotIdentity(ctx, current.Snapshot); err != nil {
			return nil, err
		}
		for i, position := range endpointPositions {
			id := endpointIDs[i]
			target, err := graph_store.NativeVirtualTarget(id, incoming[id])
			if err == nil && target.ID == "" {
				err = toolscontract.ErrNodeNotFound
			}
			if err != nil {
				bindings[position].Err = err
				continue
			}
			bindings[position].NativeKind = shortref.Endpoint
			bindings[position].CanonicalID = target.ID
		}
	}
	return bindings, nil
}

func (s *Service) nativeNodeBindings(ctx context.Context, scope toolscontract.ReferenceScope, ids []string) ([]toolscontract.ReferenceBinding, bool, error) {
	nodes, err := graph_store.ReadNodesByIDsWithoutValueFlowDiagnosticsStrict(ctx, s.persistedStore, ids)
	if err != nil {
		return nil, false, err
	}
	if _, err := s.querySnapshotIdentity(ctx, scope.Snapshot); err != nil {
		return nil, false, err
	}
	bindings := make([]toolscontract.ReferenceBinding, len(ids))
	hasNative := false
	for i, id := range ids {
		bindings[i].Reference = toolscontract.ShortReference{Scope: scope, Value: id}
		node := nodes[id]
		if node == nil {
			bindings[i].Err = toolscontract.ErrNodeNotFound
		} else if !graph_store.IsScopedNativeNode(node) {
			bindings[i].Err = toolscontract.ErrRevisionMismatch
		} else {
			hasNative = true
			bindings[i].CanonicalID = id
			bindings[i].NativeKind = shortref.Node
		}
	}
	return bindings, hasNative, nil
}
