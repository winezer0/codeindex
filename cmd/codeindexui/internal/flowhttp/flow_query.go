package flowhttp

import (
	"context"
	"errors"
	"net/http"

	"github.com/winezer0/codeindex/cmd/codeindexui/internal/graphview"
	"github.com/winezer0/codeindex/cmd/codeindexui/internal/httpapi"
	codequery "github.com/winezer0/codeindex/tools/queryserv"
	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"

	graphapp "github.com/winezer0/codeindex/projectindex"
)

// attachFlowReferences publishes only the graph objects that survived result limits.
func (s *handler) attachFlowReferences(w http.ResponseWriter, r *http.Request, refs *map[string]toolscontract.ShortReference, roots []*graphview.Node, groups ...[]flowPath) bool {
	ctx := r.Context()
	var paths []*flowPath
	for _, group := range groups {
		for i := range group {
			paths = append(paths, &group[i])
		}
	}
	err := s.state.WithPreparedIndex(ctx, func(index *graphapp.PreparedIndex) error {
		return index.Queries.WithService(ctx, func(service *codequery.Service) error {
			return publishFlowReferences(ctx, service, refs, roots, paths)
		})
	})
	if err != nil {
		status := http.StatusInternalServerError
		if errors.Is(err, toolscontract.ErrRevisionMismatch) {
			status = http.StatusConflict
		}
		httpapi.WriteError(w, status, err)
		return false
	}
	return true
}

func publishFlowReferences(ctx context.Context, service *codequery.Service, refs *map[string]toolscontract.ShortReference, roots []*graphview.Node, paths []*flowPath) error {
	var request toolscontract.ResultReferenceRequest
	var pathIndexes []int
	var ids []string
	seen := make(map[string]bool)
	endpoints := make(map[string]bool)
	addNode := func(id string) {
		if id != "" && !seen[id] {
			seen[id] = true
			ids = append(ids, id)
		}
	}
	for _, node := range roots {
		addNode(node.ID)
	}
	for i, path := range paths {
		for _, node := range path.Nodes {
			addNode(node.ID)
		}
		if path.snapshotIdentity != "" {
			if request.Snapshot == "" {
				request.Snapshot = path.snapshotIdentity
			}
			if request.Snapshot != path.snapshotIdentity {
				return toolscontract.ErrRevisionMismatch
			}
			for _, edge := range path.Edges {
				if edge == nil || !edge.HasUnresolvedTarget() || endpoints[edge.To] {
					continue
				}
				if _, err := basetypes.ParseNativeID(edge.To); err == nil {
					endpoints[edge.To] = true
					request.EndpointIDs = append(request.EndpointIDs, edge.To)
				}
			}
		}
		if len(path.nativePath.NodeIDs) == 0 || path.nativePath.Truncated {
			continue
		}
		if path.snapshotIdentity == "" {
			return toolscontract.ErrRevisionMismatch
		}
		request.Paths = append(request.Paths, path.nativePath)
		pathIndexes = append(pathIndexes, i)
	}
	if len(ids) != 0 {
		nodes, err := service.LookupNodeRefs(ctx, toolscontract.ReferenceScope{}, ids)
		if err != nil {
			return err
		}
		nodeRefs := make(map[string]toolscontract.ShortReference, len(nodes))
		for _, node := range nodes {
			if errors.Is(node.Err, toolscontract.ErrNodeNotFound) {
				continue
			}
			if node.Err != nil {
				return node.Err
			}
			if request.Snapshot != "" && node.Reference.Scope.Snapshot != request.Snapshot {
				return toolscontract.ErrRevisionMismatch
			}
			nodeRefs[node.CanonicalID] = node.Reference
		}
		*refs = nodeRefs
	}
	if len(request.Paths) == 0 && len(request.EndpointIDs) == 0 {
		return nil
	}
	bindings, err := service.PublishResultRefs(ctx, request)
	if err != nil {
		return err
	}
	for i, binding := range bindings.Paths {
		if binding.Err != nil {
			return binding.Err
		}
		paths[pathIndexes[i]].PathRef = &binding.Reference
	}
	for _, binding := range bindings.Endpoints {
		if binding.Err != nil {
			return binding.Err
		}
		if *refs == nil {
			*refs = make(map[string]toolscontract.ShortReference)
		}
		(*refs)[binding.CanonicalID] = binding.Reference
	}
	return nil
}

// nativeFlowReader exposes only public flow methods inside one borrowed read lease.
type nativeFlowReader interface {
	QueryFlowPaths(context.Context, toolscontract.FlowPathRequest) (toolscontract.FlowPathResult, error)
	QueryFlowNeighborhood(context.Context, toolscontract.FlowNeighborhoodRequest) (toolscontract.FlowNeighborhoodResult, error)
}

type nativeFlowResources struct {
	fullValueFlowStatus string
	read                func(context.Context, func(nativeFlowReader) error) error
}

// withNativeFlow pins the prepared index while each query borrows its read-only service.
func withNativeFlow(ctx context.Context, state Workspace, fn func(nativeFlowResources) error) error {
	return state.WithPreparedIndex(ctx, func(index *graphapp.PreparedIndex) error {
		owner := index.Queries
		return fn(nativeFlowResources{fullValueFlowStatus: index.FullValueFlowStatus, read: func(ctx context.Context, fn func(nativeFlowReader) error) error {
			return owner.WithService(ctx, func(service *codequery.Service) error { return fn(service) })
		}})
	})
}

func queryFlowPair(ctx context.Context, state Workspace, request toolscontract.FlowPathRequest) (pairFlowView, error) {
	var native toolscontract.FlowPathResult
	var status string
	err := withNativeFlow(ctx, state, func(resources nativeFlowResources) error {
		status = resources.fullValueFlowStatus
		return resources.read(ctx, func(source nativeFlowReader) error {
			var err error
			native, err = source.QueryFlowPaths(ctx, request)
			return err
		})
	})
	result := presentNativePairFlow(native)
	result.Evidence.FullValueFlowStatus = status
	return result, err
}

func queryFlowNeighborhood(ctx context.Context, state Workspace, request toolscontract.FlowNeighborhoodRequest) (neighborhoodFlowView, error) {
	var native toolscontract.FlowNeighborhoodResult
	var status string
	err := withNativeFlow(ctx, state, func(resources nativeFlowResources) error {
		status = resources.fullValueFlowStatus
		return resources.read(ctx, func(source nativeFlowReader) error {
			var err error
			native, err = source.QueryFlowNeighborhood(ctx, request)
			return err
		})
	})
	result := presentNativeNeighborhoodFlow(native)
	result.Evidence.FullValueFlowStatus = status
	return result, err
}
