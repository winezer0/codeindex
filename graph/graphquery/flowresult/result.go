// Package flowresult normalizes canonical traversal output without adding
// call-path, taint-analysis, or protocol-specific semantics.
package flowresult

import (
	"github.com/winezer0/codeindex/analysiscontract"
	"github.com/winezer0/codeindex/graph/graphquery"
	querypolicy "github.com/winezer0/codeindex/graph/graphquery/policy"
	"github.com/winezer0/parser/basetypes"
)

// PotentialPath preserves a confirmed prefix and its unresolved boundary.
type PotentialPath struct {
	PrefixNodes       []string
	PrefixEdges       []*basetypes.Edge
	BoundaryEdge      *basetypes.Edge
	Status            string
	Confidence        float64
	ResolverReason    string
	CandidateEvidence []basetypes.CandidateEvidence
}

// Gap describes incomplete path evidence without claiming non-reachability.
type Gap struct {
	Nature            analysiscontract.DiagnosticNature
	Diagnostic        *basetypes.StageDiagnostic
	Code              string
	Scope             analysiscontract.GapScope
	From              string
	To                string
	BreakpointNodeID  string
	PrefixNodeIDs     []string
	TargetNodeID      string
	Kind              basetypes.EdgeKind
	Origin            string
	Vias              []string
	EvidenceEdges     []*basetypes.Edge
	CandidateNodeIDs  []string
	CandidateEvidence []basetypes.CandidateEvidence
	BoundaryEdge      *basetypes.Edge
	Confidence        float64
	Truncated         bool
	LowerBound        *int
}

// Result contains profile-neutral normalized path evidence.
type Result struct {
	Paths          []graphquery.Path
	PotentialPaths []PotentialPath
	Gaps           []Gap
	Stats          graphquery.QueryStats
	graphquery.Truncation
	LowerBound *int
}

// Normalize converts one canonical traversal result without reading the graph again.
func Normalize(input graphquery.QueryResult, includeEvidenceEdges bool) Result {
	output := Result{Stats: input.Stats, Truncation: input.Truncation}
	for _, path := range input.Paths {
		if pathEndsAtUnresolved(path) {
			potential, gap := boundaryEvidence(path, includeEvidenceEdges)
			output.PotentialPaths = append(output.PotentialPaths, potential)
			output.Gaps = append(output.Gaps, gap)
			continue
		}
		output.Paths = append(output.Paths, clonePath(path))
	}
	for _, path := range input.BoundaryPaths {
		potential, gap := boundaryEvidence(path, includeEvidenceEdges)
		output.PotentialPaths = append(output.PotentialPaths, potential)
		output.Gaps = append(output.Gaps, gap)
	}
	for _, gap := range input.Gaps {
		scope := gap.Scope
		if scope == "" {
			scope = analysiscontract.GapScopeForEndpoints(gap.From, gap.To)
		}
		output.Gaps = append(output.Gaps, Gap{Nature: analysiscontract.NormalizeDiagnosticNature(gap.Nature, gap.Code, gap.Truncated), Diagnostic: gap.Diagnostic, Code: gap.Code, Scope: scope, From: gap.From, To: gap.To, BreakpointNodeID: gap.BreakpointNodeID, PrefixNodeIDs: append([]string(nil), gap.PrefixNodeIDs...), BoundaryEdge: gap.BoundaryEdge, Kind: gap.Kind, Truncated: gap.Truncated, LowerBound: optionalInt(gap.LowerBound)})
	}
	if len(output.Paths) > 0 {
		value := len(output.Paths[0].Edges)
		output.LowerBound = &value
	}
	return output
}

func clonePath(path graphquery.Path) graphquery.Path {
	path.Nodes = append([]string(nil), path.Nodes...)
	path.Edges = append([]*basetypes.Edge(nil), path.Edges...)
	path.RelationContexts = append([]graphquery.RelationContext(nil), path.RelationContexts...)
	return path
}

func pathEndsAtUnresolved(path graphquery.Path) bool {
	return len(path.Edges) > 0 && path.Edges[len(path.Edges)-1] != nil && basetypes.IsUnresolvedTarget(path.Edges[len(path.Edges)-1].To)
}

func boundaryEvidence(path graphquery.Path, includeEvidence bool) (PotentialPath, Gap) {
	edge := path.Edges[len(path.Edges)-1]
	evidence := []*basetypes.Edge(nil)
	if includeEvidence {
		evidence = []*basetypes.Edge{edge}
	}
	confidence := BoundaryConfidence(edge)
	potential := PotentialPath{PrefixNodes: append([]string(nil), path.Nodes[:len(path.Nodes)-1]...), PrefixEdges: append([]*basetypes.Edge(nil), path.Edges[:len(path.Edges)-1]...), BoundaryEdge: edge, Status: string(querypolicy.StateUnresolved), Confidence: confidence, ResolverReason: edgeMetaString(edge, basetypes.MetaResolverReason), CandidateEvidence: candidateEvidence(edge)}
	gap := Gap{Code: "unresolved_symbol", Scope: analysiscontract.GapScopeQuery, From: edge.From, To: edge.To, BreakpointNodeID: edge.From, Kind: edge.Kind, Origin: edge.Origin, Vias: append([]string(nil), edge.Vias...), EvidenceEdges: evidence, CandidateNodeIDs: candidateIDs(edge), CandidateEvidence: candidateEvidence(edge), BoundaryEdge: edge, Confidence: confidence}
	return potential, gap
}

func optionalInt(value int) *int {
	if value <= 0 {
		return nil
	}
	return &value
}
