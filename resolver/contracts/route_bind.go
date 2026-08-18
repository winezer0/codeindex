package contracts

import (
	"context"
	"strings"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// bindResolvedRouteSymbols materializes Provides edges after RouteDispatches targets resolve.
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
	for _, edge := range edges {
		if edge == nil || edge.Kind != basetypes.EdgeRouteDispatches {
			continue
		}
		contractNode := nodes[edge.From]
		target := metadataRouteHandlerFromNodes(nodes, contractNode, repoPrefix)
		if target != nil && target.ID != edge.To {
			oldKey := basetypes.EdgeKeyOf(edge)
			edge.To = target.ID
			edge.Confidence = contractConfidence(contractNode)
			edge.Origin = basetypes.OriginASTResolved
			if err := g.ReindexEdgeByKeyContext(ctx, oldKey, edge); err != nil {
				return err
			}
		}
		if !isResolvedRouteDispatch(edge) {
			continue
		}
		handlerNode := nodes[edge.To]
		if !isProviderRouteContract(contractNode) || !isCallableRouteNode(handlerNode) {
			continue
		}
		if !nodeInRepo(contractNode, repoPrefix) || !nodeInRepo(handlerNode, repoPrefix) {
			continue
		}
		setContractSymbol(contractNode, handlerNode.ID)
		if err := addHandlerProvideEdge(ctx, g, handlerNode, contractNode); err != nil {
			return err
		}
	}
	return nil
}

// metadataRouteHandler resolves a qualified handler recorded by the route extractor.
// It prevents same-name handlers in sibling packages from winning a later fallback.
func metadataRouteHandlerFromNodes(nodes map[string]*basetypes.Node, contractNode *basetypes.Node, repoPrefix string) *basetypes.Node {
	if contractNode == nil || contractNode.Meta == nil {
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
	for _, node := range nodes {
		if (node.QualName == candidate || routeHandlerQualifiedName(node) == candidate) &&
			isCallableRouteNode(node) && nodeInRepo(node, repoPrefix) {
			return node
		}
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
