package callresolution

import (
	"sort"

	"github.com/winezer0/parser/basetypes"
)

// TypeRelationFact describes one named type candidate and its import reachability.
type TypeRelationFact struct {
	Node      *basetypes.Node
	Reachable bool
}

// TypeRelationRequest contains candidates for one structural type relation.
type TypeRelationRequest struct {
	EdgeKind basetypes.EdgeKind
	Facts    []TypeRelationFact
}

// ResolveTypeRelation selects a reachable type or an unambiguous global type.
func ResolveTypeRelation(request TypeRelationRequest) *basetypes.Node {
	facts := make([]TypeRelationFact, 0, len(request.Facts))
	for _, fact := range request.Facts {
		if fact.Node != nil && IsTypeRelationTarget(fact.Node.Kind, request.EdgeKind) {
			facts = append(facts, fact)
		}
	}
	sort.SliceStable(facts, func(i, j int) bool { return facts[i].Node.ID < facts[j].Node.ID })
	for _, fact := range facts {
		if fact.Reachable {
			return fact.Node
		}
	}
	if len(facts) == 1 {
		return facts[0].Node
	}
	return nil
}

// IsTypeRelationTarget applies class and interface relation target rules.
func IsTypeRelationTarget(nodeKind basetypes.NodeKind, edgeKind basetypes.EdgeKind) bool {
	return nodeKind == basetypes.KindType || edgeKind == basetypes.EdgeImplements && nodeKind == basetypes.KindInterface
}

// RelationTargetFact describes one scope-compatible relation candidate.
type RelationTargetFact struct {
	Node    *basetypes.Node
	Allowed bool
}

// ResolveRelationTarget prefers a valid persisted target, then one unique scoped candidate.
func ResolveRelationTarget(edgeKind basetypes.EdgeKind, direct RelationTargetFact, candidates []RelationTargetFact) *basetypes.Node {
	if direct.Node != nil && direct.Allowed && IsTypeRelationTarget(direct.Node.Kind, edgeKind) {
		return direct.Node
	}
	var result *basetypes.Node
	for _, fact := range candidates {
		if fact.Node == nil || !fact.Allowed || !IsTypeRelationTarget(fact.Node.Kind, edgeKind) {
			continue
		}
		if result != nil && result.ID != fact.Node.ID {
			return nil
		}
		result = fact.Node
	}
	return result
}
