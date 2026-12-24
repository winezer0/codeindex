package callpath

import (
	"github.com/winezer0/codeindex/graph/graphquery"
	querypolicy "github.com/winezer0/codeindex/graph/graphquery/policy"
	"github.com/winezer0/codeindex/graph/graphquery/traverse"
	"github.com/winezer0/parser/basetypes"
)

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
	return EdgeRef{From: edge.From, To: edge.To, Kind: edge.Kind, FilePath: edge.SourceFile, Line: edge.Line, SourceCol: edge.SourceCol, ArgCount: argCount, Alias: edge.Alias}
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
