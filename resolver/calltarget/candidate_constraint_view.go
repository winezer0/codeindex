package calltarget

import (
	"context"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/resolver/callresolution"
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/parser/basetypes"
)

// CandidateConstraintView reevaluates query candidates using the resolver's current constraints.
// Its cache belongs to one query snapshot; incomplete bounded reads never prove incompatibility.
type CandidateConstraintView struct {
	reader graph_store.ContextQueryReader
	facts  map[*basetypes.Edge]*ResolverContext
	loaded map[*basetypes.Edge]bool
}

// NewCandidateConstraintView creates a lazy read-only view without loading a graph snapshot.
func NewCandidateConstraintView(reader graph_store.ContextQueryReader) *CandidateConstraintView {
	return &CandidateConstraintView{reader: reader, facts: make(map[*basetypes.Edge]*ResolverContext), loaded: make(map[*basetypes.Edge]bool)}
}

// Conflict preserves backend errors and applies the same gate as resolver candidate admission.
func (view *CandidateConstraintView) Conflict(ctx context.Context, edge *basetypes.Edge, candidate *basetypes.Node) (bool, error) {
	if ctx == nil {
		return false, graph_store.ErrNilContext
	}
	if err := ctx.Err(); err != nil {
		return false, err
	}
	if _, conflict := callCandidateConflict(nil, edge, candidate); conflict {
		return true, nil
	}
	if edge == nil || candidate == nil || receiverConstraintModeOf(edge) != receiverConstraintHard {
		return false, ctx.Err()
	}
	if !view.loaded[edge] {
		facts, err := view.load(ctx, edge)
		if err != nil {
			return false, err
		}
		view.facts[edge], view.loaded[edge] = facts, true
	}
	facts := view.facts[edge]
	if facts == nil {
		return false, nil
	}
	facts.nodeByID[candidate.ID] = candidate
	// The candidate owner participates in promoted/inherited member matching.
	if err := view.loadNamedTypes(ctx, facts, simpleTypeName(candidate.TypeName)); err != nil {
		return false, err
	}
	_, conflict := callCandidateConflict(facts, edge, candidate)
	return conflict, nil
}

type constraintNameReader interface {
	FindNodesByNamesContext(context.Context, []string) (map[string][]*basetypes.Node, error)
}

// load reads only the caller and the bounded receiver type closure, not the project graph.
func (view *CandidateConstraintView) load(ctx context.Context, edge *basetypes.Edge) (*ResolverContext, error) {
	if _, ok := view.reader.(constraintNameReader); !ok {
		return nil, nil
	}
	caller, err := view.reader.GetNodeContext(ctx, edge.From)
	if err != nil || caller == nil {
		return nil, err
	}
	facts := &ResolverContext{context: ctx, nodeByID: map[string]*basetypes.Node{caller.ID: caller},
		nodesByName: make(map[string][]*basetypes.Node), outEdgesByNode: make(map[string][]*basetypes.Edge),
		typeParents: make(map[string]map[string]struct{}), scopedTypeParents: make(map[string]map[string]struct{}),
		methodSetParents: make(map[string][]methodSetRelation), importAliasesByFile: make(map[importBindingFileKey]map[string]importedSymbol),
		filesByUnit: make(map[string][]*basetypes.Node)}
	if bindings, ok := view.reader.(graph_store.ScopedImportBindingReader); ok && caller.ScopeID != "" {
		codeScope := scope.CodeScope{ScopeID: caller.ScopeID, WorkspaceID: caller.WorkspaceID, RepoPrefix: caller.RepoPrefix, ProjectID: caller.ProjectID}
		values, err := bindings.ListImportBindingsInScopeContext(ctx, codeScope, edge.SourceFile)
		if err != nil {
			return nil, err
		}
		facts.addPersistedImportBindings(values)
	}
	if err := view.loadNamedTypes(ctx, facts, edgeReceiverType(edge)); err != nil {
		return nil, err
	}
	raw, _ := edge.Meta[basetypes.MetaReceiverType].(string)
	root := methodSetTypeNode(facts, edge, raw, caller)
	if root == nil || root.FilePath == "" || basetypes.IsCandidateNode(root) {
		return nil, nil
	}
	complete, err := view.loadTypeClosure(ctx, facts, root)
	if err != nil || !complete {
		return nil, err
	}
	return facts, nil
}

// loadNamedTypes retains complete declarations returned by the backend name index.
func (view *CandidateConstraintView) loadNamedTypes(ctx context.Context, facts *ResolverContext, name string) error {
	if name == "" || facts.nodesByName[name] != nil {
		return nil
	}
	nodes, err := view.reader.(constraintNameReader).FindNodesByNamesContext(ctx, []string{name})
	if err != nil {
		return err
	}
	facts.nodesByName[name] = []*basetypes.Node{}
	if len(nodes[name]) > basetypes.DefaultPersistedCandidateLimit {
		return nil
	}
	for _, node := range callresolution.FilterTypeNodes(nodes[name]) {
		facts.nodeByID[node.ID] = node
		facts.nodesByName[node.Name] = append(facts.nodesByName[node.Name], node)
	}
	return nil
}

// loadTypeClosure bounds structural reads and preserves unresolved parents as incomplete evidence.
func (view *CandidateConstraintView) loadTypeClosure(ctx context.Context, facts *ResolverContext, root *basetypes.Node) (bool, error) {
	queue, seen := []*basetypes.Node{root}, make(map[string]bool)
	for len(queue) > 0 {
		node := queue[0]
		queue = queue[1:]
		if seen[node.ID] {
			continue
		}
		if len(seen) >= basetypes.DefaultPersistedCandidateLimit {
			return false, nil
		}
		seen[node.ID] = true
		edges, err := graph_store.ReadOutEdgesStrict(ctx, view.reader, node.ID)
		if err != nil {
			return false, err
		}
		facts.outEdgesByNode[node.ID] = edges
		for _, relation := range edges {
			if !isTypeRelationEdge(relation.Kind) && !promotesMethods(relation) {
				continue
			}
			parent, err := view.reader.GetNodeContext(ctx, relation.To)
			if err != nil || parent == nil || parent.FilePath == "" || !isMethodSetTypeNode(parent) || basetypes.IsCandidateNode(parent) {
				return false, err
			}
			facts.nodeByID[parent.ID] = parent
			facts.addScopedTypeParent(node, parent)
			if promotesMethods(relation) {
				facts.methodSetParents[node.ID] = appendUniqueMethodSetRelation(facts.methodSetParents[node.ID], methodSetRelation{targetID: parent.ID, pointer: embeddedPointer(relation)})
			}
			queue = append(queue, parent)
		}
	}
	return true, nil
}
