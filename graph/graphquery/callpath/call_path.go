package callpath

import (
	"context"

	"github.com/winezer0/codeindex/graph/graphquery"
	querypolicy "github.com/winezer0/codeindex/graph/graphquery/policy"
	"github.com/winezer0/codeindex/graph/graphquery/traverse"
	"github.com/winezer0/parser/basetypes"
)

// Tracer enriches canonical QueryContext results with call-path evidence DTOs.
type Tracer struct{ query graphquery.TraversalQuery }

// NewTracer creates a result enhancer over the canonical traversal query.
func NewTracer(query graphquery.TraversalQuery) *Tracer { return &Tracer{query: query} }

// Trace executes one canonical query and enriches its result.
func (t *Tracer) Trace(ctx context.Context, sourceID, targetID string, policy querypolicy.Policy) (CallPathResult, error) {
	if t == nil || t.query == nil {
		return CallPathResult{}, nil
	}
	policy = callPolicy(policy)
	result, err := t.query.QueryContext(ctx, graphquery.QueryRequest{
		Starts: []string{sourceID}, Targets: []string{targetID}, Direction: querypolicy.DirectionBidirectional, Policy: policy,
	})
	if err != nil {
		return CallPathResult{}, err
	}
	return Enhance(result, targetID, policy), nil
}

// TraceToTargets executes one canonical query for the complete target set.
func (t *Tracer) TraceToTargets(ctx context.Context, sourceID string, targetIDs []string, policy querypolicy.Policy) (MultiTargetCallPathResult, error) {
	output := MultiTargetCallPathResult{Paths: make(map[string][]CallPath)}
	if t == nil || t.query == nil || sourceID == "" {
		return output, nil
	}
	policy = callPolicy(policy)
	if len(targetIDs) > 1 {
		policy.Budget.MaxPaths *= len(targetIDs)
	}
	result, err := t.query.QueryContext(ctx, graphquery.QueryRequest{
		Starts: []string{sourceID}, Targets: append([]string(nil), targetIDs...), Direction: querypolicy.DirectionForward, Policy: policy,
	})
	if err != nil {
		return output, err
	}
	enriched := Enhance(result, "", policy)
	for _, path := range enriched.Paths {
		if len(path.Nodes) > 0 {
			target := path.Nodes[len(path.Nodes)-1]
			output.Paths[target] = append(output.Paths[target], path)
		}
	}
	output.PotentialPaths, output.Gaps = enriched.PotentialPaths, enriched.Gaps
	output.Stats, output.Truncated = enriched.Stats, enriched.Truncated
	return output, nil
}

// Enhance converts one canonical query result without reading the graph again.
func Enhance(result graphquery.QueryResult, targetID string, policy querypolicy.Policy) CallPathResult {
	output := CallPathResult{Stats: result.Stats, Truncation: result.Truncation}
	for _, path := range result.Paths {
		if pathEndsAtUnresolved(path) {
			potential, gap := boundaryEvidence(path, targetID, policy.IncludeEvidenceEdges)
			output.PotentialPaths = append(output.PotentialPaths, potential)
			output.Gaps = append(output.Gaps, gap)
			continue
		}
		output.Paths = append(output.Paths, callPathOf(path))
	}
	for _, path := range result.BoundaryPaths {
		potential, gap := boundaryEvidence(path, targetID, policy.IncludeEvidenceEdges)
		output.PotentialPaths = append(output.PotentialPaths, potential)
		output.Gaps = append(output.Gaps, gap)
	}
	for _, gap := range result.Gaps {
		output.Gaps = append(output.Gaps, CallPathGap{Code: gap.Code, From: gap.From, To: gap.To, BreakpointNodeID: gap.From, TargetNodeID: targetID, Kind: gap.Kind, Truncated: gap.Truncated, LowerBound: optionalInt(gap.LowerBound)})
	}
	if len(output.Paths) > 0 {
		value := len(output.Paths[0].Edges)
		output.LowerBound = &value
	}
	return output
}

func pathEndsAtUnresolved(path graphquery.Path) bool {
	if len(path.Edges) == 0 {
		return false
	}
	edge := path.Edges[len(path.Edges)-1]
	return edge != nil && basetypes.IsUnresolvedTarget(edge.To)
}

func callPolicy(policy querypolicy.Policy) querypolicy.Policy {
	if policy.Profile == "" {
		policy.Profile = basetypes.FlowCall
	}
	policy.ReturnMode = querypolicy.ReturnTopPaths
	return querypolicy.Normalize(policy)
}

func callPathOf(path graphquery.Path) CallPath {
	return CallPath{Nodes: append([]string(nil), path.Nodes...), Edges: append([]*basetypes.Edge(nil), path.Edges...), RelationContexts: append([]graphquery.RelationContext(nil), path.RelationContexts...), Confidence: path.Confidence, State: path.State}
}

func boundaryEvidence(path graphquery.Path, targetID string, includeEvidence bool) (PotentialPath, CallPathGap) {
	edge := path.Edges[len(path.Edges)-1]
	evidence := []*basetypes.Edge(nil)
	if includeEvidence {
		evidence = []*basetypes.Edge{edge}
	}
	confidence := CallPathBoundaryConfidence(edge)
	potential := PotentialPath{PrefixNodes: append([]string(nil), path.Nodes[:len(path.Nodes)-1]...), PrefixEdges: append([]*basetypes.Edge(nil), path.Edges[:len(path.Edges)-1]...), BoundaryEdge: edge, BoundaryRef: edgeRefOf(edge), Status: string(querypolicy.StateUnresolved), Confidence: confidence, ResolverReason: resolverReason(edge), CandidateEvidence: traverse.CandidateEvidenceFromEdge(edge)}
	gap := CallPathGap{Code: "unresolved_symbol", From: edge.From, To: edge.To, BreakpointNodeID: edge.From, TargetNodeID: targetID, Kind: edge.Kind, Origin: edge.Origin, Vias: append([]string(nil), edge.Vias...), EvidenceEdges: evidence, CandidateNodeIDs: traverse.CandidateNodeIDsFromEdge(edge), CandidateEvidence: traverse.CandidateEvidenceFromEdge(edge), BoundaryEdge: edge, Confidence: confidence}
	return potential, gap
}

func edgeRefOf(edge *basetypes.Edge) EdgeRef {
	if edge == nil {
		return EdgeRef{}
	}
	argCount := ""
	if edge.ArgCount != nil {
		argCount = edge.ArgCount.String()
	}
	return EdgeRef{From: edge.From, To: edge.To, Kind: edge.Kind, FilePath: edge.SourceFile, Line: edge.Line, ArgCount: argCount, Alias: edge.Alias}
}

func resolverReason(edge *basetypes.Edge) string {
	if edge == nil || edge.Meta == nil {
		return ""
	}
	value, _ := edge.Meta[basetypes.MetaResolverReason].(string)
	return value
}

func optionalInt(value int) *int {
	if value <= 0 {
		return nil
	}
	return &value
}
