package queryserv

import (
	"context"
	"fmt"

	"github.com/winezer0/codeindex/graph/graphquery/chainfuncsflow"
	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

// validChainBinding requires an authoritative boundary tied to the actual path endpoints.
func validChainBinding(edge toolscontract.EdgeInfo) bool {
	binding := edge.FrameworkBinding()
	if edge.TraversalDirection != "" && edge.TraversalDirection != toolscontract.FlowDirectionForward ||
		!edge.HasChainPosition() || !binding.Valid() || binding.SourceContractID != edge.From || binding.TargetCallableID != edge.To {
		return false
	}
	if edge.Kind == basetypes.EdgeRouteToHandler {
		return binding.HasRouteIdentity()
	}
	return edge.Kind == basetypes.EdgeFrameworkEntry && binding.RegistrationID != "" && binding.DispatchID != ""
}

// projectDispatches attaches a synthetic method selection to its preceding proven invocation.
// The abstract declaration is not an executed body. Original nodes and evidence remain untouched.
func (reader *chainFactReader) projectDispatches(ctx context.Context, chain *chainfuncsflow.Chain, path toolscontract.GraphPath) error {
	for index, edge := range path.Edges {
		if err := ctx.Err(); err != nil {
			return err
		}
		if index == 0 || !reader.validDispatch(edge, path.Edges[index-1]) {
			continue
		}
		invocation := chain.Edges[index-1].Transition
		if invocation != chainfuncsflow.TransitionCall && invocation != chainfuncsflow.TransitionSpawn {
			continue
		}
		identity, err := edge.EvidenceIdentity()
		if err != nil {
			return err
		}
		chain.Nodes[index].Owner = chain.Nodes[index+1].Owner
		chain.Nodes[index].Position = chainEdgePosition(path.Edges[index-1])
		chain.Edges[index].ProjectionIdentity = fmt.Sprintf("%q:%q", chain.Edges[index-1].Identity, identity)
		chain.Edges[index].Transition = chainfuncsflow.TransitionLocal
	}
	return nil
}

// validDispatch rejects detached, reverse, cross-scope or conflicting synthetic method hops.
func (reader *chainFactReader) validDispatch(edge, previous toolscontract.EdgeInfo) bool {
	if edge.Kind != basetypes.EdgeMethodDispatchTo || edge.Origin != basetypes.OriginASTInferred ||
		edge.TraversalDirection != "" && edge.TraversalDirection != toolscontract.FlowDirectionForward ||
		!previous.HasChainPosition() || previous.To != edge.From ||
		(previous.Kind != basetypes.EdgeCalls && previous.Kind != basetypes.EdgeSpawns) {
		return false
	}
	derived := edge.Meta[basetypes.MetaDerivedFrom]
	if derived != basetypes.EdgeImplements && derived != string(basetypes.EdgeImplements) {
		return false
	}
	if edge.SourceFile != "" || edge.Line != 0 || edge.SourceCol != 0 {
		if chainEdgePosition(edge) != chainEdgePosition(previous) {
			return false
		}
	}
	abstract, concrete, caller := reader.nodes[edge.From], reader.nodes[edge.To], reader.nodes[previous.From]
	return abstract != nil && concrete != nil && caller != nil && abstract.Kind == basetypes.KindMethod &&
		concrete.Kind == basetypes.KindMethod && concrete.FilePath != "" &&
		concrete.ScopeID != "" && concrete.ScopeID == abstract.ScopeID && concrete.ScopeID == caller.ScopeID
}
