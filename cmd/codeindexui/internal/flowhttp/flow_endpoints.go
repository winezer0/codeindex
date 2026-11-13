package flowhttp

import (
	"net/http"

	"github.com/winezer0/codeindex/ruleengine/valueendpoint"
	codequery "github.com/winezer0/codeindex/tools/queryserv"
	"github.com/winezer0/codeindex/tools/toolscontract"

	"github.com/winezer0/codeindex/cmd/codeindexui/internal/graphview"
	"github.com/winezer0/codeindex/cmd/codeindexui/internal/httpapi"
	"github.com/winezer0/codeindex/cmd/codeindexui/internal/workspace"
)

// flowEndpointNodes projects normalized endpoints into query roots.
func flowEndpointNodes(endpoints []valueendpoint.Endpoint) []*graphview.Node {
	result := make([]*graphview.Node, 0, len(endpoints))
	for _, endpoint := range endpoints {
		result = appendNativeFlowNode(result, endpoint.Node)
	}
	return result
}

// flowSourceQueryNodes preserves the selected root for discovered sources so
// shared source callables cannot lose their handler ownership during PairPath.
func flowSourceQueryNodes(roots []*graphview.Node, endpoints []valueendpoint.Endpoint) []*graphview.Node {
	rootByID := make(map[string]*graphview.Node, len(roots))
	for _, root := range roots {
		if root != nil && root.ID != "" {
			rootByID[root.ID] = root
		}
	}
	result := make([]*graphview.Node, 0, len(endpoints))
	for _, endpoint := range endpoints {
		if endpoint.Origin == valueendpoint.EndpointOriginDiscovered {
			result = appendFlowNode(result, rootByID[endpoint.RootID])
			continue
		}
		result = appendNativeFlowNode(result, endpoint.Node)
	}
	return result
}

// flowSourceQueryReturnIndexes keeps explicit slots only for direct roots.
// Discovered source slots belong to a nested callable and are validated from
// call-site evidence while traversing from the selected owner root.
func flowSourceQueryReturnIndexes(endpoints []valueendpoint.Endpoint) map[string][]int {
	result := make(map[string][]int)
	for _, endpoint := range endpoints {
		if endpoint.Origin == valueendpoint.EndpointOriginDiscovered || endpoint.ID == "" || len(endpoint.ReturnIndexes) == 0 {
			continue
		}
		result[endpoint.ID] = append([]int(nil), endpoint.ReturnIndexes...)
	}
	return result
}

// flowEndpointArgumentIndexes projects sink slots by endpoint ID.
func flowEndpointArgumentIndexes(endpoints []valueendpoint.Endpoint) map[string][]int {
	result := make(map[string][]int)
	for _, endpoint := range endpoints {
		if endpoint.ID == "" || len(endpoint.ArgumentIndexes) == 0 {
			continue
		}
		result[endpoint.ID] = append([]int(nil), endpoint.ArgumentIndexes...)
	}
	return result
}

// appendNativeFlowNode converts native endpoint evidence only at the HTTP display boundary.
func appendNativeFlowNode(nodes []*graphview.Node, node *toolscontract.NodeInfo) []*graphview.Node {
	if node == nil {
		return nodes
	}
	return appendFlowNode(nodes, graphview.PresentNode(*node))
}

type flowSourceDiscovery = valueendpoint.SourceDiscovery

type flowSinkDiscovery = valueendpoint.SinkDiscovery

// flowEndpointRequest contains display roots and bounded native value endpoint options.
type flowEndpointRequest struct {
	roots      []*graphview.Node
	slots      map[string][]int
	sourceSide bool
	depth      int
	maxPaths   int
	confidence flowConfidenceFilter
}

// flowEndpointResult retains the native binding identity alongside HTTP discovery metadata.
type flowEndpointResult struct {
	endpoints []valueendpoint.Endpoint
	sources   []flowSourceDiscovery
	sinks     []flowSinkDiscovery
}

// resolveFlowEndpoints prepares roots and slots through one borrowed native read pass.
func (s *handler) resolveFlowEndpoints(r *http.Request, request flowEndpointRequest) (flowEndpointResult, error) {
	var result flowEndpointResult
	err := s.state.WithConnectionService(r.Context(), func(service *codequery.Service, connection workspace.ProjectView) error {
		ids := make([]string, 0, len(request.roots))
		for _, root := range request.roots {
			if root != nil && root.ID != "" {
				ids = append(ids, root.ID)
			}
		}
		nodes, err := service.GetNodes(r.Context(), toolscontract.NodeBatchRequest{IDs: ids, Scope: httpapi.SymbolScope(r)})
		if err != nil {
			return err
		}
		if len(nodes.MissingIDs) > 0 {
			return toolscontract.ErrNodeNotFound
		}
		roots := make([]*toolscontract.NodeInfo, 0, len(nodes.Nodes))
		for index := range nodes.Nodes {
			roots = append(roots, &nodes.Nodes[index])
		}
		options := valueendpoint.EndpointResolveOptions{AllowDirect: true, AllowDiscovery: true, KeepUnbound: true,
			Discovery: valueendpoint.DiscoveryOptions{Depth: request.depth, MaxPaths: request.maxPaths, Confidence: nativeFlowConfidence(request.confidence)}}
		if request.sourceSide {
			options.ReturnIndexes = request.slots
			result.endpoints, result.sources, err = valueendpoint.ResolveSourceEndpoints(r.Context(), service, roots, anyNativeFlowEndpoint, options)
		} else {
			options.ArgumentIndexes = request.slots
			result.endpoints, result.sinks, err = valueendpoint.ResolveSinkEndpoints(r.Context(), service, roots, anyNativeFlowEndpoint, options)
		}
		return err
	})
	return result, err
}

// anyNativeFlowEndpoint admits identified roots without inventing value slots.
func anyNativeFlowEndpoint(node *toolscontract.NodeInfo) bool { return node != nil && node.ID != "" }

// nativeFlowConfidence adapts the remaining HTTP filter DTO without changing query policy.
func nativeFlowConfidence(filter flowConfidenceFilter) toolscontract.ConfidenceFilter {
	result := toolscontract.ConfidenceFilter{Origins: append([]string(nil), filter.Origins...)}
	for _, state := range filter.States {
		result.States = append(result.States, string(state))
	}
	return result
}
