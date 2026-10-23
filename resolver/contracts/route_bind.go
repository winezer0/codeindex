package contracts

import (
	"context"
	"strings"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/separser/contractmodel"
	"github.com/winezer0/parser/basetypes"
)

// bindResolvedRouteSymbols materializes authoritative Provides edges for route contracts.
func bindResolvedRouteSymbols(ctx context.Context, g graph_store.ContextGraphWriter, repoPrefix string) error {
	if g == nil {
		return nil
	}
	var edges []*basetypes.Edge
	var nodes map[string]*basetypes.Node
	err := withContractReadSession(ctx, g, func(reader graph_store.ContextReader) error {
		var err error
		edges, err = graph_store.ReadAllEdgesStrict(ctx, reader)
		if err != nil {
			return err
		}
		allNodes, err := graph_store.ReadAllNodesStrict(ctx, reader)
		if err != nil {
			return err
		}
		nodes = make(map[string]*basetypes.Node, len(allNodes))
		for _, node := range allNodes {
			if node != nil {
				nodes[node.ID] = node
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	for _, contractNode := range nodes {
		if !isProviderRouteContract(contractNode) || !nodeInRepo(contractNode, repoPrefix) {
			continue
		}
		// Rails controller/action binding is adjudicated by bindHandlerSymbols.
		if controller, action := railsRouteTarget(contractNode); controller != "" && action != "" {
			continue
		}
		scopedNodes := routeNodesInScope(nodes, contractNode)
		handlers := metadataRouteHandlersFromNodes(scopedNodes, contractNode, repoPrefix)
		handlers = appendUniqueRouteNodes(handlers, providersFromEdges(edges, scopedNodes, contractNode.ID)...)
		if len(handlers) == 1 {
			if err := addHandlerProvideEdge(ctx, g, handlers[0], contractNode); err != nil {
				return err
			}
			contractmodel.BindProvider(contractNode, handlers[0])
			promoteResolvedRouteState(contractNode)
			clearRouteBindingDiagnostics(contractNode)
		} else {
			annotateRouteBindingDiagnostics(contractNode, handlers)
		}
		if err := g.AddNodeContext(ctx, contractNode); err != nil {
			return err
		}
	}
	return nil
}

// promoteResolvedRouteState upgrades a candidate after unique handler binding.
func promoteResolvedRouteState(contractNode *basetypes.Node) {
	if contractNode == nil || contractNode.Meta == nil {
		return
	}
	meta, _ := contractNode.Meta[basetypes.MetaContractMeta].(map[string]any)
	if meta == nil {
		return
	}
	state, _ := meta[basetypes.MetaRouterResolutionState].(string)
	if state == basetypes.RouterResolutionCandidate {
		meta[basetypes.MetaRouterResolutionState] = basetypes.RouterResolutionResolved
	}
}

// annotateRouteBindingDiagnostics records unresolved or ambiguous handler evidence.
func annotateRouteBindingDiagnostics(contractNode *basetypes.Node, handlers []*basetypes.Node) {
	if contractNode.Meta == nil {
		contractNode.Meta = map[string]any{}
	}
	contractNode.Meta[basetypes.MetaSymbolID] = ""
	diagnostic := basetypes.RouterDiagnosticUnresolvedHandler
	if len(handlers) > 1 {
		diagnostic = basetypes.RouterDiagnosticAmbiguousHandler
	}
	contractNode.Meta[basetypes.MetaRouterDiagnostics] = []string{diagnostic}
	ids := make([]string, 0, len(handlers))
	for _, handler := range handlers {
		if handler != nil {
			ids = append(ids, handler.ID)
		}
	}
	contractNode.Meta[basetypes.MetaRouterCandidateIDs] = ids
}

// clearRouteBindingDiagnostics removes stale diagnostics after unique binding.
func clearRouteBindingDiagnostics(contractNode *basetypes.Node) {
	if contractNode == nil || contractNode.Meta == nil {
		return
	}
	delete(contractNode.Meta, basetypes.MetaRouterDiagnostics)
	delete(contractNode.Meta, basetypes.MetaRouterCandidateIDs)
}
func providersFromEdges(edges []*basetypes.Edge, nodes map[string]*basetypes.Node, contractID string) []*basetypes.Node {
	var result []*basetypes.Node
	for _, edge := range edges {
		if edge != nil && edge.Kind == basetypes.EdgeProvides && edge.To == contractID {
			if node := nodes[edge.From]; node != nil {
				result = appendUniqueRouteNodes(result, node)
			}
		}
	}
	return result
}

// metadataRouteHandler resolves a qualified handler recorded by the route extractor.
// It prevents same-name handlers in sibling packages from winning a later fallback.
func metadataRouteHandlersFromNodes(nodes map[string]*basetypes.Node, contractNode *basetypes.Node, repoPrefix string) []*basetypes.Node {
	if contractNode == nil || contractNode.Meta == nil {
		return nil
	}
	meta, ok := contractNode.Meta[basetypes.MetaContractMeta].(map[string]any)
	if !ok {
		return nil
	}
	handlers := routeHandlerNames(meta)
	var result []*basetypes.Node
	for _, handler := range handlers {
		if candidate := resolveRouteHandlerCandidate(nodes, handler, repoPrefix); candidate != nil {
			result = appendUniqueRouteNodes(result, candidate)
		}
	}
	candidateIDs, _ := meta[basetypes.MetaRouterCandidateIDs].([]string)
	for _, candidateID := range candidateIDs {
		if candidate := resolveRouteHandlerCandidate(nodes, candidateID, repoPrefix); candidate != nil {
			result = appendUniqueRouteNodes(result, candidate)
		}
	}
	return result
}

// routeHandlerNames reads route handler metadata from in-memory and JSON-backed nodes.
func routeHandlerNames(meta map[string]any) []string {
	if meta == nil {
		return nil
	}
	switch values := meta[basetypes.MetaRouteHandlers].(type) {
	case []string:
		return append([]string(nil), values...)
	case []any:
		result := make([]string, 0, len(values))
		for _, value := range values {
			if name, ok := value.(string); ok && name != "" {
				result = append(result, name)
			}
		}
		return result
	default:
		return nil
	}
}
func resolveRouteHandlerCandidate(nodes map[string]*basetypes.Node, value, repoPrefix string) *basetypes.Node {
	candidate := strings.TrimSpace(value)
	if candidate == "" {
		return nil
	}
	exact := make([]*basetypes.Node, 0, 1)
	for _, node := range nodes {
		if (node.ID == candidate || routeHandlerNameMatches(node, candidate)) &&
			isCallableRouteNode(node) && nodeInRepo(node, repoPrefix) {
			exact = append(exact, node)
		}
	}
	if len(exact) == 1 {
		return exact[0]
	}
	if len(exact) > 1 {
		return nil
	}
	name := candidate
	if index := strings.LastIndexByte(candidate, '.'); index >= 0 {
		name = candidate[index+1:]
	}
	matches := make([]*basetypes.Node, 0, 1)
	for _, node := range nodes {
		if node == nil || node.Name != name || !nodeInRepo(node, repoPrefix) {
			continue
		}
		if !isCallableRouteNode(node) {
			continue
		}
		if strings.Contains(candidate, ".") && routeHandlerQualifiedName(node) != candidate {
			continue
		}
		matches = append(matches, node)
	}
	if len(matches) == 1 {
		return matches[0]
	}
	return nil
}
func appendUniqueRouteNodes(values []*basetypes.Node, nodes ...*basetypes.Node) []*basetypes.Node {
	seen := make(map[string]struct{}, len(values)+len(nodes))
	for _, node := range values {
		if node != nil {
			seen[node.ID] = struct{}{}
		}
	}
	for _, node := range nodes {
		if node == nil {
			continue
		}
		if _, ok := seen[node.ID]; ok {
			continue
		}
		seen[node.ID] = struct{}{}
		values = append(values, node)
	}
	return values
}
func routeHandlerQualifiedName(node *basetypes.Node) string {
	if node == nil || node.Name == "" {
		return ""
	}
	if node.TypeName != "" {
		return node.TypeName + "." + node.Name
	}
	if node.PkgName != "" {
		return node.PkgName + "." + node.Name
	}
	return node.Name
}

// routeHandlerNamespacedName includes the PHP namespace for imported controllers.
func routeHandlerNamespacedName(node *basetypes.Node) string {
	if node == nil || node.Language != basetypes.LanguagePHP || node.PkgName == "" || node.TypeName == "" || node.Name == "" {
		return ""
	}
	if strings.Contains(node.TypeName, "\\") {
		return node.TypeName + "." + node.Name
	}
	return node.PkgName + "\\" + node.TypeName + "." + node.Name
}

// routeHandlerNameMatches adapts PHP's case-insensitive class and method names at this boundary.
func routeHandlerNameMatches(node *basetypes.Node, candidate string) bool {
	if node == nil {
		return false
	}
	for _, name := range []string{node.QualName, routeHandlerQualifiedName(node), routeHandlerNamespacedName(node)} {
		if name == candidate || node.Language == basetypes.LanguagePHP && strings.EqualFold(name, candidate) {
			return true
		}
	}
	return false
}

// isProviderRouteContract reports whether a node is a provider route contract.
func isProviderRouteContract(node *basetypes.Node) bool {
	if node == nil || node.Kind != basetypes.KindContract || node.Meta == nil {
		return false
	}
	typeName, _ := node.Meta[basetypes.MetaContractType].(string)
	role, _ := node.Meta[basetypes.MetaRole].(string)
	if role != string(basetypes.ContractRoleProvider) {
		return false
	}
	switch typeName {
	case basetypes.ContractHTTP, basetypes.ContractGRPC, basetypes.ContractGraphQL, basetypes.ContractWS, basetypes.ContractThrift:
		return true
	default:
		return false
	}
}

// isCallableRouteNode reports whether a graph node can dispatch a route.
func isCallableRouteNode(node *basetypes.Node) bool {
	if node == nil {
		return false
	}
	switch node.Kind {
	case basetypes.KindFunction, basetypes.KindMethod, basetypes.KindClosure, basetypes.KindType:
		return true
	default:
		return false
	}
}

// nodeInRepo applies the optional repository scope used by contract resolution.
func nodeInRepo(node *basetypes.Node, repoPrefix string) bool {
	return repoPrefix == "" || (node != nil && (node.RepoPrefix == repoPrefix || node.PkgName == repoPrefix))
}

// sameRouteScope requires the complete route identity rather than a repository-only match.
func sameRouteScope(route, target *basetypes.Node) bool {
	return route != nil && target != nil && route.ScopeID == target.ScopeID &&
		route.WorkspaceID == target.WorkspaceID && route.RepoPrefix == target.RepoPrefix && route.ProjectID == target.ProjectID
}

// routeNodesInScope filters both metadata candidates and existing provider endpoints.
func routeNodesInScope(nodes map[string]*basetypes.Node, route *basetypes.Node) map[string]*basetypes.Node {
	result := make(map[string]*basetypes.Node)
	for id, node := range nodes {
		if sameRouteScope(route, node) {
			result[id] = node
		}
	}
	return result
}
