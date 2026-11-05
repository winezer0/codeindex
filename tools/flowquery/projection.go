package flowquery

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"strconv"
	"strings"

	"github.com/winezer0/codeindex/analysiscontract"
	"github.com/winezer0/codeindex/graph/graphquery"
	"github.com/winezer0/codeindex/graph/graphquery/flowresult"
	querypolicy "github.com/winezer0/codeindex/graph/graphquery/policy"
	"github.com/winezer0/codeindex/graph/graphquery/traverse"
	toolscontract "github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/modelutils/graphcopy"
)

func (s *Service) project(ctx context.Context, req toolscontract.FlowPathRequest, policy querypolicy.Policy, revision analysiscontract.Revision, existing map[string]bool, traced flowresult.Result, filter toolscontract.ScopeFilter) (toolscontract.FlowPathResult, error) {
	result := toolscontract.FlowPathResult{
		Profile: req.Profile, Budget: projectBudget(policy.Budget), AnalysisRevision: revision,
		Stats: projectStats(traced.Stats), ScannedNodes: traced.Stats.VisitedStates,
		ScannedEdges: traced.Stats.TraversedEdges, Truncated: traced.Truncated, LowerBound: traced.LowerBound,
	}
	if len(traced.Stats.TruncationReasons) > 0 {
		result.TruncationReason = traced.Stats.TruncationReasons[len(traced.Stats.TruncationReasons)-1]
		if result.TruncationReason == graphquery.TruncationMaxEdges {
			result.TruncationReason = toolscontract.TruncationReasonScanBudget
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
		converted := toolscontract.GraphPath{NodeIDs: append([]string(nil), path.Nodes...), Confidence: path.Confidence, State: string(path.State), Classification: classifyFlowPath(req, path), LowerBound: traced.LowerBound}
		for _, edge := range path.Edges {
			converted.Edges = append(converted.Edges, edgeInfo(edge))
			converted.Explanations = append(converted.Explanations, edgeDescription(edge.Kind))
		}
		converted.ID = stableEvidenceID("path", strings.Join(converted.NodeIDs, "\x00"), edgeInfoIdentity(converted.Edges))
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
		converted.ID = stableEvidenceID("boundary", strings.Join(converted.PrefixNodes, "\x00"), edgeRefIdentity(converted.BoundaryRef))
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
		converted := gapInfo(gap)
		boundaryIdentity := ""
		if converted.BoundaryEdge != nil {
			boundaryIdentity = edgeInfoIdentity([]toolscontract.EdgeInfo{*converted.BoundaryEdge})
		}
		converted.ID = stableEvidenceID("gap", basetypes.ValueFlowDiagnosticIdentity(converted.Diagnostic), converted.Code, string(converted.Scope), converted.From, converted.To, converted.BreakpointNodeID, strings.Join(converted.PrefixNodeIDs, "\x00"), converted.TargetNodeID, string(converted.Kind), boundaryIdentity)
		result.Gaps = append(result.Gaps, converted)
	}
	result.Pairs = pairResults(req.SourceIDs, req.TargetIDs, existing, result)
	return result, nil
}

func classifyFlowPath(req toolscontract.FlowPathRequest, path graphquery.Path) string {
	switch req.Profile {
	case basetypes.FlowCall:
		return toolscontract.FlowPathExecutionOnly
	case basetypes.FlowTaint:
		if pathHasCandidateDataflowEdge(path) {
			if !pathHasTaintCarrier(path) {
				return toolscontract.FlowPathExecutionOnly
			}
			return toolscontract.FlowPathCandidate
		}
		if pathHasBoundSource(req, path) && pathHasBoundTarget(req, path) {
			return toolscontract.FlowPathVerified
		}
		if !pathHasTaintCarrier(path) {
			return toolscontract.FlowPathExecutionOnly
		}
		return toolscontract.FlowPathCandidate
	default:
		return toolscontract.FlowPathCandidate
	}
}

func pathHasCandidateDataflowEdge(path graphquery.Path) bool {
	for _, edge := range path.Edges {
		if edge == nil || !taintEvidenceEdge(edge.Kind) || edge.Meta == nil {
			continue
		}
		if basetypes.IsCandidateValueEdge(edge) {
			return true
		}
	}
	return false
}

func pathHasTaintCarrier(path graphquery.Path) bool {
	for _, edge := range path.Edges {
		if edge != nil && taintEvidenceEdge(edge.Kind) {
			return true
		}
	}
	return false
}

func taintEvidenceEdge(kind basetypes.EdgeKind) bool {
	switch kind {
	case basetypes.EdgeValueFlow, basetypes.EdgeArgOf, basetypes.EdgeReturnsTo,
		basetypes.EdgeCaptures, basetypes.EdgeSends, basetypes.EdgeRecvs,
		basetypes.EdgeReads, basetypes.EdgeWrites:
		return true
	default:
		return false
	}
}

func pathHasBoundSource(req toolscontract.FlowPathRequest, path graphquery.Path) bool {
	if len(path.Nodes) == 0 {
		return false
	}
	source := path.Nodes[0]
	allowed, constrained := req.SourceReturnIndexes[source]
	if !constrained || len(allowed) == 0 {
		return routePathHasRequestSource(source, path) || callablePathHasRequestSource(source, path)
	}
	for _, edge := range path.Edges {
		if edge == nil || edge.Kind != basetypes.EdgeReturnsTo || edge.From != source {
			continue
		}
		fact := basetypes.DataflowFactFromEdge(edge)
		if fact.HasReturnIndex && containsIndex(allowed, fact.ReturnIndex) && dataflowEdgeHasCallSite(fact) {
			return true
		}
	}
	return false
}

func callablePathHasRequestSource(callableID string, path graphquery.Path) bool {
	for _, edge := range path.Edges {
		if edge == nil || edge.Kind != basetypes.EdgeReturnsTo {
			continue
		}
		fact := basetypes.DataflowFactFromEdge(edge)
		if fact.CallerCallable == callableID && requestBindingCategory(fact.SemanticCategory) && fact.HasReturnIndex && dataflowEdgeHasCallSite(fact) {
			return true
		}
	}
	return false
}

func routePathHasRequestSource(routeID string, path graphquery.Path) bool {
	runtimeEntry := ""
	routeBound := false
	for _, edge := range path.Edges {
		if edge == nil {
			continue
		}
		if edge.Kind == basetypes.EdgeRouteToHandler {
			binding, ok := basetypes.FrameworkBindingFromMeta(edge.Meta)
			if ok && binding.Valid() && binding.SourceContractID == routeID && binding.RuntimeEntryID == edge.To {
				runtimeEntry = binding.TargetCallableID
				routeBound = true
			}
			continue
		}
		if edge.Kind != basetypes.EdgeReturnsTo {
			continue
		}
		fact := basetypes.DataflowFactFromEdge(edge)
		if !requestBindingCategory(fact.SemanticCategory) || !fact.HasReturnIndex || !dataflowEdgeHasCallSite(fact) {
			continue
		}
		if routeBound && runtimeEntry != "" && fact.CallerCallable == runtimeEntry {
			return true
		}
	}
	return false
}

func requestBindingCategory(category string) bool {
	switch category {
	case "query_get", "form_value", "path_value", "header_value", "body_value", "cookie_value", "request_binding":
		return true
	default:
		return false
	}
}

func pathHasBoundTarget(req toolscontract.FlowPathRequest, path graphquery.Path) bool {
	if len(path.Nodes) == 0 || len(path.Edges) == 0 {
		return false
	}
	target := path.Nodes[len(path.Nodes)-1]
	allowed, constrained := req.TargetArgIndexes[target]
	if !constrained || len(allowed) == 0 {
		return false
	}
	edge := path.Edges[len(path.Edges)-1]
	if edge == nil || edge.Kind != basetypes.EdgeArgOf || edge.To != target {
		return false
	}
	fact := basetypes.DataflowFactFromEdge(edge)
	return fact.HasArgIndex && containsIndex(allowed, fact.ArgIndex) && dataflowEdgeHasCallSite(fact)
}

func dataflowEdgeHasCallSite(fact basetypes.DataflowFact) bool {
	return fact.CallSiteID != "" || (fact.SourceFile != "" && fact.Line > 0)
}

func containsIndex(values []int, expected int) bool {
	for _, value := range values {
		if value == expected {
			return true
		}
	}
	return false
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
	values := append([]string{gap.From, gap.BreakpointNodeID, gap.TargetNodeID}, gap.PrefixNodeIDs...)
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
			state := toolscontract.FlowPairNoPath
			switch {
			case !existing[source]:
				state = toolscontract.FlowPairSourceMissing
			case !existing[target]:
				state = toolscontract.FlowPairTargetMissing
			case hasConfirmedPair(result.Paths, source, target):
				state = toolscontract.FlowPairFound
			case result.Truncated && result.TruncationReason == graphquery.TruncationPathBudget:
				state = toolscontract.FlowPairNotEvaluated
			case hasIncompleteEvidence(result):
				state = toolscontract.FlowPairIncomplete
			}
			pair := toolscontract.FlowPairResult{SourceID: source, TargetID: target, State: state}
			for _, path := range result.Paths {
				if len(path.NodeIDs) > 0 && path.NodeIDs[0] == source && path.NodeIDs[len(path.NodeIDs)-1] == target {
					pair.PathIDs = append(pair.PathIDs, path.ID)
				}
			}
			for _, gap := range result.Gaps {
				if (gap.Truncated && gap.Code != graphquery.TruncationPathBudget) || (gap.To == target && (gap.From == "" || gap.From == source)) {
					pair.GapIDs = append(pair.GapIDs, gap.ID)
				}
			}
			for _, boundary := range result.PotentialPaths {
				if len(boundary.PrefixNodes) == 0 || boundary.PrefixNodes[0] == source {
					pair.BoundaryIDs = append(pair.BoundaryIDs, boundary.ID)
				}
			}
			pairs = append(pairs, pair)
		}
	}
	return pairs
}

func stableEvidenceID(parts ...string) string {
	hash := sha256.New()
	for _, part := range parts {
		_, _ = hash.Write([]byte(strconv.Itoa(len(part))))
		_, _ = hash.Write([]byte{':'})
		_, _ = hash.Write([]byte(part))
	}
	return hex.EncodeToString(hash.Sum(nil))
}

func edgeInfoIdentity(edges []toolscontract.EdgeInfo) string {
	parts := make([]string, 0, len(edges))
	for _, edge := range edges {
		parts = append(parts, edge.From+"\x00"+edge.To+"\x00"+string(edge.Kind)+"\x00"+edge.SourceFile+"\x00"+strconv.Itoa(edge.Line)+"\x00"+strconv.Itoa(edge.SourceCol)+"\x00"+edge.CallSiteID+"\x00"+edge.OccurrenceID+"\x00"+edge.CallerCallable+"\x00"+strconv.Itoa(edge.ArgIndex)+"\x00"+strconv.FormatBool(edge.HasArgIndex)+"\x00"+strconv.Itoa(edge.ReturnPosition)+"\x00"+strconv.FormatBool(edge.HasReturnPosition)+"\x00"+string(edge.Origin))
	}
	return strings.Join(parts, "\x01")
}

func edgeRefIdentity(edge toolscontract.EdgeRef) string {
	return edge.From + "\x00" + edge.To + "\x00" + string(edge.Kind) + "\x00" + edge.FilePath + "\x00" + strconv.Itoa(edge.Line)
}

func hasIncompleteEvidence(result toolscontract.FlowPathResult) bool {
	if result.Truncated || len(result.PotentialPaths) > 0 {
		return true
	}
	for _, gap := range result.Gaps {
		if gap.Code != graphquery.GapNoPath {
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
	fact := basetypes.DataflowFactFromEdge(edge)
	framework, _ := basetypes.FrameworkBindingFromMeta(edge.Meta)
	candidate, candidateStatus := edgeCandidateMetadata(edge)
	result := toolscontract.EdgeInfo{
		Meta: graphcopy.CloneMeta(edge.Meta),
		From: edge.From, To: edge.To, Kind: edge.Kind, SourceFile: edge.SourceFile, Line: edge.Line, SourceCol: edge.SourceCol,
		ArgIndex: fact.ArgIndex, HasArgIndex: fact.HasArgIndex, ReturnPosition: fact.ReturnIndex, HasReturnPosition: fact.HasReturnIndex,
		CallSiteID: fact.CallSiteID, OccurrenceID: fact.OccurrenceID, CallerCallable: fact.CallerCallable,
		Origin: edge.Origin, Vias: append([]string(nil), edge.Vias...),
		Confidence: flowresult.EffectiveEdgeConfidence(edge), ConfidenceSource: toolscontract.ConfidenceSourceOriginPolicy,
		SemanticSource: metaString(edge, basetypes.MetaSemanticSource), ResolverReason: metaString(edge, basetypes.MetaResolverReason),
		Speculative: edge.Origin == basetypes.OriginSpeculative, ResolutionState: string(traverse.ResolutionStateOf(edge)),
		CandidateNodeIDs: traverse.ExplicitCandidateNodeIDsFromEdge(edge), CandidateEvidence: traverse.CandidateEvidenceFromEdge(edge),
		CandidateCount: metaInt(edge, basetypes.MetaCandidateCount), Candidate: candidate, CandidateStatus: candidateStatus, DynamicMechanism: metaString(edge, basetypes.MetaDynamicMechanism),
		DynamicExpression: metaString(edge, basetypes.MetaDynamicExpression), DynamicKey: metaString(edge, basetypes.MetaDynKey),
		DynamicKeyKind: metaString(edge, basetypes.MetaDynamicKeyKind), DynamicReceiver: metaString(edge, basetypes.MetaDynReceiver),
		FactOrigin: metaString(edge, basetypes.MetaFactOrigin), AnalysisRevision: metaString(edge, basetypes.MetaAnalysisRevision),
	}
	result.SetFrameworkBinding(framework)
	return result
}

func edgeCandidateMetadata(edge *basetypes.Edge) (bool, string) {
	if edge == nil || edge.Meta == nil {
		return false, ""
	}
	candidate, _ := edge.Meta[basetypes.MetaCandidate].(bool)
	status, _ := edge.Meta[basetypes.MetaCandidateStatus].(string)
	return candidate, status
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
	result := toolscontract.Gap{Diagnostic: gap.Diagnostic, Code: gap.Code, Scope: gap.Scope, From: gap.From, To: gap.To, BreakpointNodeID: gap.BreakpointNodeID, PrefixNodeIDs: append([]string(nil), gap.PrefixNodeIDs...), TargetNodeID: gap.TargetNodeID, Kind: gap.Kind, Origin: gap.Origin, Vias: append([]string(nil), gap.Vias...), CandidateNodeIDs: append([]string(nil), gap.CandidateNodeIDs...), CandidateEvidence: append([]basetypes.CandidateEvidence(nil), gap.CandidateEvidence...), Confidence: gap.Confidence, Truncated: gap.Truncated, LowerBound: cloneInt(gap.LowerBound)}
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
