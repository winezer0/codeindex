package queryserv

import (
	"context"

	"github.com/winezer0/codeindex/graph/graphquery/chainfuncsflow"
	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

// chainFactReader keeps ownership lookups local to one leased query snapshot.
type chainFactReader struct {
	service *Service
	nodes   map[string]*basetypes.Node
	files   map[string][]*basetypes.Node
}

// QueryChainFacts projects an existing forward path without modifying its evidence or stored graph.
// Call through Session.WithService when an atomic multi-read lease is required.
func (s *Service) QueryChainFacts(ctx context.Context, request toolscontract.ChainFactsRequest) (toolscontract.ChainFactsResult, error) {
	identity, err := s.querySnapshotIdentity(ctx, request.ExpectedSnapshotIdentity)
	if err != nil {
		return toolscontract.ChainFactsResult{}, err
	}
	path := request.Path
	chain, err := toolscontract.ChainFromPath(path)
	if err != nil {
		return toolscontract.ChainFactsResult{}, err
	}
	if path.Truncated {
		return toolscontract.ChainFactsResult{SnapshotIdentity: identity}, nil
	}
	if len(path.NodeIDs) > toolscontract.MaxCatalogLimit {
		return toolscontract.ChainFactsResult{}, toolscontract.ErrInvalidCatalogQuery
	}
	nodes, err := s.store.GetNodesByIDsContext(ctx, path.NodeIDs)
	if err != nil {
		return toolscontract.ChainFactsResult{}, err
	}
	reader := chainFactReader{service: s, nodes: nodes, files: make(map[string][]*basetypes.Node)}
	for index, id := range path.NodeIDs {
		if err := ctx.Err(); err != nil {
			return toolscontract.ChainFactsResult{}, err
		}
		node, err := reader.projectNode(ctx, id)
		if err != nil {
			return toolscontract.ChainFactsResult{}, err
		}
		chain.Nodes[index] = node
	}
	for index, edge := range path.Edges {
		if err := reader.bindBoundary(ctx, &chain, index, edge); err != nil {
			return toolscontract.ChainFactsResult{}, err
		}
	}
	for index, edge := range path.Edges {
		chain.Edges[index].Transition = chainTransition(edge, chain.Nodes[index], chain.Nodes[index+1], reader.nodes)
	}
	if len(path.Edges) > 0 {
		chain.Nodes[len(chain.Nodes)-1].Position = chainEdgePosition(path.Edges[len(path.Edges)-1])
		if chain.Nodes[0].Position.File == "" {
			chain.Nodes[0].Position = chainEdgePosition(path.Edges[0])
		}
	}
	return toolscontract.ChainFactsResult{Chain: chain, SnapshotIdentity: identity}, ctx.Err()
}

// projectNode resolves definitions and precise ownership, retaining unknown nodes without guesses.
func (reader *chainFactReader) projectNode(ctx context.Context, id string) (chainfuncsflow.Node, error) {
	result := chainfuncsflow.Node{ID: id}
	node := reader.nodes[id]
	if node == nil {
		return result, nil
	}
	result.Name = node.Name
	result.Position = chainfuncsflow.Position{File: node.FilePath, Line: node.StartLine, Column: node.StartCol}
	if basetypes.IsCallableNodeKind(node.Kind) {
		result.Owner = chainFunction(node)
		return result, nil
	}
	owner, err := reader.ownerAt(ctx, node)
	result.Owner = chainFunction(owner)
	return result, err
}

// bindBoundary represents route and external API nodes at their proven containing body only.
func (reader *chainFactReader) bindBoundary(ctx context.Context, chain *chainfuncsflow.Chain, index int, edge toolscontract.EdgeInfo) error {
	if edge.Kind == basetypes.EdgeRouteToHandler && edge.FrameworkBinding().HasRouteIdentity() {
		binding := edge.FrameworkBinding()
		if binding.TargetCallableID == edge.To && chain.Nodes[index+1].Owner.ID == edge.To {
			chain.Nodes[index].Owner = chain.Nodes[index+1].Owner
		}
		return nil
	}
	if !edge.HasChainPosition() {
		return nil
	}
	site := &basetypes.Node{FilePath: edge.SourceFile, StartLine: edge.Line, EndLine: edge.Line, StartCol: edge.SourceCol, EndCol: edge.SourceCol}
	if edge.CallerCallable != "" {
		caller, exists := reader.nodes[edge.CallerCallable]
		if !exists {
			var err error
			caller, err = reader.service.store.GetNodeContext(ctx, edge.CallerCallable)
			if err != nil {
				return err
			}
			reader.nodes[edge.CallerCallable] = caller
		}
		if caller != nil {
			site.ScopeID = caller.ScopeID
		}
	} else if from := reader.nodes[edge.From]; from != nil && from.FilePath != "" {
		site.ScopeID = from.ScopeID
	} else if to := reader.nodes[edge.To]; to != nil && to.FilePath != "" {
		site.ScopeID = to.ScopeID
	}
	owner, err := reader.ownerAt(ctx, site)
	if err != nil {
		return err
	}
	function := chainFunction(owner)
	if edge.CallerCallable != "" && edge.CallerCallable != function.ID {
		return nil
	}
	if index == 0 && reader.externalCallable(edge.From) && edge.Kind == basetypes.EdgeReturnsTo {
		chain.Nodes[index].Owner = function
		chain.Nodes[index].Position = chainEdgePosition(edge)
	}
	if index == len(chain.Edges)-1 && reader.externalCallable(edge.To) && (edge.Kind == basetypes.EdgeCalls || edge.Kind == basetypes.EdgeArgOf) {
		chain.Nodes[index+1].Owner = function
	}
	return nil
}

// externalCallable requires an actual hydrated external declaration, never a missing graph node.
func (reader *chainFactReader) externalCallable(id string) bool {
	node := reader.nodes[id]
	return node != nil && basetypes.IsCallableNodeKind(node.Kind) && node.FilePath == ""
}

// chainTransition distinguishes concrete function entry from data movement inside a body.
func chainTransition(edge toolscontract.EdgeInfo, from, to chainfuncsflow.Node, nodes map[string]*basetypes.Node) chainfuncsflow.Transition {
	if from.Owner.ID == "" || to.Owner.ID == "" || !edge.HasChainPosition() {
		return ""
	}
	if edge.Kind == basetypes.EdgeRouteToHandler && edge.FrameworkBinding().HasRouteIdentity() && from.Owner.ID == to.Owner.ID {
		return chainfuncsflow.TransitionLocal
	}
	if edge.Kind == basetypes.EdgeCalls || edge.Kind == basetypes.EdgeSpawns {
		transition := chainInvocationTransition(edge)
		if transition == "" {
			return ""
		}
		if target := nodes[edge.To]; target != nil && target.FilePath != "" && basetypes.IsCallableNodeKind(target.Kind) {
			return transition
		}
		if transition == chainfuncsflow.TransitionCall && from.Owner.ID == to.Owner.ID {
			return chainfuncsflow.TransitionLocal
		}
	}
	if edge.Kind == basetypes.EdgeArgOf && from.Owner.ID != to.Owner.ID && edge.CallerCallable == from.Owner.ID {
		return chainfuncsflow.TransitionCall
	}
	if edge.Kind == basetypes.EdgeArgOf && edge.CallerCallable == from.Owner.ID && (edge.CallSiteID != "" || edge.OccurrenceID != "") {
		if target := nodes[edge.To]; target != nil && target.Kind == basetypes.KindParam {
			return chainfuncsflow.TransitionCall
		}
	}
	if edge.Kind == basetypes.EdgeReturnsTo && from.Owner.ID != to.Owner.ID && edge.CallerCallable == to.Owner.ID {
		return chainfuncsflow.TransitionReturn
	}
	if edge.Kind == basetypes.EdgeReturnsTo && edge.CallerCallable == to.Owner.ID && (edge.CallSiteID != "" || edge.OccurrenceID != "") {
		if source := nodes[edge.From]; source != nil && source.FilePath != "" && basetypes.IsCallableNodeKind(source.Kind) {
			return chainfuncsflow.TransitionReturn
		}
	}
	if from.Owner.ID != to.Owner.ID {
		return ""
	}
	switch edge.Kind {
	case basetypes.EdgeValueFlow, basetypes.EdgeReads, basetypes.EdgeWrites, basetypes.EdgeReferences:
		return chainfuncsflow.TransitionLocal
	case basetypes.EdgeArgOf:
		if target := nodes[edge.To]; target != nil && basetypes.IsCallableNodeKind(target.Kind) && target.FilePath == "" {
			return chainfuncsflow.TransitionLocal
		}
	case basetypes.EdgeReturnsTo:
		if source := nodes[edge.From]; source != nil && basetypes.IsCallableNodeKind(source.Kind) && source.FilePath == "" {
			return chainfuncsflow.TransitionLocal
		}
	default:
		return ""
	}
	return ""
}

// chainInvocationTransition reconciles proven goroutine representations without rewriting evidence.
// Other spawn modes remain unknown; synchronous calls never share the asynchronous flow key.
func chainInvocationTransition(edge toolscontract.EdgeInfo) chainfuncsflow.Transition {
	modeValue, hasMode := edge.Meta[basetypes.MetaMode]
	mode, validMode := modeValue.(string)
	usageValue, hasUsage := edge.Meta[basetypes.MetaReturnUsage]
	usage, validUsage := usageValue.(string)
	if hasMode && !validMode || hasUsage && !validUsage {
		return ""
	}
	if edge.Kind == basetypes.EdgeSpawns {
		if mode == basetypes.MetaModeGoroutine && (usage == "" || usage == basetypes.ReturnUsageGoroutine) {
			return chainfuncsflow.TransitionSpawn
		}
		return ""
	}
	if usage == basetypes.ReturnUsageGoroutine {
		if mode == "" || mode == basetypes.MetaModeGoroutine {
			return chainfuncsflow.TransitionSpawn
		}
		return ""
	}
	if mode == basetypes.MetaModeGoroutine {
		return ""
	}
	return chainfuncsflow.TransitionCall
}

// chainEdgePosition retains the original source site without clamping unknown coordinates.
func chainEdgePosition(edge toolscontract.EdgeInfo) chainfuncsflow.Position {
	return chainfuncsflow.Position{File: edge.SourceFile, Line: edge.Line, Column: edge.SourceCol}
}

// chainFunction preserves the exact definition identity, not its display name alone.
func chainFunction(node *basetypes.Node) chainfuncsflow.Function {
	if node == nil || !basetypes.IsCallableNodeKind(node.Kind) {
		return chainfuncsflow.Function{}
	}
	return chainfuncsflow.Function{ID: node.ID, Name: node.QualName, Position: chainfuncsflow.Position{File: node.FilePath, Line: node.StartLine, Column: node.StartCol}}
}
