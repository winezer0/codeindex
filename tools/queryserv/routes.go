package queryserv

import (
	"context"
	"fmt"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"github.com/winezer0/codeindex/analysiscontract"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/graph/graphquery/traverse"
	toolscontract "github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/graphrelations"
)

const (
	defaultRouteLimit       = 500
	maxRouteLimit           = 5000
	routeGapNoHandler       = "authoritative_handler_missing"
	routeReferenceOperation = "route_references"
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
	nodes, err := graph_store.ReadAllNodesWithoutValueFlowDiagnosticsStrict(ctx, s.store)
	if err != nil {
		return toolscontract.RouteQueryResult{}, wrapBackendError("route_nodes", err)
	}
	edgeSeq, err := graph_store.ReadEdgesByKindStrict(ctx, s.store, basetypes.EdgeProvides)
	if err != nil {
		return toolscontract.RouteQueryResult{}, wrapBackendError("route_edges", err)
	}
	edges := slices.Collect(edgeSeq)
	result := routeQueryResult(revision)
	result.Routes, result.Gaps, result.Conflicts, result.Diagnostics, result.Truncated = collectRoutes(nodes, edges, req.ScopeFilter, paths, limit)
	if err := s.bindRouteReferences(ctx, nodes, paths, result.Routes); err != nil {
		return toolscontract.RouteQueryResult{}, wrapBackendError(routeReferenceOperation, err)
	}
	verifiedRevision, err := graph_store.CurrentAnalysisRevision(ctx, s.store)
	if err != nil {
		return toolscontract.RouteQueryResult{}, wrapBackendError("route_revision_verify", err)
	}
	if verifiedRevision.CacheKey() != revision.CacheKey() {
		return toolscontract.RouteQueryResult{}, fmt.Errorf("query routes: graph revision changed during snapshot")
	}
	if result.Truncated {
		result.TruncationReason = "route_limit_reached"
		result.Diagnostics = append(result.Diagnostics, toolscontract.RouteDiagnosticInfo{Code: "route_limit_reached", Message: "route result truncated at the requested limit"})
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
) ([]toolscontract.RouteInfo, []toolscontract.RouteGapInfo, []toolscontract.RouteConflictInfo, []toolscontract.RouteDiagnosticInfo, bool) {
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
	routeNodes = canonicalRouteNodes(routeNodes, bindings)
	sortNodes(routeNodes)
	truncated := len(routeNodes) > limit
	if truncated {
		routeNodes = routeNodes[:limit]
	}
	result := make([]toolscontract.RouteInfo, 0, len(routeNodes))
	gaps := make([]toolscontract.RouteGapInfo, 0)
	conflicts := make([]toolscontract.RouteConflictInfo, 0)
	diagnostics := make([]toolscontract.RouteDiagnosticInfo, 0)
	for _, route := range routeNodes {
		info := toolscontract.RouteInfo{
			Route: nodeInfo(route), Methods: routeMethods(route), Path: routePath(route), Parameters: routeParameters(route),
		}
		info.ParameterBindings = routeParameterBindings(route)
		info.Middleware = routeMiddlewareNodes(route, nodes, paths, filter)
		info.Participants, info.ParticipantState = routeParticipants(route)
		info.ParticipantAlternatives = routeParticipantAlternatives(route)
		if info.ParticipantState == basetypes.RouteParticipantStateConflict {
			diagnostics = append(diagnostics, toolscontract.RouteDiagnosticInfo{RouteID: route.ID, Code: basetypes.RouteParticipantDiagnosticConflict})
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
		routeConflicts, routeDiagnostics := routeIssues(route, nodeByID)
		conflicts = append(conflicts, routeConflicts...)
		diagnostics = append(diagnostics, routeDiagnostics...)
		result = append(result, info)
	}
	return result, gaps, conflicts, diagnostics, truncated
}

// canonicalRouteNodes removes duplicate legacy and contract route projections
// while preserving distinct HTTP methods registered for the same path.
func canonicalRouteNodes(nodes []*basetypes.Node, bindings map[string][]*basetypes.Edge) []*basetypes.Node {
	groups := make(map[string][]*basetypes.Node)
	for _, node := range nodes {
		key := graphrelations.RouteSiteKey(node)
		groups[key] = append(groups[key], node)
	}
	result := make([]*basetypes.Node, 0, len(nodes))
	for _, group := range groups {
		result = append(result, canonicalRouteGroup(group, bindings)...)
	}
	return result
}

// canonicalRouteGroup retains one strongest projection per known method set.
func canonicalRouteGroup(nodes []*basetypes.Node, bindings map[string][]*basetypes.Edge) []*basetypes.Node {
	known := make(map[string]*basetypes.Node)
	var unknown *basetypes.Node
	for _, node := range nodes {
		methods := strings.Join(routeMethods(node), ",")
		if methods == "" {
			unknown = strongerRouteNode(unknown, node, bindings)
			continue
		}
		known[methods] = strongerRouteNode(known[methods], node, bindings)
	}
	result := make([]*basetypes.Node, 0, len(known)+1)
	for _, node := range known {
		result = append(result, node)
	}
	if unknown != nil {
		result = append(result, unknown)
	}
	return result
}

// strongerRouteNode selects the projection carrying the strongest authoritative binding.
func strongerRouteNode(current, candidate *basetypes.Node, bindings map[string][]*basetypes.Edge) *basetypes.Node {
	if current == nil || routeNodeScore(candidate, bindings) > routeNodeScore(current, bindings) {
		return candidate
	}
	if routeNodeScore(candidate, bindings) == routeNodeScore(current, bindings) && candidate.ID < current.ID {
		return candidate
	}
	return current
}

// routeNodeScore ranks persisted route facts without inventing new evidence.
func routeNodeScore(node *basetypes.Node, bindings map[string][]*basetypes.Edge) int {
	if node == nil {
		return -1
	}
	score := len(bindings[node.ID]) * 100
	if node.StartLine > 0 {
		score += 10
	}
	if routeMetaString(node, basetypes.MetaContractID) != "" {
		score += 5
	}
	if routeMetaString(node, basetypes.MetaHTTPMethod) != "" {
		score++
	}
	return score
}

// routeParticipants projects registration evidence without inferring execution order.
func routeParticipants(route *basetypes.Node) ([]basetypes.RouteParticipant, string) {
	if route == nil || route.Meta == nil {
		return nil, basetypes.RouteParticipantStateUnknown
	}
	state, _ := routeMetaValue(route, basetypes.MetaRouteParticipantState).(string)
	if state == basetypes.RouteParticipantStateConflict {
		return nil, basetypes.RouteParticipantStateConflict
	}
	value := routeMetaValue(route, basetypes.MetaRouteParticipants)
	if value == nil {
		return nil, basetypes.RouteParticipantStateUnknown
	}
	participants, valid := basetypes.DecodeRouteParticipants(value)
	if !valid {
		return nil, basetypes.RouteParticipantStateUnknown
	}
	return participants, basetypes.RouteParticipantStatePartial
}

// routeParticipantAlternatives exposes incompatible observations without ordering them together.
func routeParticipantAlternatives(route *basetypes.Node) [][]basetypes.RouteParticipant {
	if route == nil {
		return nil
	}
	return basetypes.DecodeRouteParticipantAlternatives(routeMetaValue(route, basetypes.MetaRouteParticipantAlternatives))
}

func routeParameterBindings(route *basetypes.Node) []toolscontract.RouteParameterInfo {
	parameters := routeParameters(route)
	result := make([]toolscontract.RouteParameterInfo, 0, len(parameters))
	for _, parameter := range parameters {
		result = append(result, toolscontract.RouteParameterInfo{Name: parameter, Location: "path", Anchor: nodeInfo(route)})
	}
	return result
}
func routeMiddlewareNodes(route *basetypes.Node, nodes []*basetypes.Node, paths map[string]struct{}, filter toolscontract.ScopeFilter) []toolscontract.NodeInfo {
	if filter.ScopeID == "" {
		filter.ScopeID = route.ScopeID
	}
	if filter.Language == "" {
		filter.Language = route.Language
	}
	if filter.WorkspaceID == "" {
		filter.WorkspaceID = route.WorkspaceID
	}
	if filter.ProjectID == "" {
		filter.ProjectID = route.ProjectID
	}
	if filter.RepoPrefix == "" {
		filter.RepoPrefix = route.RepoPrefix
	}
	values := routeMiddlewareCandidateNames(route)
	result := make([]toolscontract.NodeInfo, 0, len(values))
	seen := make(map[string]struct{})
	for _, value := range values {
		for _, node := range nodes {
			if !nodeMatchesScopeFilter(node, filter) || node.ID != value && node.Name != value && node.QualName != value {
				continue
			}
			if _, allowed := paths[filepath.ToSlash(node.FilePath)]; allowed {
				if _, exists := seen[node.ID]; exists {
					continue
				}
				seen[node.ID] = struct{}{}
				result = append(result, nodeInfo(node))
			}
		}
	}
	sort.SliceStable(result, func(i, j int) bool { return result[i].ID < result[j].ID })
	return result
}

// routeMiddlewareCandidateNames exposes named local hooks as context candidates, including conflicts.
func routeMiddlewareCandidateNames(route *basetypes.Node) []string {
	values := routeMetaStrings(route, basetypes.MetaRouteMiddlewares)
	sequences := routeParticipantAlternatives(route)
	participants, _ := routeParticipants(route)
	sequences = append(sequences, participants)
	for _, sequence := range sequences {
		for _, participant := range sequence {
			if participant.Role == basetypes.RouteParticipantRoleMiddleware && participant.Kind != basetypes.RouteParticipantUnknown {
				values = append(values, participant.Expression)
			}
		}
	}
	return normalizedRouteStrings(values)
}
func routeIssues(route *basetypes.Node, nodes map[string]*basetypes.Node) ([]toolscontract.RouteConflictInfo, []toolscontract.RouteDiagnosticInfo) {
	codes := routeMetaStrings(route, basetypes.MetaRouterDiagnostics)
	candidateIDs := routeMetaStrings(route, basetypes.MetaRouterCandidateIDs)
	candidates := make([]toolscontract.NodeInfo, 0, len(candidateIDs))
	for _, id := range candidateIDs {
		if node := nodes[id]; node != nil {
			candidates = append(candidates, nodeInfo(node))
		}
	}
	diagnostics := make([]toolscontract.RouteDiagnosticInfo, 0, len(codes))
	conflicts := make([]toolscontract.RouteConflictInfo, 0, len(codes))
	for _, code := range codes {
		diagnostics = append(diagnostics, toolscontract.RouteDiagnosticInfo{RouteID: route.ID, Code: code})
		if len(candidates) > 1 {
			conflicts = append(conflicts, toolscontract.RouteConflictInfo{RouteID: route.ID, Reason: code, Candidates: candidates})
		}
	}
	return conflicts, diagnostics
}
func routeMethods(route *basetypes.Node) []string {
	method := graphrelations.RouteMethod(route)
	if method == "" {
		return nil
	}
	return []string{method}
}
func routePath(route *basetypes.Node) string { return graphrelations.RoutePath(route) }

func routeParameters(route *basetypes.Node) []string {
	if route == nil || route.Meta == nil {
		return nil
	}
	value := routeMetaValue(route, basetypes.MetaPathParams)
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
	value, _ := routeMetaValue(route, key).(string)
	return value
}
func routeMetaStrings(route *basetypes.Node, key string) []string {
	if route == nil || route.Meta == nil {
		return nil
	}
	var result []string
	switch typed := routeMetaValue(route, key).(type) {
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

// routeMetaValue reads parser facts from events and synthesized contract projections identically.
func routeMetaValue(route *basetypes.Node, key string) any {
	if route == nil {
		return nil
	}
	if nested, ok := route.Meta[basetypes.MetaContractMeta].(map[string]any); ok {
		if value, exists := nested[key]; exists {
			return value
		}
	}
	return route.Meta[key]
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
	if !traverse.IsRouteNode(node) || !nodeMatchesScopeFilter(node, filter) {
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
