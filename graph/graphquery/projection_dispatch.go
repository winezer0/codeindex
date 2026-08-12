package graphquery

import (
	"context"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// DispatchProjector derives interface or parent method dispatch candidates.
type DispatchProjector struct {
	forward  map[string][]string
	backward map[string][]string
	reader   graph_store.Reader
}

type dispatchTypeTarget struct {
	id    string
	name  string
	scope string
}

// NewDispatchProjector builds a method dispatch index from implementation, inheritance, and membership edges.
func NewDispatchProjector(reader graph_store.Reader) *DispatchProjector {
	p := &DispatchProjector{reader: reader, forward: make(map[string][]string), backward: make(map[string][]string)}
	if reader == nil {
		return p
	}
	buildDispatchIndex(p, reader)
	return p
}

// Outgoing returns interface-to-concrete method dispatch edges.
func (p *DispatchProjector) Outgoing(_ context.Context, nodeID string, policy Policy) []*basetypes.Edge {
	if p == nil || !policy.IncludeDispatch {
		return nil
	}
	return p.edgesFor(nodeID, p.forward)
}

// Incoming returns concrete-to-interface method dispatch edges for reverse traversal.
func (p *DispatchProjector) Incoming(_ context.Context, nodeID string, policy Policy) []*basetypes.Edge {
	if p == nil || !policy.IncludeDispatch {
		return nil
	}
	return p.edgesFor(nodeID, p.backward)
}

func (p *DispatchProjector) edgesFor(nodeID string, index map[string][]string) []*basetypes.Edge {
	from := nodeID
	out := make([]*basetypes.Edge, 0, len(index[nodeID]))
	for _, to := range index[nodeID] {
		out = append(out, &basetypes.Edge{
			From: from, To: to, Kind: basetypes.EdgeOverrides,
			Confidence: 0.75, ConfidenceLabel: basetypes.ConfidenceLabelFor(basetypes.EdgeOverrides, 0.75),
			Origin: basetypes.OriginASTInferred, Via: "query-dispatch",
			Meta: map[string]any{basetypes.MetaDerivedFrom: basetypes.EdgeImplements},
		})
	}
	return out
}

func buildDispatchIndex(p *DispatchProjector, reader graph_store.Reader) {
	methodOwners := make(map[string][]string)
	typeRelations := make(map[string][]string)
	typeRelationsByScope := make(map[string][]dispatchTypeTarget)
	methodsByOwner := make(map[string][]*basetypes.Node)
	methodsByScope := make(map[string][]*basetypes.Node)
	methodsByTypeName := make(map[string][]*basetypes.Node)
	for _, node := range reader.AllNodes() {
		if node == nil || node.Kind != basetypes.KindMethod || node.TypeName == "" {
			continue
		}
		methodsByScope[nodeScopeKey(node, node.TypeName)] = append(methodsByScope[nodeScopeKey(node, node.TypeName)], node)
		methodsByTypeName[node.TypeName] = append(methodsByTypeName[node.TypeName], node)
	}
	for _, edge := range reader.AllEdges() {
		if edge == nil {
			continue
		}
		switch edge.Kind {
		case basetypes.EdgeMemberOf:
			methodOwners[edge.From] = append(methodOwners[edge.From], edge.To)
			if method := reader.GetNode(edge.From); method != nil && method.Kind == basetypes.KindMethod {
				methodsByOwner[edge.To] = append(methodsByOwner[edge.To], method)
			}
		case basetypes.EdgeImplements, basetypes.EdgeExtends:
			typeRelations[edge.From] = append(typeRelations[edge.From], edge.To)
			child := reader.GetNode(edge.From)
			parent := reader.GetNode(edge.To)
			if child != nil && parent != nil && child.Name != "" && parent.Name != "" {
				key := nodeScopeKey(child, child.Name)
				parentTarget := dispatchTypeTarget{id: parent.ID, name: parent.Name, scope: nodeScopeKey(parent, parent.Name)}
				if !containsDispatchTarget(typeRelationsByScope[key], parentTarget) {
					typeRelationsByScope[key] = append(typeRelationsByScope[key], parentTarget)
				}
			}
		case basetypes.EdgeOverrides:
			p.addRelation(edge.From, edge.To)
		}
	}
	for methodID, owners := range methodOwners {
		method := reader.GetNode(methodID)
		if method == nil {
			continue
		}
		for _, owner := range owners {
			parentTargets := make([]dispatchTypeTarget, 0)
			for _, parent := range typeRelations[owner] {
				parentNode := reader.GetNode(parent)
				if parentNode == nil {
					continue
				}
				target := dispatchTypeTarget{id: parentNode.ID, name: parentNode.Name, scope: nodeScopeKey(parentNode, parentNode.Name)}
				if !containsDispatchTarget(parentTargets, target) {
					parentTargets = append(parentTargets, target)
				}
			}
			ownerNode := reader.GetNode(owner)
			if ownerNode != nil {
				parentTargets = appendDispatchTargets(parentTargets, typeRelationsByScope[nodeScopeKey(ownerNode, ownerNode.Name)]...)
			}
			parentTargets = appendDispatchTargets(parentTargets, typeRelationsByScope[nodeScopeKey(method, method.TypeName)]...)
			for _, target := range parentTargets {
				candidates := methodsByOwner[target.id]
				if len(candidates) == 0 {
					candidates = methodsByScope[target.scope]
				}
				if len(candidates) == 0 {
					candidates = methodsByTypeName[target.name]
				}
				for _, candidate := range candidates {
					if sameMethod(method, candidate) && compatibleMethodScope(method, candidate) {
						p.addRelation(method.ID, candidate.ID)
					}
				}
			}
		}
	}
}

func (p *DispatchProjector) addRelation(concrete, parent string) {
	p.backward[concrete] = appendUnique(p.backward[concrete], parent)
	p.forward[parent] = appendUnique(p.forward[parent], concrete)
}

func sameMethod(left, right *basetypes.Node) bool {
	if left == nil || right == nil || left.Name == "" || left.Name != right.Name {
		return false
	}
	return left.ArgCount == nil || right.ArgCount == nil || *left.ArgCount == *right.ArgCount
}

func compatibleMethodScope(left, right *basetypes.Node) bool {
	if left == nil || right == nil {
		return false
	}
	return compatibleScopeValue(left.Language, right.Language) &&
		compatibleScopeValue(left.RepoPrefix, right.RepoPrefix) &&
		compatibleScopeValue(left.WorkspaceID, right.WorkspaceID) &&
		compatibleScopeValue(left.ProjectID, right.ProjectID)
}

func compatibleScopeValue(left, right string) bool {
	return left == "" || right == "" || left == right
}

func nodeScopeKey(node *basetypes.Node, typeName string) string {
	if node == nil {
		return "\x00" + typeName
	}
	return node.Language + "\x00" + node.RepoPrefix + "\x00" + node.WorkspaceID +
		"\x00" + node.ProjectID + "\x00" + node.PkgName + "\x00" + typeName
}

func containsDispatchTarget(values []dispatchTypeTarget, target dispatchTypeTarget) bool {
	for _, value := range values {
		if value.id == target.id && value.name == target.name && value.scope == target.scope {
			return true
		}
	}
	return false
}

func appendDispatchTargets(values []dispatchTypeTarget, targets ...dispatchTypeTarget) []dispatchTypeTarget {
	for _, target := range targets {
		if !containsDispatchTarget(values, target) {
			values = append(values, target)
		}
	}
	return values
}

func appendUnique(values []string, value string) []string {
	for _, existing := range values {
		if existing == value {
			return values
		}
	}
	return append(values, value)
}
