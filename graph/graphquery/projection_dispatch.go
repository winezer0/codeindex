package graphquery

import (
	"context"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// DispatchProjector derives interface or parent method dispatch candidates.
type DispatchProjector struct {
	forward       map[string][]string
	backward      map[string][]string
	reader        graph_store.Reader
	contextReader graph_store.ContextProjectionReader
}

type dispatchTypeTarget struct {
	id    string
	name  string
	scope string
}

// NewDispatchProjector builds a method dispatch index from implementation, inheritance, and membership edges.
// Deprecated: use NewContextDispatchProjector for production queries.
func NewDispatchProjector(reader graph_store.Reader) *DispatchProjector {
	p := &DispatchProjector{reader: reader, forward: make(map[string][]string), backward: make(map[string][]string)}
	if reader == nil {
		return p
	}
	buildDispatchIndex(p, reader)
	return p
}

// NewContextDispatchProjector builds the dispatch index through the complete
// context-aware reader contract and returns backend errors to the composition
// root.
func NewContextDispatchProjector(ctx context.Context, reader graph_store.ContextProjectionReader) (*DispatchProjector, error) {
	p := &DispatchProjector{
		contextReader: reader,
		forward:       make(map[string][]string),
		backward:      make(map[string][]string),
	}
	if reader == nil {
		return p, nil
	}
	if err := buildDispatchIndexContext(ctx, p, reader); err != nil {
		return nil, err
	}
	return p, nil
}

// Outgoing returns interface-to-concrete method dispatch edges.
func (p *DispatchProjector) Outgoing(ctx context.Context, nodeID string, policy Policy) []*basetypes.Edge {
	edges, _ := p.OutgoingContext(ctx, nodeID, policy)
	return edges
}

// OutgoingContext returns interface-to-concrete method dispatch edges.
func (p *DispatchProjector) OutgoingContext(ctx context.Context, nodeID string, policy Policy) ([]*basetypes.Edge, error) {
	if p == nil || !policy.IncludeDispatch {
		return nil, nil
	}
	if err := contextError(ctx); err != nil {
		return nil, err
	}
	return p.edgesFor(nodeID, p.forward), nil
}

// Incoming returns concrete-to-interface method dispatch edges for reverse traversal.
func (p *DispatchProjector) Incoming(ctx context.Context, nodeID string, policy Policy) []*basetypes.Edge {
	edges, _ := p.IncomingContext(ctx, nodeID, policy)
	return edges
}

// IncomingContext returns concrete-to-interface method dispatch edges.
func (p *DispatchProjector) IncomingContext(ctx context.Context, nodeID string, policy Policy) ([]*basetypes.Edge, error) {
	if p == nil || !policy.IncludeDispatch {
		return nil, nil
	}
	if err := contextError(ctx); err != nil {
		return nil, err
	}
	return p.edgesFor(nodeID, p.backward), nil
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
	nodes := reader.AllNodes()
	edges := reader.AllEdges()
	nodesByID := reader.GetNodesByIDs(dispatchNodeIDs(edges))
	buildDispatchIndexFrom(p, nodes, edges, nodesByID)
}

func buildDispatchIndexContext(ctx context.Context, p *DispatchProjector, reader graph_store.ContextProjectionReader) error {
	var (
		nodes []*basetypes.Node
		edges []*basetypes.Edge
		err   error
	)
	if snapshotReader, ok := reader.(graph_store.ContextProjectionSnapshotReader); ok {
		nodes, edges, err = snapshotReader.ProjectionInputsContext(ctx)
		if err != nil {
			return err
		}
	} else {
		nodes, err = reader.AllNodesContext(ctx)
		if err != nil {
			return err
		}
		edges, err = reader.AllEdgesContext(ctx)
		if err != nil {
			return err
		}
	}
	nodesByID := nodesByID(nodes)
	if len(nodesByID) == 0 && len(edges) > 0 {
		nodesByID, err = reader.GetNodesByIDsContext(ctx, dispatchNodeIDs(edges))
		if err != nil {
			return err
		}
	}
	buildDispatchIndexFrom(p, nodes, edges, nodesByID)
	return contextError(ctx)
}

func nodesByID(nodes []*basetypes.Node) map[string]*basetypes.Node {
	out := make(map[string]*basetypes.Node, len(nodes))
	for _, node := range nodes {
		if node != nil && node.ID != "" {
			out[node.ID] = node
		}
	}
	return out
}

func buildDispatchIndexFrom(p *DispatchProjector, nodes []*basetypes.Node, edges []*basetypes.Edge, nodesByID map[string]*basetypes.Node) {
	methodOwners := make(map[string][]string)
	typeRelations := make(map[string][]string)
	typeRelationsByScope := make(map[string][]dispatchTypeTarget)
	methodsByOwner := make(map[string][]*basetypes.Node)
	methodsByScope := make(map[string][]*basetypes.Node)
	methodsByTypeName := make(map[string][]*basetypes.Node)
	for _, node := range nodes {
		if node == nil || node.Kind != basetypes.KindMethod || node.TypeName == "" {
			continue
		}
		methodsByScope[nodeScopeKey(node, node.TypeName)] = append(methodsByScope[nodeScopeKey(node, node.TypeName)], node)
		methodsByTypeName[node.TypeName] = append(methodsByTypeName[node.TypeName], node)
	}
	for _, edge := range edges {
		if edge == nil {
			continue
		}
		switch edge.Kind {
		case basetypes.EdgeMemberOf:
			methodOwners[edge.From] = append(methodOwners[edge.From], edge.To)
			if method := nodesByID[edge.From]; method != nil && method.Kind == basetypes.KindMethod {
				methodsByOwner[edge.To] = append(methodsByOwner[edge.To], method)
			}
		case basetypes.EdgeImplements, basetypes.EdgeExtends:
			typeRelations[edge.From] = append(typeRelations[edge.From], edge.To)
			child := nodesByID[edge.From]
			parent := nodesByID[edge.To]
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
		method := nodesByID[methodID]
		if method == nil {
			continue
		}
		for _, owner := range owners {
			parentTargets := make([]dispatchTypeTarget, 0)
			for _, parent := range typeRelations[owner] {
				parentNode := nodesByID[parent]
				if parentNode == nil {
					continue
				}
				target := dispatchTypeTarget{id: parentNode.ID, name: parentNode.Name, scope: nodeScopeKey(parentNode, parentNode.Name)}
				if !containsDispatchTarget(parentTargets, target) {
					parentTargets = append(parentTargets, target)
				}
			}
			ownerNode := nodesByID[owner]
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

func dispatchNodeIDs(edges []*basetypes.Edge) []string {
	ids := make([]string, 0, len(edges)*2)
	seen := make(map[string]struct{}, len(edges)*2)
	for _, edge := range edges {
		if edge == nil {
			continue
		}
		for _, id := range []string{edge.From, edge.To} {
			if id == "" {
				continue
			}
			if _, ok := seen[id]; ok {
				continue
			}
			seen[id] = struct{}{}
			ids = append(ids, id)
		}
	}
	return ids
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
