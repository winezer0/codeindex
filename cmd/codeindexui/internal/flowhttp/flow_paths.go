package flowhttp

import (
	"net/http"
	"strconv"

	"github.com/winezer0/codeindex/analysiscontract"
	"github.com/winezer0/codeindex/graph/enrichment"
	querypolicy "github.com/winezer0/codeindex/graph/graphquery/policy"
	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"

	"github.com/winezer0/codeindex/cmd/codeindexui/internal/graphview"
	"github.com/winezer0/codeindex/cmd/codeindexui/internal/httpapi"
)

const (
	defaultFlowDepth = 24
	maxFlowDepth     = 500
	defaultFlowPaths = 100
	maxFlowPaths     = 500
)

func normalizeFlowDepth(depth int) int {
	if depth < 1 {
		return defaultFlowDepth
	}
	if depth > maxFlowDepth {
		return maxFlowDepth
	}
	return depth
}

func normalizeFlowPathLimit(limit int) int {
	if limit < 1 || limit > maxFlowPaths {
		return defaultFlowPaths
	}
	return limit
}

func queryFlowPaths(r *http.Request, state Workspace, sourceIDs, targetIDs []string, semantics basetypes.FlowProfile, edgeKinds []string, maxDepth, maxPaths int, confidence flowConfidenceFilter, sourceReturns, targetArgs map[string][]int, origins ...map[string][]string) (pairFlowView, error) {
	request := newPairPathRequest(r, sourceIDs, targetIDs, semantics, edgeKinds, maxDepth, maxPaths, confidence)
	request.SourceReturnIndexes = sourceReturns
	request.TargetArgIndexes = targetArgs
	if len(origins) > 0 {
		request.TargetOrigins = origins[0]
	}
	return queryFlowPairWithUpgrade(r.Context(), state, request)
}

func newPairPathRequest(r *http.Request, sourceIDs, targetIDs []string, semantics basetypes.FlowProfile, edgeKinds []string, maxDepth, maxPaths int, confidence flowConfidenceFilter) toolscontract.FlowPathRequest {
	profile := basetypes.FlowCall
	switch semantics {
	case basetypes.FlowTaint:
		profile = basetypes.FlowTaint
	case basetypes.FlowGraph:
		profile = basetypes.FlowGraph
	}
	return toolscontract.FlowPathRequest{SourceIDs: sourceIDs, TargetIDs: targetIDs,
		FlowQueryOptions: nativeFlowOptions(r, profile, edgeKinds, maxDepth, maxPaths, confidence)}
}

func nativeFlowOptions(r *http.Request, profile basetypes.FlowProfile, edgeKinds []string, maxDepth, maxPaths int, confidence flowConfidenceFilter) toolscontract.FlowQueryOptions {
	scope := httpapi.Scope(r)
	states := make([]string, 0, len(confidence.States))
	for _, state := range confidence.States {
		states = append(states, string(state))
	}
	return toolscontract.FlowQueryOptions{Profile: profile, EdgeKinds: httpapi.ToNodeEdgeKinds(edgeKinds),
		WorkspaceID: scope.WorkspaceID, RepoPrefix: scope.RepoPrefix, ProjectID: scope.ProjectID, ScopeID: scope.ScopeID,
		Confidence:                 toolscontract.ConfidenceFilter{Origins: append([]string(nil), confidence.Origins...), States: states},
		IncludePotentialCandidates: true, IncludeDynamicCandidates: true, MaxDepth: maxDepth, Limit: maxPaths}
}

func flowPathsFromEvidence(evidence flowEvidenceView, direction string, maxPaths int) []flowPath {
	nodes := make(map[string]*graphview.Node, len(evidence.Nodes))
	for _, node := range evidence.Nodes {
		if node != nil {
			nodes[node.ID] = node
		}
	}
	limit := min(maxPaths, len(evidence.Paths))
	result := make([]flowPath, 0, limit)
	for _, path := range evidence.Paths[:limit] {
		converted := makeOrderedPath(nodes, path.NodeIDs, path.Edges, direction)
		converted.SourceID, converted.TargetID = path.SourceID, path.TargetID
		converted.Confidence, converted.State = path.Confidence, path.State
		converted.Classification = path.Classification
		result = append(result, converted)
	}
	return result
}

// traverseFlowRootsWithKinds executes one bounded query for all roots. RootResult
// owns the path references, so callers do not need to annotate paths per loop.
func traverseFlowRootsWithKinds(r *http.Request, state Workspace, roots []*graphview.Node, direction, profile string, edgeKinds []string, maxDepth, maxPaths int, confidence flowConfidenceFilter) (flowResult, error) {
	return traverseFlowRootsWithBindings(r, state, roots, direction, profile, edgeKinds, maxDepth, maxPaths, confidence, nil, nil)
}

func traverseFlowRootsWithBindings(r *http.Request, state Workspace, roots []*graphview.Node, direction, profile string, edgeKinds []string, maxDepth, maxPaths int, confidence flowConfidenceFilter, sourceReturns, targetArgs map[string][]int, origins ...map[string][]string) (flowResult, error) {
	rootIDs := make([]string, 0, len(roots))
	for _, root := range roots {
		if root != nil {
			rootIDs = append(rootIDs, root.ID)
		}
	}
	if len(rootIDs) == 0 {
		return flowResult{}, toolscontract.ErrNodeNotFound
	}
	maxDepth = normalizeFlowDepth(maxDepth)
	maxPaths = normalizeFlowPathLimit(maxPaths)
	nativeProfile := basetypes.FlowCall
	switch flowSemantics(profile) {
	case basetypes.FlowTaint:
		nativeProfile = basetypes.FlowTaint
	case basetypes.FlowGraph:
		nativeProfile = basetypes.FlowGraph
	}
	nativeDirection := toolscontract.FlowDirectionForward
	if direction == "backward" || direction == string(toolscontract.FlowDirectionReverse) {
		nativeDirection = toolscontract.FlowDirectionReverse
	}
	request := toolscontract.FlowNeighborhoodRequest{
		RootIDs: rootIDs, Direction: nativeDirection,
		FlowQueryOptions: nativeFlowOptions(r, nativeProfile, edgeKinds, maxDepth, maxPaths, confidence),
	}
	request.SourceReturnIndexes, request.TargetArgIndexes = sourceReturns, targetArgs
	if len(origins) > 0 {
		request.TargetOrigins = origins[0]
	}
	result, err := queryFlowNeighborhoodWithUpgrade(r.Context(), state, request)
	if err != nil {
		return flowResult{}, err
	}
	owners := make(map[string]string)
	for _, root := range result.Roots {
		for _, pathID := range root.PathIDs {
			owners[pathID] = root.RootID
		}
	}
	paths := flowPathsFromEvidence(result.Evidence, direction, maxPaths)
	for index := range paths {
		if index >= len(result.Evidence.Paths) {
			break
		}
		paths[index].RootID = owners[result.Evidence.Paths[index].ID]
	}
	view := flowResult{Profile: nativeProfile, Roots: roots, Paths: paths, Truncation: result.Evidence.Truncation, LowerBound: evidenceLowerBound(result.Evidence.Paths), Gaps: evidenceGapCodes(result.Evidence.Gaps), GapEvidence: result.Evidence.Gaps, UpgradeStatuses: result.Evidence.UpgradeStatuses}
	refreshFlowCounts(&view)
	return view, nil
}

func appendUpgradeStatuses(base []enrichment.FullValueFlowUpgradeStatus, extra ...enrichment.FullValueFlowUpgradeStatus) []enrichment.FullValueFlowUpgradeStatus {
	seen := make(map[string]struct{}, len(base)+len(extra))
	result := make([]enrichment.FullValueFlowUpgradeStatus, 0, len(base)+len(extra))
	for _, status := range append(append([]enrichment.FullValueFlowUpgradeStatus(nil), base...), extra...) {
		if status.CandidateKey == "" {
			continue
		}
		if _, ok := seen[status.CandidateKey]; ok {
			continue
		}
		seen[status.CandidateKey] = struct{}{}
		result = append(result, status)
	}
	return result
}

func flowSemantics(profile string) basetypes.FlowProfile {
	if profile == string(basetypes.FlowTaint) || profile == string(basetypes.FlowData) {
		return basetypes.FlowTaint
	}
	if profile == string(basetypes.FlowGraph) {
		return basetypes.FlowGraph
	}
	return basetypes.FlowCall
}

func evidenceLowerBound(paths []flowEvidencePath) int {
	if len(paths) == 0 {
		return 0
	}
	result := len(paths[0].Edges)
	for _, path := range paths[1:] {
		if len(path.Edges) < result {
			result = len(path.Edges)
		}
	}
	return result
}

func evidenceGapCodes(gaps []flowEvidenceGap) []string {
	result := make([]string, 0, len(gaps))
	seen := make(map[string]struct{}, len(gaps))
	for _, gap := range gaps {
		if gap.Code == "" {
			continue
		}
		if !analysiscontract.GapAffectsCompleteness(gap.Nature, gap.Code, gap.Truncated) && gap.Code != analysiscontract.GapNoPath {
			continue
		}
		if _, ok := seen[gap.Code]; ok {
			continue
		}
		seen[gap.Code] = struct{}{}
		result = append(result, gap.Code)
	}
	return result
}

func makeOrderedPath(nodes map[string]*graphview.Node, nodeIDs []string, edges []*graphview.Relation, direction string) flowPath {
	confidence, state := flowEvidence(edges)
	result := flowPath{Direction: direction, Edges: edges, Confidence: confidence, ConfidenceSource: toolscontract.ConfidenceSourceOriginPolicy, State: state}
	for _, id := range nodeIDs {
		if node := nodes[id]; node != nil {
			result.Nodes = append(result.Nodes, node)
		}
	}
	return result
}

func flowEvidence(edges []*graphview.Relation) (float64, basetypes.QueryResolutionState) {
	if len(edges) == 0 {
		return 0, querypolicy.StateResolved
	}
	confidence := 1.0
	state := querypolicy.StateResolved
	for _, edge := range edges {
		if edge == nil {
			continue
		}
		edgeConfidence := basetypes.OriginScore(edge.Origin)
		if edgeConfidence < confidence {
			confidence = edgeConfidence
		}
		if edge.State == querypolicy.StateUnresolved {
			state = querypolicy.StateUnresolved
		} else if edge.State == querypolicy.StatePotential && state == querypolicy.StateResolved {
			state = querypolicy.StatePotential
		}
	}
	return confidence, state
}

func flowEdgeKey(edge *graphview.Relation, direction string) string {
	if direction == "backward" {
		return edge.From + "\x00" + edge.Kind + "\x00" + edge.To
	}
	return edge.To + "\x00" + edge.Kind + "\x00" + edge.From
}

func reverseStrings(values []string) []string {
	result := append([]string(nil), values...)
	for left, right := 0, len(result)-1; left < right; left, right = left+1, right-1 {
		result[left], result[right] = result[right], result[left]
	}
	return result
}

func reverseEdges(values []*graphview.Relation) []*graphview.Relation {
	result := append([]*graphview.Relation(nil), values...)
	for left, right := 0, len(result)-1; left < right; left, right = left+1, right-1 {
		result[left], result[right] = result[right], result[left]
	}
	return result
}

func flowMaxPaths(value string) int {
	return httpapi.BoundedInt(value, 100, 1, 500)
}

func flowMaxNodes(value string) int {
	return httpapi.BoundedInt(value, 500, 1, 1000)
}

// flowDepth normalizes traversal depth for callers and callees, capped at maxFlowDepth.
func flowDepth(r *http.Request) int {
	value, _ := strconv.Atoi(r.URL.Query().Get("depth"))
	return normalizeFlowDepth(value)
}
