package graphmatch

import (
	"context"

	"github.com/winezer0/codeindex/ruleengine/pathmatch"
	"github.com/winezer0/codeindex/ruleengine/rule"
	"github.com/winezer0/codeindex/ruleengine/valueendpoint"
	"github.com/winezer0/codeindex/tools/toolscontract"
)

// normalizeSide delegates slot algorithms and restores every source context for a shared root.
func normalizeSide(ctx context.Context, source Source, request Request, roots []pathmatch.Endpoint, sourceSide bool) ([]pathmatch.Endpoint, error) {
	if request.Rule.GetMode() != rule.ModeTF || len(roots) == 0 {
		return roots, nil
	}
	var nodes []*toolscontract.NodeInfo
	incomplete := false
	for _, root := range roots {
		incomplete = incomplete || root.Incomplete
		if root.Node != nil {
			nodes = append(nodes, root.Node)
		}
	}
	options := valueendpoint.EndpointResolveOptions{AllowDirect: true, AllowDiscovery: true, KeepUnbound: true, Discovery: request.Discovery}
	if options.Discovery.Depth <= 0 {
		options.Discovery.Depth = request.Rule.MaxDepth
	}
	if options.Discovery.MaxPaths <= 0 {
		options.Discovery.MaxPaths = defaultDiscoveryPaths
	}
	matcher := func(node *toolscontract.NodeInfo) bool {
		return node != nil && languageAllowed(node.Language, request.Rule.Languages, request.Scope.Language)
	}
	var resolved []valueendpoint.Endpoint
	var err error
	if sourceSide {
		resolved, _, err = valueendpoint.ResolveSourceEndpoints(ctx, source, nodes, matcher, options)
	} else {
		resolved, _, err = valueendpoint.ResolveSinkEndpoints(ctx, source, nodes, matcher, options)
	}
	if err != nil {
		return roots, err
	}
	filters := request.Rule.SinkFilters
	if sourceSide {
		filters = request.Rule.SourceFilters
	}
	var selected []pathmatch.Endpoint
	for _, candidate := range attachContexts(roots, resolved) {
		if candidate.Node != nil && filters.Allows(string(candidate.Node.Kind), candidate.Node.Package) {
			selected = append(selected, candidate)
		}
	}
	return markIncomplete(selected, incomplete), nil
}

// attachContexts retains every handler/prefix interpretation instead of overwriting shared source roots.
func attachContexts(roots []pathmatch.Endpoint, resolved []valueendpoint.Endpoint) []pathmatch.Endpoint {
	byNode := make(map[string][]pathmatch.Endpoint)
	for _, root := range roots {
		if root.Node != nil {
			byNode[root.Node.ID] = append(byNode[root.Node.ID], root)
		}
	}
	var result []pathmatch.Endpoint
	for _, candidate := range resolved {
		contexts := byNode[candidate.RootID]
		if len(contexts) == 0 {
			contexts = byNode[candidate.ID]
		}
		for _, base := range contexts {
			bound := candidate.Clone()
			baseCopy := base.Clone()
			if candidate.Node != nil && base.Node != nil && candidate.Node.ID == base.Node.ID && base.ID != "" {
				bound.ID = base.ID
			}
			if base.Owner != nil {
				bound.Owner = baseCopy.Owner
			}
			if len(base.Prefix) > 0 {
				bound.Prefix = baseCopy.Prefix
			}
			result = append(result, pathmatch.Endpoint{Endpoint: bound, Incomplete: base.Incomplete})
		}
	}
	return result
}
