package flowquery

import (
	"context"

	"github.com/winezer0/codeindex/analysiscontract"
	"github.com/winezer0/codeindex/graph/graphquery"
	"github.com/winezer0/codeindex/graph/graphquery/flowresult"
	querypolicy "github.com/winezer0/codeindex/graph/graphquery/policy"
	"github.com/winezer0/codeindex/graph/graphquery/traverse"
	toolscontract "github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

const truncationScanBudget = "scan_budget"

func (s *Service) project(ctx context.Context, req toolscontract.FlowPathRequest, policy querypolicy.Policy, revision analysiscontract.Revision, existing map[string]bool, traced flowresult.Result, filter toolscontract.ScopeFilter) (toolscontract.FlowPathResult, error) {
	result := toolscontract.FlowPathResult{
		Profile: req.Profile, Budget: projectBudget(policy.Budget), AnalysisRevision: revision,
		Stats: projectStats(traced.Stats), ScannedNodes: traced.Stats.VisitedStates,
		ScannedEdges: traced.Stats.TraversedEdges, Truncated: traced.Truncated, LowerBound: traced.LowerBound,
	}
	if len(traced.Stats.TruncationReasons) > 0 {
		result.TruncationReason = traced.Stats.TruncationReasons[len(traced.Stats.TruncationReasons)-1]
		if result.TruncationReason == graphquery.TruncationMaxEdges {
			result.TruncationReason = truncationScanBudget
		}
	}
	for _, path := range traced.Paths {
		matched, err := s.pathMatchesScope(ctx, path.Nodes, filter)
		if err != nil {
			return toolscontract.FlowPathResult{}, err
		}
		if !matched {
			continue
		}
		converted := toolscontract.GraphPath{NodeIDs: append([]string(nil), path.Nodes...), Confidence: path.Confidence, State: string(path.State), LowerBound: traced.LowerBound}
		for _, edge := range path.Edges {
			converted.Edges = append(converted.Edges, edgeInfo(edge))
			converted.Explanations = append(converted.Explanations, edgeDescription(edge.Kind))
		}
		result.Paths = append(result.Paths, converted)
	}
	for _, path := range traced.PotentialPaths {
		matched, err := s.pathMatchesScope(ctx, scopeRelevantIDs(path.PrefixNodes, path.BoundaryEdge), filter)
		if err != nil {
			return toolscontract.FlowPathResult{}, err
		}
		if !matched {
			continue
		}
		converted := toolscontract.PotentialPath{PrefixNodes: append([]string(nil), path.PrefixNodes...), Status: path.Status, Confidence: path.Confidence, ResolverReason: path.ResolverReason, CandidateEvidence: append([]basetypes.CandidateEvidence(nil), path.CandidateEvidence...), BoundaryRef: boundaryRef(path.BoundaryEdge)}
		for _, edge := range path.PrefixEdges {
			converted.PrefixEdges = append(converted.PrefixEdges, edgeInfo(edge))
		}
		if path.BoundaryEdge != nil {
			boundary := edgeInfo(path.BoundaryEdge)
			converted.BoundaryEdge = &boundary
		}
		result.PotentialPaths = append(result.PotentialPaths, converted)
	}
	for _, gap := range traced.Gaps {
		matched, err := s.pathMatchesScope(ctx, gapScopeIDs(gap), filter)
		if err != nil {
			return toolscontract.FlowPathResult{}, err
		}
		if !matched {
			continue
		}
		result.Gaps = append(result.Gaps, gapInfo(gap))
	}
	result.Pairs = pairResults(req.SourceIDs, req.TargetIDs, existing, result)
	return result, nil
}

func scopeRelevantIDs(prefix []string, boundary *basetypes.Edge) []string {
	result := append([]string(nil), prefix...)
	if boundary != nil {
		if boundary.From != "" {
			result = append(result, boundary.From)
		}
		if boundary.To != "" && !basetypes.IsUnresolvedTarget(boundary.To) {
			result = append(result, boundary.To)
		}
	}
	return result
}

func gapScopeIDs(gap flowresult.Gap) []string {
	values := []string{gap.From, gap.BreakpointNodeID, gap.TargetNodeID}
	if gap.To != "" && !basetypes.IsUnresolvedTarget(gap.To) {
		values = append(values, gap.To)
	}
	result := values[:0]
	for _, value := range values {
		if value != "" {
			result = append(result, value)
		}
	}
	return result
}

func projectBudget(value querypolicy.Budget) toolscontract.FlowQueryBudget {
	return toolscontract.FlowQueryBudget{MaxNodes: value.MaxNodes, MaxEdges: value.MaxEdges, MaxDepth: value.MaxDepth, MaxPaths: value.MaxPaths, MaxStates: value.MaxStates, MaxFanout: value.MaxFanout, MaxCandidates: value.MaxCandidates}
}

func projectStats(value graphquery.QueryStats) toolscontract.FlowQueryStats {
	return toolscontract.FlowQueryStats{VisitedStates: value.VisitedStates, TraversedEdges: value.TraversedEdges, ExpandedEdgeKinds: value.ExpandedEdgeKinds, MaxFanout: value.MaxFanout, UnresolvedEdges: value.UnresolvedEdges, ProjectionEdges: value.ProjectionEdges, ProjectionInputs: value.ProjectionInputs, CandidateBranches: value.CandidateBranches, ReadEdges: value.ReadEdges, EvaluatedEdges: value.EvaluatedEdges, MaterializedEdges: value.MaterializedEdges}
}

func pairResults(sources, targets []string, existing map[string]bool, result toolscontract.FlowPathResult) []toolscontract.FlowPairResult {
	pairs := make([]toolscontract.FlowPairResult, 0, len(sources)*len(targets))
	for _, source := range sources {
		for _, target := range targets {
			state := toolscontract.FlowPairNotFoundWithinBudget
			switch {
			case !existing[source]:
				state = toolscontract.FlowPairSourceMissing
			case !existing[target]:
				state = toolscontract.FlowPairTargetMissing
			case hasConfirmedPair(result.Paths, source, target):
				state = toolscontract.FlowPairFound
			case hasIncompleteEvidence(result):
				state = toolscontract.FlowPairIncomplete
			}
			pairs = append(pairs, toolscontract.FlowPairResult{SourceID: source, TargetID: target, State: state})
		}
	}
	return pairs
}

func hasIncompleteEvidence(result toolscontract.FlowPathResult) bool {
	if result.Truncated || len(result.PotentialPaths) > 0 {
		return true
	}
	for _, gap := range result.Gaps {
		if gap.Code != "no_path" {
			return true
		}
	}
	return false
}

func hasConfirmedPair(paths []toolscontract.GraphPath, source, target string) bool {
	for _, path := range paths {
		if len(path.NodeIDs) > 0 && path.NodeIDs[0] == source && path.NodeIDs[len(path.NodeIDs)-1] == target {
			return true
		}
	}
	return false
}

func edgeInfo(edge *basetypes.Edge) toolscontract.EdgeInfo {
	if edge == nil {
		return toolscontract.EdgeInfo{}
	}
	return toolscontract.EdgeInfo{
		From: edge.From, To: edge.To, Kind: edge.Kind, SourceFile: edge.SourceFile, Line: edge.Line,
		Origin: edge.Origin, Vias: append([]string(nil), edge.Vias...),
		Confidence: flowresult.EffectiveEdgeConfidence(edge), ConfidenceSource: toolscontract.ConfidenceSourceOriginPolicy,
		SemanticSource: metaString(edge, basetypes.MetaSemanticSource), ResolverReason: metaString(edge, basetypes.MetaResolverReason),
		Speculative: edge.Origin == basetypes.OriginSpeculative, ResolutionState: string(traverse.ResolutionStateOf(edge)),
		CandidateNodeIDs: traverse.ExplicitCandidateNodeIDsFromEdge(edge), CandidateEvidence: traverse.CandidateEvidenceFromEdge(edge),
		CandidateCount: metaInt(edge, basetypes.MetaCandidateCount), DynamicMechanism: metaString(edge, basetypes.MetaDynamicMechanism),
		DynamicExpression: metaString(edge, basetypes.MetaDynamicExpression), DynamicKey: metaString(edge, basetypes.MetaDynKey),
		DynamicKeyKind: metaString(edge, basetypes.MetaDynamicKeyKind), DynamicReceiver: metaString(edge, basetypes.MetaDynReceiver),
	}
}

func boundaryRef(edge *basetypes.Edge) toolscontract.EdgeRef {
	if edge == nil {
		return toolscontract.EdgeRef{}
	}
	argCount := ""
	if edge.ArgCount != nil {
		argCount = edge.ArgCount.String()
	}
	return toolscontract.EdgeRef{From: edge.From, To: edge.To, Kind: edge.Kind, FilePath: edge.SourceFile, Line: edge.Line, ArgCount: argCount, Alias: edge.Alias}
}

func gapInfo(gap flowresult.Gap) toolscontract.Gap {
	result := toolscontract.Gap{Code: gap.Code, From: gap.From, To: gap.To, BreakpointNodeID: gap.BreakpointNodeID, TargetNodeID: gap.TargetNodeID, Kind: gap.Kind, Origin: gap.Origin, Vias: append([]string(nil), gap.Vias...), CandidateNodeIDs: append([]string(nil), gap.CandidateNodeIDs...), CandidateEvidence: append([]basetypes.CandidateEvidence(nil), gap.CandidateEvidence...), Confidence: gap.Confidence, Truncated: gap.Truncated, LowerBound: cloneInt(gap.LowerBound)}
	for _, edge := range gap.EvidenceEdges {
		result.EvidenceEdges = append(result.EvidenceEdges, edgeInfo(edge))
	}
	if gap.BoundaryEdge != nil {
		boundary := edgeInfo(gap.BoundaryEdge)
		result.BoundaryEdge = &boundary
	}
	return result
}

func metaString(edge *basetypes.Edge, key string) string {
	if edge == nil || edge.Meta == nil {
		return ""
	}
	value, _ := edge.Meta[key].(string)
	return value
}

func metaInt(edge *basetypes.Edge, key string) int {
	if edge == nil || edge.Meta == nil {
		return 0
	}
	switch value := edge.Meta[key].(type) {
	case int:
		return value
	case int64:
		return int(value)
	case float64:
		return int(value)
	default:
		return 0
	}
}

func cloneInt(value *int) *int {
	if value == nil {
		return nil
	}
	copy := *value
	return &copy
}

func edgeDescription(kind basetypes.EdgeKind) string {
	switch kind {
	case basetypes.EdgeCalls:
		return "caller invokes callee"
	case basetypes.EdgeArgOf:
		return "call-site argument flows to callee parameter"
	case basetypes.EdgeReturnsTo:
		return "called function returns value to caller variable"
	case basetypes.EdgeValueFlow:
		return "value flows from producer to consumer within same scope"
	case basetypes.EdgeFrameworkEntry:
		return "framework runtime invokes entry point"
	default:
		return string(kind)
	}
}
