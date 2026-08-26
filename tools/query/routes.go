package query

import (
	"context"
	"fmt"
	"path/filepath"
	"sort"
	"strings"

	"github.com/winezer0/codeindex/analysiscontract"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/graph/graphquery"
	toolscontract "github.com/winezer0/codeindex/tools/contract"
	"github.com/winezer0/parser/basetypes"
)

const (
	defaultRouteLimit = 500
	maxRouteLimit     = 5000
	routeGapNoHandler = "authoritative_handler_missing"
)

// QueryRoutes returns deterministic route bindings from one frozen graph revision.
func (s *Service) QueryRoutes(ctx context.Context, req toolscontract.RouteQueryRequest) (toolscontract.RouteQueryResult, error) {
	if s == nil || s.store == nil {
		return toolscontract.RouteQueryResult{}, toolscontract.ErrNilStore
	}
	paths, err := normalizedRoutePaths(req.Paths)
	if err != nil {
		return toolscontract.RouteQueryResult{}, err
	}
	limit, err := routeLimit(req.Limit)
	if err != nil {
		return toolscontract.RouteQueryResult{}, err
	}
	revision, err := graph_store.CurrentAnalysisRevision(ctx, s.store)
	if err != nil {
		return toolscontract.RouteQueryResult{}, wrapBackendError("route_revision", err)
	}
	nodes, err := graph_store.ReadAllNodesStrict(ctx, s.store)
	if err != nil {
		return toolscontract.RouteQueryResult{}, wrapBackendError("route_nodes", err)
	}
	edges, err := s.store.EdgesByKindContext(ctx, basetypes.EdgeProvides)
	if err != nil {
		return toolscontract.RouteQueryResult{}, wrapBackendError("route_edges", err)
	}
	verifiedRevision, err := graph_store.CurrentAnalysisRevision(ctx, s.store)
	if err != nil {
		return toolscontract.RouteQueryResult{}, wrapBackendError("route_revision_verify", err)
	}
	if verifiedRevision.CacheKey() != revision.CacheKey() {
		return toolscontract.RouteQueryResult{}, fmt.Errorf("query routes: graph revision changed during snapshot")
	}
	result := routeQueryResult(revision)
	result.Routes, result.Gaps, result.Truncated = collectRoutes(nodes, edges, req.ScopeFilter, paths, limit)
	if result.Truncated {
		result.TruncationReason = "route_limit_reached"
	}
	result.Capabilities = routeCapabilities(req.Languages, result.Routes)
	return result, nil
}

func routeQueryResult(revision analysiscontract.Revision) toolscontract.RouteQueryResult {
	return toolscontract.RouteQueryResult{
		GraphVersion: revision.CacheKey(), AnalysisContract: analysiscontract.ContractSnapshot(),
		QueryContractVersion: toolscontract.QueryContractVersion,
	}
}

func normalizedRoutePaths(values []string) (map[string]struct{}, error) {
	if len(values) == 0 {
		return nil, fmt.Errorf("query routes: frozen paths are required")
	}
	result := make(map[string]struct{}, len(values))
	for _, value := range values {
		value = filepath.ToSlash(filepath.Clean(strings.TrimSpace(value)))
		if value == "." || filepath.IsAbs(value) || value == ".." || strings.HasPrefix(value, "../") {
			return nil, fmt.Errorf("query routes: path must be repository-relative")
		}
		result[value] = struct{}{}
	}
	return result, nil
}

func routeLimit(value int) (int, error) {
	if value < 0 || value > maxRouteLimit {
		return 0, fmt.Errorf("query routes: limit must be between 1 and %d", maxRouteLimit)
	}
	if value == 0 {
		return defaultRouteLimit, nil
	}
	return value, nil
}

func collectRoutes(
	nodes []*basetypes.Node,
	edges []*basetypes.Edge,
	filter toolscontract.ScopeFilter,
	paths map[string]struct{},
	limit int,
) ([]toolscontract.RouteInfo, []toolscontract.RouteGapInfo, bool) {
	nodeByID := make(map[string]*basetypes.Node, len(nodes))
	bindings := make(map[string][]*basetypes.Edge)
	for _, node := range nodes {
		if node != nil {
			nodeByID[node.ID] = node
		}
	}
	for _, edge := range edges {
		if edge != nil && edge.Kind == basetypes.EdgeProvides {
			bindings[edge.To] = append(bindings[edge.To], edge)
		}
	}
	routeNodes := make([]*basetypes.Node, 0)
	for _, node := range nodes {
		if routeNodeAllowed(node, filter, paths) {
			routeNodes = append(routeNodes, node)
		}
	}
	sortNodes(routeNodes)
	truncated := len(routeNodes) > limit
	if truncated {
		routeNodes = routeNodes[:limit]
	}
	result := make([]toolscontract.RouteInfo, 0, len(routeNodes))
	gaps := make([]toolscontract.RouteGapInfo, 0)
	for _, route := range routeNodes {
		info := toolscontract.RouteInfo{
			Route: nodeInfo(route), Methods: routeMethods(route), Path: routePath(route), Parameters: routeParameters(route),
		}
		for _, edge := range bindings[route.ID] {
			handler := nodeByID[edge.From]
			if handler == nil || !nodeMatchesScopeFilter(handler, filter) {
				continue
			}
			if _, exists := paths[filepath.ToSlash(handler.FilePath)]; !exists {
				continue
			}
			info.Handlers = append(info.Handlers, nodeInfo(handler))
			info.Relations = append(info.Relations, edgeInfo(edge))
		}
		sort.SliceStable(info.Handlers, func(i, j int) bool { return info.Handlers[i].ID < info.Handlers[j].ID })
		sort.SliceStable(info.Relations, func(i, j int) bool { return info.Relations[i].From < info.Relations[j].From })
		if len(info.Handlers) == 0 {
			gaps = append(gaps, toolscontract.RouteGapInfo{RouteID: route.ID, FilePath: route.FilePath, Line: route.StartLine, Reason: routeGapNoHandler})
		}
		result = append(result, info)
	}
	return result, gaps, truncated
}

func routeMethods(route *basetypes.Node) []string {
	method := strings.ToUpper(strings.TrimSpace(routeMetaString(route, basetypes.MetaHTTPMethod)))
	if method == "" {
		contractID := routeMetaString(route, basetypes.MetaContractID)
		parts := strings.SplitN(contractID, "::", 3)
		if len(parts) == 3 && strings.EqualFold(parts[0], "http") {
			method = strings.ToUpper(strings.TrimSpace(parts[1]))
		}
	}
	if method == "" {
		return nil
	}
	return []string{method}
}

func routePath(route *basetypes.Node) string {
	if path := strings.TrimSpace(routeMetaString(route, basetypes.MetaPath)); path != "" {
		return path
	}
	if route == nil {
		return ""
	}
	return strings.TrimSpace(route.Name)
}

func routeParameters(route *basetypes.Node) []string {
	if route == nil || route.Meta == nil {
		return nil
	}
	value := route.Meta[basetypes.MetaPathParams]
	result := make([]string, 0)
	switch typed := value.(type) {
	case []string:
		result = append(result, typed...)
	case []any:
		for _, item := range typed {
			if text, ok := item.(string); ok {
				result = append(result, text)
			}
		}
	}
	return normalizedRouteStrings(result)
}

func routeMetaString(route *basetypes.Node, key string) string {
	if route == nil || route.Meta == nil {
		return ""
	}
	value, _ := route.Meta[key].(string)
	return value
}

func normalizedRouteStrings(values []string) []string {
	seen := make(map[string]struct{}, len(values))
	result := make([]string, 0, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" {
			continue
		}
		if _, exists := seen[value]; exists {
			continue
		}
		seen[value] = struct{}{}
		result = append(result, value)
	}
	sort.Strings(result)
	return result
}

func routeNodeAllowed(node *basetypes.Node, filter toolscontract.ScopeFilter, paths map[string]struct{}) bool {
	if !graphquery.IsRouteNode(node) || !nodeMatchesScopeFilter(node, filter) {
		return false
	}
	_, exists := paths[filepath.ToSlash(node.FilePath)]
	return exists
}

func routeCapabilities(languages []string, routes []toolscontract.RouteInfo) []toolscontract.RouteCapabilityInfo {
	counts := make(map[string]*toolscontract.RouteCapabilityInfo)
	for _, language := range languages {
		language = strings.ToLower(strings.TrimSpace(language))
		if language != "" {
			counts[language] = &toolscontract.RouteCapabilityInfo{Language: language, Status: "unsupported"}
		}
	}
	for _, route := range routes {
		language := strings.ToLower(route.Route.Language)
		current := counts[language]
		if current == nil {
			current = &toolscontract.RouteCapabilityInfo{Language: language}
			counts[language] = current
		}
		current.RouteCount++
		if len(route.Handlers) == 0 {
			current.GapCount++
		}
	}
	result := make([]toolscontract.RouteCapabilityInfo, 0, len(counts))
	for _, current := range counts {
		if current.RouteCount > 0 && current.GapCount == 0 {
			current.Status = "supported"
		} else if current.RouteCount > 0 {
			current.Status = "partial"
		}
		result = append(result, *current)
	}
	sort.SliceStable(result, func(i, j int) bool { return result[i].Language < result[j].Language })
	return result
}
