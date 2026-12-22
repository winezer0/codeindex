package traverse

import (
	"context"

	"github.com/winezer0/codeindex/analysiscontract"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// MethodDispatchProjector derives possible targets for interface and parent methods.
type MethodDispatchProjector struct {
	forward          map[string][]string
	backward         map[string][]string
	forwardSeen      map[string]map[string]struct{}
	backwardSeen     map[string]map[string]struct{}
	dispatchDecls    map[string]struct{}
	analysisRevision analysiscontract.Revision
	inputCount       int
}

func (p *MethodDispatchProjector) Applies(policy Policy) bool {
	return p != nil && policy.IncludeMethodDispatch && policyAllowsProjection(policy, basetypes.EdgeMethodDispatchTo)
}

type methodDispatchTypeTarget struct {
	id    string
	name  string
	scope string
}

// newContextMethodDispatchProjector builds the method dispatch index through the strict
// context-aware reader contract.
func newContextMethodDispatchProjector(ctx context.Context, reader graph_store.ContextProjectionReader) (*MethodDispatchProjector, error) {
	p := &MethodDispatchProjector{
		forward:          make(map[string][]string),
		backward:         make(map[string][]string),
		forwardSeen:      make(map[string]map[string]struct{}),
		backwardSeen:     make(map[string]map[string]struct{}),
		dispatchDecls:    make(map[string]struct{}),
		analysisRevision: analysiscontract.Current(0),
	}
	if reader == nil {
		return p, nil
	}
	if revisions, ok := reader.(graph_store.ContextProjectionRevisionReader); ok {
		revision, err := graph_store.CurrentAnalysisRevision(ctx, revisions)
		if err != nil {
			return nil, err
		}
		p.analysisRevision = revision
	}
	if err := buildMethodDispatchIndexContext(ctx, p, reader); err != nil {
		return nil, err
	}
	// Construction-only sets must not become another retained copy of the relations.
	p.forwardSeen, p.backwardSeen = nil, nil
	return p, nil
}

// NewMethodDispatchProjector builds a method-dispatch projection index.
func NewMethodDispatchProjector(ctx context.Context, reader graph_store.ContextProjectionReader) (*MethodDispatchProjector, error) {
	return newContextMethodDispatchProjector(ctx, reader)
}

// Revision returns the graph mutation revision bound to this dispatch index.
func (p *MethodDispatchProjector) Revision() uint64 {
	if p == nil {
		return 0
	}
	return p.analysisRevision.ProjectionRevision
}

// AnalysisRevision returns the complete cache identity bound to this index.
func (p *MethodDispatchProjector) AnalysisRevision() analysiscontract.Revision {
	if p == nil {
		return analysiscontract.Revision{}
	}
	return p.analysisRevision
}

// InputCount returns the snapshot facts inspected to build the index.
func (p *MethodDispatchProjector) InputCount() int {
	if p == nil {
		return 0
	}
	return p.inputCount
}

// isDispatchDeclaration reports whether a method participates as an interface dispatch boundary.
func (p *MethodDispatchProjector) isDispatchDeclaration(nodeID string) bool {
	if p == nil || nodeID == "" {
		return false
	}
	_, exists := p.dispatchDecls[nodeID]
	return exists
}

// OutgoingContext returns abstract-method-to-target edges.
func (p *MethodDispatchProjector) OutgoingContext(ctx context.Context, nodeID string, policy Policy) ([]*basetypes.Edge, error) {
	result, err := p.OutgoingContextBatch(ctx, []string{nodeID}, policy)
	return result[nodeID], err
}

// IncomingContext returns target-to-abstract-method edges in original edge direction.
func (p *MethodDispatchProjector) IncomingContext(ctx context.Context, nodeID string, policy Policy) ([]*basetypes.Edge, error) {
	result, err := p.IncomingContextBatch(ctx, []string{nodeID}, policy)
	return result[nodeID], err
}

// OutgoingContextBatch returns abstract-method-to-target edges for one frontier.
func (p *MethodDispatchProjector) OutgoingContextBatch(ctx context.Context, nodeIDs []string, policy Policy) (map[string][]*basetypes.Edge, error) {
	result := make(map[string][]*basetypes.Edge, len(nodeIDs))
	if p == nil || !policy.IncludeMethodDispatch {
		return result, nil
	}
	if err := contextError(ctx); err != nil {
		return nil, err
	}
	for _, nodeID := range nodeIDs {
		result[nodeID] = p.edgesFor(nodeID, p.forward, policy.Budget.MaxFanout)
	}
	return result, nil
}

// IncomingContextBatch returns target-to-abstract-method edges for one frontier.
func (p *MethodDispatchProjector) IncomingContextBatch(ctx context.Context, nodeIDs []string, policy Policy) (map[string][]*basetypes.Edge, error) {
	result := make(map[string][]*basetypes.Edge, len(nodeIDs))
	if p == nil || !policy.IncludeMethodDispatch {
		return result, nil
	}
	if err := contextError(ctx); err != nil {
		return nil, err
	}
	for _, nodeID := range nodeIDs {
		result[nodeID] = p.reverseEdgesFor(nodeID, policy.Budget.MaxFanout)
	}
	return result, nil
}
func (p *MethodDispatchProjector) edgesFor(nodeID string, index map[string][]string, maxFanout int) []*basetypes.Edge {
	from := nodeID
	targets := index[nodeID]
	targets = methodDispatchDiagnosticWindow(targets, maxFanout)
	out := make([]*basetypes.Edge, 0, len(targets))
	for _, to := range targets {
		out = append(out, &basetypes.Edge{
			From: from, To: to, Kind: basetypes.EdgeMethodDispatchTo,
			Origin: basetypes.OriginASTInferred,
			Meta:   map[string]any{basetypes.MetaDerivedFrom: basetypes.EdgeImplements},
		})
	}
	return out
}
func (p *MethodDispatchProjector) reverseEdgesFor(nodeID string, maxFanout int) []*basetypes.Edge {
	targets := p.backward[nodeID]
	targets = methodDispatchDiagnosticWindow(targets, maxFanout)
	out := make([]*basetypes.Edge, 0, len(targets))
	for _, parent := range targets {
		out = append(out, &basetypes.Edge{
			From: parent, To: nodeID, Kind: basetypes.EdgeMethodDispatchTo,
			Origin: basetypes.OriginASTInferred,
			Meta:   map[string]any{basetypes.MetaDerivedFrom: basetypes.EdgeImplements},
		})
	}
	return out
}

// methodDispatchDiagnosticWindow retains one edge beyond the traversal budget so the
// query engine can report fan-out truncation without materializing every edge.
func methodDispatchDiagnosticWindow(targets []string, maxFanout int) []string {
	if maxFanout > 0 && len(targets) > maxFanout+1 {
		return targets[:maxFanout+1]
	}
	return targets
}
func buildMethodDispatchIndexContext(ctx context.Context, p *MethodDispatchProjector, reader graph_store.ContextProjectionReader) error {
	var (
		nodes []*basetypes.Node
		edges []*basetypes.Edge
		err   error
	)
	if dispatchReader, ok := reader.(graph_store.ContextMethodDispatchReader); ok {
		nodes, edges, err = dispatchReader.MethodDispatchInputsContext(ctx)
		if err != nil {
			return err
		}
	} else if snapshotReader, ok := reader.(graph_store.ContextProjectionSnapshotReader); ok {
		nodes, edges, err = snapshotReader.ProjectionInputsContext(ctx)
		if err != nil {
			return err
		}
	} else {
		nodes, err = graph_store.ReadAllNodesStrict(ctx, reader)
		if err != nil {
			return err
		}
		edges, err = graph_store.ReadAllEdgesStrict(ctx, reader)
		if err != nil {
			return err
		}
	}
	p.inputCount = len(nodes) + len(edges)
	recordQueryWork(ctx, len(edges), 0, 0)
	nodesByID := nodesByID(nodes)
	if len(nodesByID) == 0 && len(edges) > 0 {
		nodesByID, err = reader.GetNodesByIDsContext(ctx, methodDispatchNodeIDs(edges))
		if err != nil {
			return err
		}
	}
	buildMethodDispatchIndexFrom(p, nodes, edges, nodesByID)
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
func buildMethodDispatchIndexFrom(p *MethodDispatchProjector, nodes []*basetypes.Node, edges []*basetypes.Edge, nodesByID map[string]*basetypes.Node) {
	javaSignatures := javaMethodDispatchSignatures(nodesByID, edges)
	methodOwners := make(map[string][]string)
	typeRelations := make(map[string][]string)
	typeRelationsByScope := make(map[string][]methodDispatchTypeTarget)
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
				parentTarget := methodDispatchTypeTarget{id: parent.ID, name: parent.Name, scope: nodeScopeKey(parent, parent.Name)}
				if !containsMethodDispatchTarget(typeRelationsByScope[key], parentTarget) {
					typeRelationsByScope[key] = append(typeRelationsByScope[key], parentTarget)
				}
			}
		}
	}
	for methodID, owners := range methodOwners {
		method := nodesByID[methodID]
		if method == nil {
			continue
		}
		for _, owner := range owners {
			parentTargets := make([]methodDispatchTypeTarget, 0)
			for _, parent := range typeRelations[owner] {
				parentNode := nodesByID[parent]
				if parentNode == nil {
					continue
				}
				target := methodDispatchTypeTarget{id: parentNode.ID, name: parentNode.Name, scope: nodeScopeKey(parentNode, parentNode.Name)}
				if !containsMethodDispatchTarget(parentTargets, target) {
					parentTargets = append(parentTargets, target)
				}
			}
			ownerNode := nodesByID[owner]
			if ownerNode != nil {
				parentTargets = appendMethodDispatchTargets(parentTargets, typeRelationsByScope[nodeScopeKey(ownerNode, ownerNode.Name)]...)
			}
			parentTargets = appendMethodDispatchTargets(parentTargets, typeRelationsByScope[nodeScopeKey(method, method.TypeName)]...)
			for _, target := range parentTargets {
				candidates := methodsByOwner[target.id]
				if len(candidates) == 0 {
					candidates = methodsByScope[target.scope]
				}
				if len(candidates) == 0 {
					candidates = methodsByTypeName[target.name]
				}
				for _, candidate := range candidates {
					if sameMethod(method, candidate) && compatibleMethodScope(method, candidate) && compatibleJavaMethodDispatchSignature(method, candidate, javaSignatures) {
						p.addRelation(method.ID, candidate.ID)
						if parent := nodesByID[target.id]; parent != nil && parent.Kind == basetypes.KindInterface {
							p.dispatchDecls[candidate.ID] = struct{}{}
						}
					}
				}
			}
		}
	}
}
func methodDispatchNodeIDs(edges []*basetypes.Edge) []string {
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
func (p *MethodDispatchProjector) addRelation(concrete, parent string) {
	if concrete == "" || parent == "" {
		return
	}
	if p.backward == nil {
		p.backward = make(map[string][]string)
	}
	if p.forward == nil {
		p.forward = make(map[string][]string)
	}
	if p.backwardSeen == nil {
		p.backwardSeen = make(map[string]map[string]struct{})
	}
	if p.forwardSeen == nil {
		p.forwardSeen = make(map[string]map[string]struct{})
	}
	if addMethodDispatchSeen(p.backwardSeen, concrete, parent) {
		p.backward[concrete] = append(p.backward[concrete], parent)
	}
	if addMethodDispatchSeen(p.forwardSeen, parent, concrete) {
		p.forward[parent] = append(p.forward[parent], concrete)
	}
}
func addMethodDispatchSeen(index map[string]map[string]struct{}, key, value string) bool {
	values := index[key]
	if values == nil {
		values = make(map[string]struct{})
		index[key] = values
	}
	if _, exists := values[value]; exists {
		return false
	}
	values[value] = struct{}{}
	return true
}
func sameMethod(left, right *basetypes.Node) bool {
	if left == nil || right == nil || left.Name == "" || left.Name != right.Name {
		return false
	}
	if left.Language == basetypes.LanguageJava || right.Language == basetypes.LanguageJava {
		return left.Language == basetypes.LanguageJava && right.Language == basetypes.LanguageJava
	}
	return left.ArgCount == nil || right.ArgCount == nil || left.ArgCount.String() == right.ArgCount.String()
}
func compatibleMethodScope(left, right *basetypes.Node) bool {
	if left == nil || right == nil {
		return false
	}
	return compatibleLanguage(left.Language, right.Language) &&
		left.RepoPrefix == right.RepoPrefix &&
		left.WorkspaceID == right.WorkspaceID &&
		left.ScopeID == right.ScopeID &&
		left.ProjectID == right.ProjectID
}

// compatibleLanguage matches equal languages while preserving unknown-language fallback.
func compatibleLanguage(left, right string) bool {
	return left == "" || right == "" || left == right
}
func nodeScopeKey(node *basetypes.Node, typeName string) string {
	if node == nil {
		return "\x00" + typeName
	}
	return node.Language + "\x00" + node.RepoPrefix + "\x00" + node.WorkspaceID +
		"\x00" + node.ScopeID + "\x00" + node.ProjectID + "\x00" + node.PkgName + "\x00" + typeName
}
func containsMethodDispatchTarget(values []methodDispatchTypeTarget, target methodDispatchTypeTarget) bool {
	for _, value := range values {
		if value.id == target.id && value.name == target.name && value.scope == target.scope {
			return true
		}
	}
	return false
}
func appendMethodDispatchTargets(values []methodDispatchTypeTarget, targets ...methodDispatchTypeTarget) []methodDispatchTypeTarget {
	for _, target := range targets {
		if !containsMethodDispatchTarget(values, target) {
			values = append(values, target)
		}
	}
	return values
}
