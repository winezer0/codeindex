package contracts

import (
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/memstore"
)

// bindResolvedRouteSymbols materializes Provides edges after RouteDispatches targets resolve.
func bindResolvedRouteSymbols(g memstore.Store, repoPrefix string) {
	if g == nil {
		return
	}
	for _, edge := range g.AllEdges() {
		if !isResolvedRouteDispatch(edge) {
			continue
		}
		contractNode := g.GetNode(edge.From)
		handlerNode := g.GetNode(edge.To)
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
