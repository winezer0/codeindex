package graphquery

import (
	"encoding/hex"
	"encoding/json"
	"slices"

	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/modelutils/graphcopy"

	"github.com/winezer0/parser/contenthash"
)

// FactOriginEnriched identifies query-only facts, distinct from persisted index facts.
const FactOriginEnriched = "enriched_facts"

// EnrichedFactSet carries immutable facts belonging to one base analysis revision.
type EnrichedFactSet struct {
	Revision string
	// CandidateKey scopes producer gaps; an empty key denotes query-wide gaps.
	CandidateKey string
	Origin       string
	GapCodes     []string
	Nodes        []*basetypes.Node
	Edges        []*basetypes.Edge
}

// EnrichedFactIdentity hashes the complete overlay, including diagnostics and source evidence.
func EnrichedFactIdentity(facts *EnrichedFactSet) (string, error) {
	payload, err := json.Marshal(facts)
	if err != nil {
		return "", err
	}
	digest := contenthash.Sum256(payload)
	return hex.EncodeToString(digest[:]), nil
}

// CloneEnrichedFactSet detaches all mutable graph evidence before publication or borrowing.
func CloneEnrichedFactSet(input *EnrichedFactSet) *EnrichedFactSet {
	if input == nil {
		return nil
	}
	output := *input
	output.GapCodes = append([]string(nil), input.GapCodes...)
	output.Nodes = make([]*basetypes.Node, len(input.Nodes))
	for index, node := range input.Nodes {
		output.Nodes[index] = cloneEnrichedNode(node)
	}
	output.Edges = make([]*basetypes.Edge, len(input.Edges))
	for index, edge := range input.Edges {
		output.Edges[index] = graphcopy.CloneEdge(edge)
	}
	return &output
}

// cloneEnrichedNode copies arity, access grants and parser-owned evidence.
func cloneEnrichedNode(node *basetypes.Node) *basetypes.Node {
	if node == nil {
		return nil
	}
	cloned := *node
	cloned.Meta = graphcopy.CloneMeta(node.Meta)
	if node.ArgCount != nil {
		arity := *node.ArgCount
		if node.ArgCount.Max != nil {
			maximum := *node.ArgCount.Max
			arity.Max = &maximum
		}
		cloned.ArgCount = &arity
	}
	cloned.AccessScopes = slices.Clone(node.AccessScopes)
	for index := range cloned.AccessScopes {
		cloned.AccessScopes[index].Grants = slices.Clone(node.AccessScopes[index].Grants)
	}
	return &cloned
}
