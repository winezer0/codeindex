package toolscontract

import (
	"context"

	"github.com/winezer0/codeindex/graph/graphquery/chaindedup"
	"github.com/winezer0/codeindex/graph/graphquery/chainfuncsflow"
	"github.com/winezer0/parser/basetypes"
)

// ChainFactsQueryName identifies snapshot-bound chain fact queries.
const ChainFactsQueryName = "query_chain_facts"

// ChainFactsRequest binds an original query path to its expected snapshot when known.
type ChainFactsRequest struct {
	Path                     GraphPath `json:"path"`
	ExpectedSnapshotIdentity string    `json:"expected_snapshot_identity,omitempty"`
	IncludeCoverage          bool      `json:"include_coverage,omitempty"`
}

// ChainFactsResult contains detached projection facts, never a replacement evidence path.
type ChainFactsResult struct {
	Chain             chainfuncsflow.Chain             `json:"chain"`
	SnapshotIdentity  string                           `json:"snapshot_identity"`
	ProjectionFailure chainfuncsflow.ProjectionFailure `json:"projection_failure,omitempty"`
	MissingNodeIDs    []string                         `json:"missing_node_ids,omitempty"`
	CoverageRelations []chaindedup.Relation            `json:"coverage_relations,omitempty"`
}

// PathCoverageRelations preserves occurrence semantics and compares provenance separately.
func PathCoverageRelations(path GraphPath) []chaindedup.Relation {
	result := make([]chaindedup.Relation, len(path.Edges))
	for i, edge := range path.Edges {
		result[i] = chaindedup.Relation{Identity: edge.OccurrenceCoverageIdentity(), Origin: edge.Origin, State: edge.ResolutionState}
	}
	return result
}

// HasAsyncInvocation reports whether a path can require indexed asynchronous occurrence reconciliation.
func (path GraphPath) HasAsyncInvocation() bool {
	for _, edge := range path.Edges {
		if edge.InvocationTransition() == chainfuncsflow.TransitionSpawn {
			return true
		}
	}
	return false
}

// ChainFactsService exposes optional chain projection without enlarging unrelated query ports.
type ChainFactsService interface {
	QueryChainFacts(context.Context, ChainFactsRequest) (ChainFactsResult, error)
}

// ChainFromPath provides exact occurrence facts even when function ownership is unavailable.
// It does not infer ownership, names or evidence strength from opaque node IDs.
func ChainFromPath(path GraphPath) (chainfuncsflow.Chain, error) {
	if _, err := EvidencePathID(path); err != nil {
		return chainfuncsflow.Chain{}, err
	}
	chain := chainfuncsflow.Chain{EndpointAPI: path.NodeIDs[len(path.NodeIDs)-1], Nodes: make([]chainfuncsflow.Node, len(path.NodeIDs)), Edges: make([]chainfuncsflow.Edge, len(path.Edges))}
	for index, id := range path.NodeIDs {
		chain.Nodes[index].ID = id
	}
	for index, edge := range path.Edges {
		identity, err := edge.EvidenceIdentity()
		if err != nil {
			return chainfuncsflow.Chain{}, err
		}
		if !edge.HasChainPosition() {
			identity = ""
		}
		chain.Edges[index].Identity = identity
		position := chainfuncsflow.Position{File: edge.SourceFile, Line: edge.Line, Column: edge.SourceCol}
		chain.Nodes[index].Position = position
		if index == len(path.Edges)-1 {
			chain.Nodes[index+1].Position = position
		}
	}
	if path.Truncated {
		return chainfuncsflow.Chain{}, nil
	}
	return chain, nil
}

// HasChainPosition validates occurrence coordinates or a complete authoritative route binding.
func (edge EdgeInfo) HasChainPosition() bool {
	if edge.TraversalDirection == FlowDirectionReverse {
		return false
	}
	if edge.Kind == basetypes.EdgeRouteToHandler {
		return edge.FrameworkBinding().HasRouteIdentity()
	}
	return edge.SourceFile != "" && edge.Line > 0 && edge.SourceCol > 0 &&
		(edge.TraversalDirection == "" || edge.TraversalDirection == FlowDirectionForward)
}
