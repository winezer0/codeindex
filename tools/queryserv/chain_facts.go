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
	// Projection does not consume path IDs, confidence, classification or display metadata.
	// Keep full edge evidence, truncation and the explicit snapshot precondition in the key.
	key := toolscontract.ChainFactsRequest{ExpectedSnapshotIdentity: request.ExpectedSnapshotIdentity,
		Path: toolscontract.GraphPath{NodeIDs: request.Path.NodeIDs, Edges: request.Path.Edges, Truncated: request.Path.Truncated}}
	result, _, err := CachedQuery(ctx, s, toolscontract.ChainFactsQueryName, key, func() (toolscontract.ChainFactsResult, error) {
		return s.queryChainFacts(ctx, request.Path, identity)
	})
	return result, err
}

// queryChainFacts resolves facts after the canonical native cache misses.
func (s *Service) queryChainFacts(ctx context.Context, path toolscontract.GraphPath, identity string) (toolscontract.ChainFactsResult, error) {
	chain, err := toolscontract.ChainFromPath(path)
	if err != nil {
		return toolscontract.ChainFactsResult{}, err
	}
	if path.Truncated {
		return toolscontract.ChainFactsResult{SnapshotIdentity: identity, ProjectionFailure: chainfuncsflow.FailureTruncated}, nil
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
		// Keep occurrence coordinates separate from the owning definition's position.
		// A non-callable source retains its own origin, not its first consumer's site.
		if index != 0 || reader.nodes[id] == nil || basetypes.IsCallableNodeKind(reader.nodes[id].Kind) {
			node.Position = chain.Nodes[index].Position
		}
		chain.Nodes[index] = node
	}
	boundaries := make([]bool, len(path.Edges))
	for index, edge := range path.Edges {
		valid, err := reader.bindBoundary(ctx, &chain, index, edge)
		if err != nil {
			return toolscontract.ChainFactsResult{}, err
		}
		boundaries[index] = valid
	}
	for index, edge := range path.Edges {
		if boundaries[index] {
			chain.Edges[index].Transition = chainTransition(edge, chain.Nodes[index], chain.Nodes[index+1], reader.nodes)
		}
	}
	if err := reader.projectDispatches(ctx, &chain, path); err != nil {
		return toolscontract.ChainFactsResult{}, err
	}
	result := toolscontract.ChainFactsResult{Chain: chain, SnapshotIdentity: identity, ProjectionFailure: chain.ProjectionFailure()}
	for _, id := range path.NodeIDs {
		if nodes[id] == nil {
			result.MissingNodeIDs = append(result.MissingNodeIDs, id)
		}
	}
	if len(result.MissingNodeIDs) > 0 {
		result.ProjectionFailure = chainfuncsflow.FailureNodeMissing
	}
	return result, ctx.Err()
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
func (reader *chainFactReader) bindBoundary(ctx context.Context, chain *chainfuncsflow.Chain, index int, edge toolscontract.EdgeInfo) (bool, error) {
	if edge.Kind == basetypes.EdgeRouteToHandler || edge.Kind == basetypes.EdgeFrameworkEntry {
		source, target := reader.nodes[edge.From], reader.nodes[edge.To]
		if source != nil && target != nil && source.ScopeID != "" && source.ScopeID == target.ScopeID &&
			validChainBinding(edge) && chain.Nodes[index+1].Owner.ID == edge.To {
			chain.Nodes[index].Owner = chain.Nodes[index+1].Owner
			return true, nil
		}
		return false, nil
	}
	if !edge.HasChainPosition() {
		return false, nil
	}
	site := &basetypes.Node{FilePath: edge.SourceFile, StartLine: edge.Line, EndLine: edge.Line, StartCol: edge.SourceCol, EndCol: edge.SourceCol}
	if edge.CallerCallable != "" {
		caller, exists := reader.nodes[edge.CallerCallable]
		if !exists {
			var err error
			caller, err = reader.service.store.GetNodeContext(ctx, edge.CallerCallable)
			if err != nil {
				return false, err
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
	owner, err := reader.callsiteOwner(ctx, site, edge)
	if err != nil {
		return false, err
	}
	function := chainFunction(owner)
	if function.ID == "" || edge.CallerCallable != "" && edge.CallerCallable != function.ID {
		return false, nil
	}
	if reader.externalCallable(edge.From) && edge.Kind == basetypes.EdgeReturnsTo {
		if !bindExternalOwner(&chain.Nodes[index], function) {
			return false, nil
		}
		chain.Nodes[index].Position = chainEdgePosition(edge)
	}
	if reader.externalCallable(edge.To) && (edge.Kind == basetypes.EdgeCalls || edge.Kind == basetypes.EdgeArgOf) {
		if !bindExternalOwner(&chain.Nodes[index+1], function) {
			return false, nil
		}
	}
	if edge.Kind == basetypes.EdgeCalls || edge.Kind == basetypes.EdgeSpawns {
		return chain.Nodes[index].Owner.ID == function.ID, nil
	}
	return true, nil
}

// bindExternalOwner rejects incompatible callsite owners instead of overwriting earlier evidence.
func bindExternalOwner(node *chainfuncsflow.Node, function chainfuncsflow.Function) bool {
	if node.Owner.Position.File != "" && node.Owner.ID != function.ID {
		return false
	}
	node.Owner = function
	return true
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
	if (edge.Kind == basetypes.EdgeRouteToHandler || edge.Kind == basetypes.EdgeFrameworkEntry) && validChainBinding(edge) && from.Owner.ID == to.Owner.ID {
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
