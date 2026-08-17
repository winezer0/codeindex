package contracts

import (
	"context"
	"strings"

	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/memstore"
)

// bindResolvedRouteSymbols materializes Provides edges after RouteDispatches targets resolve.
func bindResolvedRouteSymbols(g memstore.ContextStore, repoPrefix string) {
	if g == nil {
		return
	}
	for _, edge := range memstore.ReadAllEdges(context.Background(), g) {
		if edge == nil || edge.Kind != basetypes.EdgeRouteDispatches {
			continue
		}
		contractNode := memstore.ReadNode(context.Background(), g, edge.From)
		if target := metadataRouteHandler(g, contractNode, repoPrefix); target != nil && target.ID != edge.To {
			oldTo := edge.To
			edge.To = target.ID
			edge.Confidence = contractConfidence(contractNode)
			edge.Origin = basetypes.OriginASTResolved
			g.ReindexEdge(edge, oldTo)
		}
		if !isResolvedRouteDispatch(edge) {
			continue
		}
		handlerNode := memstore.ReadNode(context.Background(), g, edge.To)
		if !isProviderRouteContract(contractNode) || !isCallableRouteNode(handlerNode) {
			continue
		}
		if !nodeInRepo(contractNode, repoPrefix) || !nodeInRepo(handlerNode, repoPrefix) {
			continue
		}
		setContractSymbol(contractNode, handlerNode.ID)
		addHandlerProvideEdge(g, handlerNode, contractNode)
	}
}

// metadataRouteHandler resolves a qualified handler recorded by the route extractor.
// It prevents same-name handlers in sibling packages from winning a later fallback.
func metadataRouteHandler(g memstore.ContextStore, contractNode *basetypes.Node, repoPrefix string) *basetypes.Node {
	if g == nil || contractNode == nil || contractNode.Meta == nil {
		return nil
	}
	meta, ok := contractNode.Meta[basetypes.MetaContractMeta].(map[string]any)
	if !ok {
		return nil
	}
	handlers, _ := meta[basetypes.MetaRouteHandlers].([]string)
	if len(handlers) != 1 {
		return nil
	}
	candidate := strings.TrimSpace(handlers[0])
	if candidate == "" {
		return nil
	}
	if node := memstore.ReadNodeByQualName(context.Background(), g, candidate); isCallableRouteNode(node) && nodeInRepo(node, repoPrefix) {
		return node
	}
	name := candidate
	if index := strings.LastIndexByte(candidate, '.'); index >= 0 {
		name = candidate[index+1:]
	}
	matches := make([]*basetypes.Node, 0, 1)
	for _, node := range memstore.ReadNodesByNameInRepo(context.Background(), g, name, repoPrefix) {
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

// isResolvedRouteDispatch identifies route dispatch edges with concrete targets.
func isResolvedRouteDispatch(edge *basetypes.Edge) bool {
	return edge != nil && edge.Kind == basetypes.EdgeRouteDispatches && !basetypes.IsUnresolvedTarget(edge.To)
}

// isProviderRouteContract reports whether a node is a provider route contract.
func isProviderRouteContract(node *basetypes.Node) bool {
	if node == nil || node.Kind != basetypes.KindContract || node.Meta == nil {
		return false
	}
	typeName, _ := node.Meta[basetypes.MetaType].(string)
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
	case basetypes.KindFunction, basetypes.KindMethod, basetypes.KindClosure, basetypes.KindType, basetypes.KindGRPC:
		return true
	default:
		return false
	}
}

// nodeInRepo applies the optional repository scope used by contract resolution.
func nodeInRepo(node *basetypes.Node, repoPrefix string) bool {
	return repoPrefix == "" || (node != nil && (node.RepoPrefix == repoPrefix || node.PkgName == repoPrefix))
}
