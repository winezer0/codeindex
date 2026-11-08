package valueendpoint

import (
	"context"
	"errors"

	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

const (
	// EndpointOriginDirect identifies a root that already has a valid slot.
	EndpointOriginDirect = "direct"
	// EndpointOriginDiscovered identifies an endpoint found below a root.
	EndpointOriginDiscovered = "discovered"
)

// EndpointResolveOptions controls bounded TF endpoint normalization.
type EndpointResolveOptions struct {
	Discovery       DiscoveryOptions
	AllowDirect     bool
	AllowDiscovery  bool
	KeepUnbound     bool
	ReturnIndexes   map[string][]int
	ArgumentIndexes map[string][]int
}

type normalizationRequest struct {
	roots      []*toolscontract.NodeInfo
	matcher    NodeMatcher
	options    EndpointResolveOptions
	sourceSide bool
}

// ResolveSourceEndpoints normalizes source roots without inventing return slots.
func ResolveSourceEndpoints(ctx context.Context, source Source, roots []*toolscontract.NodeInfo, matcher NodeMatcher, options EndpointResolveOptions) ([]Endpoint, []SourceDiscovery, error) {
	endpoints, values, err := normalizeEndpoints(ctx, source, normalizationRequest{roots: roots, matcher: matcher, options: options, sourceSide: true})
	discoveries := make([]SourceDiscovery, 0, len(values))
	for _, value := range values {
		discoveries = append(discoveries, SourceDiscovery{RootID: value.rootID, SourceID: value.node.ID, ReturnIndexes: sortedIndexes(value.indexes)})
	}
	return endpoints, discoveries, err
}

// ResolveSinkEndpoints normalizes sink roots without inventing argument slots.
func ResolveSinkEndpoints(ctx context.Context, source Source, roots []*toolscontract.NodeInfo, matcher NodeMatcher, options EndpointResolveOptions) ([]Endpoint, []SinkDiscovery, error) {
	endpoints, values, err := normalizeEndpoints(ctx, source, normalizationRequest{roots: roots, matcher: matcher, options: options})
	discoveries := make([]SinkDiscovery, 0, len(values))
	for _, value := range values {
		discoveries = append(discoveries, SinkDiscovery{RootID: value.rootID, SinkID: value.node.ID, ArgumentIndexes: sortedIndexes(value.indexes)})
	}
	return endpoints, discoveries, err
}

// concreteValueEndpoint distinguishes stored values from callable slot discovery roots.
func concreteValueEndpoint(node *toolscontract.NodeInfo) bool {
	switch node.Kind {
	case basetypes.KindParam, basetypes.KindLocal, basetypes.KindVariable:
		return true
	default:
		return false
	}
}

// normalizeEndpoints owns the shared direct, discovered and optional-unbound endpoint policy.
func normalizeEndpoints(ctx context.Context, source Source, request normalizationRequest) ([]Endpoint, []valueDiscoveryCandidate, error) {
	if source == nil || len(request.roots) == 0 {
		return nil, nil, nil
	}
	options := request.options
	var result []Endpoint
	var unresolved, unbound []*toolscontract.NodeInfo
	seen := make(map[string]struct{}, len(request.roots))
	for _, root := range request.roots {
		if root == nil || root.ID == "" {
			continue
		}
		if _, exists := seen[root.ID]; exists {
			continue
		}
		seen[root.ID] = struct{}{}
		if options.AllowDirect && concreteValueEndpoint(root) {
			result = append(result, normalizedEndpoint(root.ID, root, nil, EndpointOriginDirect, request.sourceSide))
			continue
		}
		indexes, err := directIndexes(ctx, source, root.ID, request)
		if err != nil {
			return nil, nil, err
		}
		if len(indexes) > 0 {
			result = append(result, normalizedEndpoint(root.ID, root, indexes, EndpointOriginDirect, request.sourceSide))
			continue
		}
		unresolved = append(unresolved, root)
		if options.AllowDirect && options.KeepUnbound {
			unbound = append(unbound, root)
		}
	}
	if !options.AllowDiscovery || len(unresolved) == 0 || request.matcher == nil {
		return appendUnbound(result, unbound, nil, request.sourceSide), nil, nil
	}
	values, err := discoverValueCandidates(ctx, source, unresolved, request.matcher, valueDiscoveryRequest{options: options.Discovery, spec: endpointDiscoverySpec(request.sourceSide)})
	if err != nil {
		if errors.Is(err, toolscontract.ErrCapabilityUnavailable) && options.KeepUnbound {
			return appendUnbound(result, unbound, nil, request.sourceSide), nil, nil
		}
		return nil, nil, err
	}
	discovered := make(map[string]struct{}, len(values))
	for _, value := range values {
		discovered[value.rootID] = struct{}{}
		result = append(result, normalizedEndpoint(value.rootID, value.node, sortedIndexes(value.indexes), EndpointOriginDiscovered, request.sourceSide))
	}
	if options.KeepUnbound {
		result = appendUnbound(result, unbound, discovered, request.sourceSide)
	}
	return result, values, nil
}

// directIndexes uses configured slots first and suppresses only an explicitly optional missing capability.
func directIndexes(ctx context.Context, source Source, id string, request normalizationRequest) ([]int, error) {
	indexes := request.options.ArgumentIndexes[id]
	if request.sourceSide {
		indexes = request.options.ReturnIndexes[id]
	}
	if len(indexes) > 0 || !request.options.AllowDirect {
		return append([]int(nil), indexes...), nil
	}
	var err error
	if request.sourceSide {
		indexes, err = DiscoverReturnIndexes(ctx, source, id)
	} else {
		indexes, err = DiscoverArgumentIndexes(ctx, source, id)
	}
	if errors.Is(err, toolscontract.ErrCapabilityUnavailable) {
		err = nil
	}
	return indexes, err
}

// normalizedEndpoint keeps role-specific slots detached from configured or discovered input.
func normalizedEndpoint(rootID string, node *toolscontract.NodeInfo, indexes []int, origin string, sourceSide bool) Endpoint {
	result := Endpoint{RootID: rootID, ID: node.ID, Node: node, Owner: node, Origin: origin}
	if sourceSide {
		result.ReturnIndexes = append([]int(nil), indexes...)
	} else {
		result.ArgumentIndexes = append([]int(nil), indexes...)
	}
	return result
}

// appendUnbound keeps only roots that did not produce a bound discovered endpoint.
func appendUnbound(result []Endpoint, roots []*toolscontract.NodeInfo, discovered map[string]struct{}, sourceSide bool) []Endpoint {
	for _, root := range roots {
		if _, exists := discovered[root.ID]; !exists {
			result = append(result, normalizedEndpoint(root.ID, root, nil, EndpointOriginDirect, sourceSide))
		}
	}
	return result
}
