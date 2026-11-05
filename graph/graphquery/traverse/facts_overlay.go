package traverse

import (
	"context"
	"fmt"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/graph/graphquery"
	querypolicy "github.com/winezer0/codeindex/graph/graphquery/policy"
	"github.com/winezer0/parser/basetypes"
)

type QueryRequest = graphquery.QueryRequest
type Path = graphquery.Path
type QueryResult = graphquery.QueryResult
type QueryGap = graphquery.QueryGap
type RelationContext = graphquery.RelationContext
type QueryDiagnostic = graphquery.QueryDiagnostic
type QueryStats = graphquery.QueryStats
type RelationQueryRequest = graphquery.RelationQueryRequest
type RelationQueryResult = graphquery.RelationQueryResult
type NodeScope = graphquery.NodeScope
type ContextProjector = graphquery.ContextProjector
type Truncation = graphquery.Truncation

type Policy = querypolicy.Policy
type Budget = querypolicy.Budget
type Direction = querypolicy.Direction
type ReturnMode = querypolicy.ReturnMode
type ProjectionMode = querypolicy.ProjectionMode
type ResolutionState = querypolicy.ResolutionState
type ConfidenceFilter = querypolicy.ConfidenceFilter

const (
	// FactOriginBase identifies facts read from the immutable persisted graph.
	FactOriginBase = "base_facts"
	// FactOriginEnriched identifies facts supplied for one query session.
	FactOriginEnriched = "enriched_facts"
)

// EnrichedFactSet contains bounded query-time facts without mutating a graph backend.
type EnrichedFactSet struct {
	Revision     string
	CandidateKey string
	Origin       string
	GapCodes     []string
	Nodes        []*basetypes.Node
	Edges        []*basetypes.Edge
}

// NewGraphViewWithFacts creates a view that merges immutable base facts with
// query-time enriched facts. Base facts win on the same logical edge identity.
func NewGraphViewWithFacts(reader graph_store.ContextQueryReader, facts EnrichedFactSet, projectors ...ContextProjector) (*GraphView, error) {
	if reader == nil {
		return nil, graph_store.ErrContextReaderUnavailable
	}
	overlay, err := newFactsOverlayReader(reader, facts)
	if err != nil {
		return nil, err
	}
	return newContextGraphView(overlay, projectors...), nil
}

type factsOverlayReader struct {
	base     graph_store.ContextQueryReader
	fullBase graph_store.ContextReader
	byID     map[string]*basetypes.Node
	out      map[string][]*basetypes.Edge
	in       map[string][]*basetypes.Edge
	allNodes []*basetypes.Node
	allEdges []*basetypes.Edge
	gapCodes []string
}

func newFactsOverlayReader(base graph_store.ContextQueryReader, facts EnrichedFactSet) (*factsOverlayReader, error) {
	if base == nil {
		return nil, graph_store.ErrContextReaderUnavailable
	}
	if facts.Origin == "" {
		facts.Origin = FactOriginEnriched
	}
	if facts.Origin != FactOriginEnriched {
		return nil, fmt.Errorf("graph facts overlay: invalid origin %q", facts.Origin)
	}
	fullBase, _ := base.(graph_store.ContextReader)
	r := &factsOverlayReader{base: base, fullBase: fullBase, byID: make(map[string]*basetypes.Node), out: make(map[string][]*basetypes.Edge), in: make(map[string][]*basetypes.Edge)}
	r.gapCodes = uniqueStrings(facts.GapCodes)
	positions := make(map[string]int, len(facts.Nodes))
	for _, node := range facts.Nodes {
		if node == nil || node.ID == "" {
			continue
		}
		if existing, exists := r.byID[node.ID]; exists {
			merged, err := mergeOverlayNode(existing, node)
			if err != nil {
				return nil, err
			}
			r.byID[node.ID] = merged
			r.allNodes[positions[node.ID]] = merged
		} else {
			clone := *node
			r.byID[node.ID] = &clone
			positions[node.ID] = len(r.allNodes)
			r.allNodes = append(r.allNodes, &clone)
		}
	}
	seen := make(map[string]*basetypes.Edge)
	for _, edge := range facts.Edges {
		if edge == nil || edge.From == "" || edge.To == "" {
			continue
		}
		clone := cloneOverlayEdge(edge, facts)
		key := overlayEdgeKey(clone)
		if existing := seen[key]; existing != nil {
			if candidate, _ := clone.Meta[basetypes.MetaCandidate].(bool); candidate {
				existing.Meta[basetypes.MetaCandidate] = true
			}
			continue
		}
		seen[key] = clone
		r.out[clone.From] = append(r.out[clone.From], clone)
		r.in[clone.To] = append(r.in[clone.To], clone)
		r.allEdges = append(r.allEdges, clone)
	}
	return r, nil
}

func cloneOverlayEdge(edge *basetypes.Edge, facts EnrichedFactSet) *basetypes.Edge {
	clone := *edge
	clone.Meta = cloneMeta(edge.Meta)
	clone.Meta[basetypes.MetaFactOrigin] = facts.Origin
	if facts.Revision != "" {
		clone.Meta[basetypes.MetaAnalysisRevision] = facts.Revision
	}
	return &clone
}

func cloneMeta(meta map[string]any) map[string]any {
	clone := make(map[string]any, len(meta)+1)
	for key, value := range meta {
		clone[key] = value
	}
	return clone
}

func overlayEdgeKey(edge *basetypes.Edge) string {
	return basetypes.EdgeOverlayIdentity(edge)
}

func (r *factsOverlayReader) GetNodeContext(ctx context.Context, id string) (*basetypes.Node, error) {
	node, err := r.base.GetNodeContext(ctx, id)
	if err != nil {
		return nil, err
	}
	return mergeOverlayNode(node, r.byID[id])
}

func (r *factsOverlayReader) GetNodesByIDsContext(ctx context.Context, ids []string) (map[string]*basetypes.Node, error) {
	result, err := r.base.GetNodesByIDsContext(ctx, ids)
	if err != nil {
		return nil, err
	}
	if result == nil {
		result = make(map[string]*basetypes.Node)
	}
	for _, id := range ids {
		merged, err := mergeOverlayNode(result[id], r.byID[id])
		if err != nil {
			return nil, err
		}
		if merged != nil {
			result[id] = merged
		}
	}
	return result, nil
}

func (r *factsOverlayReader) AllNodesContext(ctx context.Context) ([]*basetypes.Node, error) {
	base, err := r.base.AllNodesContext(ctx)
	if err != nil {
		return nil, err
	}
	return mergeOverlayNodes(base, r.allNodes)
}

func (r *factsOverlayReader) AllEdgesContext(ctx context.Context) ([]*basetypes.Edge, error) {
	base, err := graph_store.ReadAllEdgesStrict(ctx, r.base)
	if err != nil {
		return nil, err
	}
	return mergeOverlayEdges(base, r.allEdges), nil
}

func (r *factsOverlayReader) GetOutEdgesContext(ctx context.Context, id string) ([]*basetypes.Edge, error) {
	base, err := graph_store.ReadOutEdgesStrict(ctx, r.base, id)
	if err != nil {
		return nil, err
	}
	return mergeOverlayEdges(base, r.out[id]), nil
}

func (r *factsOverlayReader) GetInEdgesContext(ctx context.Context, id string) ([]*basetypes.Edge, error) {
	base, err := graph_store.ReadInEdgesStrict(ctx, r.base, id)
	if err != nil {
		return nil, err
	}
	return mergeOverlayEdges(base, r.in[id]), nil
}

func (r *factsOverlayReader) GetOutEdgesByNodeIDsContext(ctx context.Context, ids []string) (map[string][]*basetypes.Edge, error) {
	result, err := graph_store.ReadOutEdgesByNodeIDsStrict(ctx, r.base, ids)
	if err != nil {
		return nil, err
	}
	for _, id := range ids {
		result[id] = mergeOverlayEdges(result[id], r.out[id])
	}
	return result, nil
}

func (r *factsOverlayReader) GetInEdgesByNodeIDsContext(ctx context.Context, ids []string) (map[string][]*basetypes.Edge, error) {
	result, err := graph_store.ReadInEdgesByNodeIDsStrict(ctx, r.base, ids)
	if err != nil {
		return nil, err
	}
	for _, id := range ids {
		result[id] = mergeOverlayEdges(result[id], r.in[id])
	}
	return result, nil
}

func mergeOverlayNodes(base, extra []*basetypes.Node) ([]*basetypes.Node, error) {
	result := append([]*basetypes.Node(nil), base...)
	seen := make(map[string]int, len(result))
	for i, node := range result {
		if node != nil {
			seen[node.ID] = i
		}
	}
	for _, node := range extra {
		if node != nil {
			if i, exists := seen[node.ID]; exists {
				merged, err := mergeOverlayNode(result[i], node)
				if err != nil {
					return nil, err
				}
				result[i] = merged
			} else {
				seen[node.ID] = len(result)
				result = append(result, node)
			}
		}
	}
	return result, nil
}

// mergeOverlayNode preserves base identity and combines only completeness evidence without mutating either input.
func mergeOverlayNode(base, extra *basetypes.Node) (*basetypes.Node, error) {
	if base == nil {
		return extra, nil
	}
	if extra == nil {
		return base, nil
	}
	diagnostics, err := basetypes.ValueFlowDiagnostics(extra)
	if err != nil {
		return nil, err
	}
	codes := basetypes.ValueFlowGapCodes(extra)
	if len(diagnostics) == 0 && len(codes) == 0 {
		return base, nil
	}
	clone := *base
	clone.Meta = cloneMeta(base.Meta)
	for _, diagnostic := range diagnostics {
		if err := basetypes.AddValueFlowDiagnostic(&clone, diagnostic); err != nil {
			return nil, err
		}
	}
	clone.Meta[basetypes.MetaValueFlowGaps] = uniqueStrings(append(basetypes.ValueFlowGapCodes(&clone), codes...))
	return &clone, nil
}

func mergeOverlayEdges(base, extra []*basetypes.Edge) []*basetypes.Edge {
	result := append([]*basetypes.Edge(nil), base...)
	baseByStructural := make(map[string][]*basetypes.Edge, len(result))
	seenExtra := make(map[string]int, len(extra))
	for _, edge := range result {
		if edge != nil {
			key := basetypes.EdgeStructuralIdentity(edge)
			baseByStructural[key] = append(baseByStructural[key], edge)
		}
	}
	for _, edge := range extra {
		if edge == nil {
			continue
		}
		structural := basetypes.EdgeStructuralIdentity(edge)
		conflict := false
		for _, baseEdge := range baseByStructural[structural] {
			if basetypes.EdgeOverlayConflict(baseEdge, edge) {
				// A less precise observation must not be discarded in favour of a
				// structurally identical unmarked edge.
				if candidate, _ := edge.Meta[basetypes.MetaCandidate].(bool); candidate {
					for i, existing := range result {
						if existing == baseEdge {
							clone := *existing
							clone.Meta = cloneMeta(existing.Meta)
							clone.Meta[basetypes.MetaCandidate] = true
							result[i] = &clone
							break
						}
					}
				}
				conflict = true
				break
			}
		}
		if conflict {
			continue
		}
		key := basetypes.EdgeOverlayIdentity(edge)
		if index, exists := seenExtra[key]; exists {
			if candidate, _ := edge.Meta[basetypes.MetaCandidate].(bool); candidate {
				clone := *result[index]
				clone.Meta = cloneMeta(result[index].Meta)
				clone.Meta[basetypes.MetaCandidate] = true
				result[index] = &clone
			}
		} else {
			seenExtra[key] = len(result)
			result = append(result, edge)
		}
	}
	return result
}

var _ graph_store.ContextQueryReader = (*factsOverlayReader)(nil)
var _ graph_store.ContextReader = (*factsOverlayReader)(nil)
