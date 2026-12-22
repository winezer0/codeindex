package queryserv

import (
	"context"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/graph/graphquery/traverse"
	"github.com/winezer0/parser/basetypes"
)

// routeReferenceLookupBatchSize bounds SQL parameters without limiting returned facts.
const routeReferenceLookupBatchSize = 5000

// readRouteNodes retains lexical/export authorities and every explicitly referenced entity.
// Locals and parameters are loaded only when named by middleware or route diagnostics.
func readRouteNodes(ctx context.Context, store graph_store.ContextReader, edges []*basetypes.Edge) ([]*basetypes.Node, error) {
	reader, ok := store.(graph_store.ContextNodeQueryReader)
	if !ok {
		return graph_store.ReadAllNodesWithoutValueFlowDiagnosticsStrict(ctx, store)
	}
	nodes, err := graph_store.ReadNodesByQueryWithoutValueFlowDiagnosticsStrict(ctx, reader, graph_store.NodeQuery{Kinds: []string{
		string(basetypes.KindEvent), string(basetypes.KindContract), string(basetypes.KindFile),
		string(basetypes.KindFunction), string(basetypes.KindMethod), string(basetypes.KindClosure),
	}})
	if err != nil {
		return nil, err
	}
	byID := make(map[string]*basetypes.Node, len(nodes))
	for _, node := range nodes {
		if node != nil {
			byID[node.ID] = node
		}
	}
	var ids, names []string
	for _, edge := range edges {
		if edge != nil {
			ids = append(ids, edge.From, edge.To)
		}
	}
	for _, node := range nodes {
		if !traverse.IsRouteNode(node) {
			continue
		}
		ids = append(ids, routeMetaStrings(node, basetypes.MetaRouterCandidateIDs)...)
		values := routeMiddlewareCandidateNames(node)
		names = append(names, values...)
		ids = append(ids, values...)
		participants, _ := routeParticipants(node)
		sequences := append([][]basetypes.RouteParticipant{participants}, routeParticipantAlternatives(node)...)
		for _, sequence := range sequences {
			for _, participant := range sequence {
				ids = append(ids, participant.TargetID)
			}
		}
	}
	matches, err := readRouteNameMatches(ctx, reader, normalizedRouteStrings(names))
	if err != nil {
		return nil, err
	}
	for _, node := range matches {
		if node != nil {
			byID[node.ID] = node
		}
	}
	missing := make([]string, 0, len(ids))
	for _, id := range normalizedRouteStrings(ids) {
		if byID[id] == nil {
			missing = append(missing, id)
		}
	}
	referenced, err := graph_store.ReadNodesByIDsWithoutValueFlowDiagnosticsStrict(ctx, store, missing)
	if err != nil {
		return nil, err
	}
	for id, node := range referenced {
		if node != nil {
			byID[id] = node
		}
	}
	nodes = make([]*basetypes.Node, 0, len(byID))
	for _, node := range byID {
		nodes = append(nodes, node)
	}
	sortNodes(nodes)
	return nodes, nil
}

// readRouteNameMatches preserves duplicate qualified declarations across bounded lookup batches.
func readRouteNameMatches(ctx context.Context, reader graph_store.ContextNodeQueryReader, names []string) ([]*basetypes.Node, error) {
	var nodes []*basetypes.Node
	for start := 0; start < len(names); start += routeReferenceLookupBatchSize {
		batch := names[start:min(start+routeReferenceLookupBatchSize, len(names))]
		for _, query := range []graph_store.NodeQuery{{Names: batch}, {QualNames: batch}} {
			matches, err := graph_store.ReadNodesByQueryWithoutValueFlowDiagnosticsStrict(ctx, reader, query)
			if err != nil {
				return nil, err
			}
			nodes = append(nodes, matches...)
		}
	}
	return nodes, nil
}
