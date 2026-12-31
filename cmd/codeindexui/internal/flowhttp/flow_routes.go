package flowhttp

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/winezer0/codeindex/cmd/codeindexui/internal/graphview"
	"github.com/winezer0/codeindex/cmd/codeindexui/internal/httpapi"
	"github.com/winezer0/codeindex/graph/graphquery/chaindedup"
	querypolicy "github.com/winezer0/codeindex/graph/graphquery/policy"
	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

type flowPath struct {
	nativePath       toolscontract.GraphPath
	snapshotIdentity string
	PathRef          *toolscontract.ShortReference  `json:"path_ref,omitempty"`
	Nodes            []*graphview.Node              `json:"nodes"`
	Edges            []*graphview.Relation          `json:"edges"`
	Direction        string                         `json:"direction"`
	Confidence       float64                        `json:"confidence"`
	ConfidenceSource string                         `json:"confidence_source"`
	State            basetypes.QueryResolutionState `json:"state"`
	Classification   string                         `json:"classification,omitempty"`
	RootID           string                         `json:"root_id,omitempty"`
	SourceID         string                         `json:"source_id,omitempty"`
	TargetID         string                         `json:"target_id,omitempty"`
	EntryEvidence    []flowEntryEvidence            `json:"entry_evidence,omitempty"`
}

type flowEntryEvidence struct {
	NodeID     string  `json:"node_id"`
	Kind       string  `json:"kind"`
	Name       string  `json:"name"`
	FilePath   string  `json:"file_path,omitempty"`
	Line       int     `json:"line,omitempty"`
	Confidence float64 `json:"confidence,omitempty"`
}

// flowPathCounts summarizes propagation evidence independently of execution context.
type flowPathCounts struct {
	Verified  int `json:"verified"`
	Candidate int `json:"candidate"`
}

const flowPathCountsScopeShown = "shown"

// callPathCounts describes target resolution independently of value propagation.
type callPathCounts struct {
	Resolved   int `json:"resolved"`
	Candidate  int `json:"candidate"`
	Unresolved int `json:"unresolved"`
	Unknown    int `json:"unknown"`
}

// countCallPaths uses native path resolution, never a confidence threshold.
func countCallPaths(paths []flowPath) *callPathCounts {
	if len(paths) == 0 {
		return nil
	}
	counts := &callPathCounts{}
	for _, path := range paths {
		switch path.State {
		case querypolicy.StateResolved:
			counts.Resolved++
		case querypolicy.StatePotential:
			counts.Candidate++
		case querypolicy.StateUnresolved:
			counts.Unresolved++
		default:
			counts.Unknown++
		}
	}
	return counts
}

// refreshFlowCounts keeps neighborhood summaries aligned with their query profile.
func refreshFlowCounts(result *flowResult) {
	result.CallPathCounts, result.PathCounts = nil, nil
	if result.Profile == basetypes.FlowTaint || result.Profile == basetypes.FlowData {
		result.PathCounts = countFlowPathClassifications(result.Paths)
	} else {
		result.CallPathCounts = countCallPaths(result.Paths)
	}
	result.PathCountsScope = ""
	if result.CallPathCounts != nil || result.PathCounts != nil {
		result.PathCountsScope = flowPathCountsScopeShown
	}
}

// refreshSearchCounts counts displayed calls and propagation in separate dimensions.
func refreshSearchCounts(result *SearchResponse) {
	result.CallPathCounts = countCallPaths(result.Paths)
	result.PathCounts = countFlowPathClassifications(result.DataPaths)
	result.PathCountsScope = ""
	if result.CallPathCounts != nil || result.PathCounts != nil {
		result.PathCountsScope = flowPathCountsScopeShown
	}
}

// countFlowPathClassifications excludes paths without propagation evidence.
func countFlowPathClassifications(paths []flowPath) *flowPathCounts {
	counts := &flowPathCounts{}
	for _, path := range paths {
		switch path.Classification {
		case basetypes.ValueProofVerified:
			counts.Verified++
		case basetypes.ValueProofCandidate:
			counts.Candidate++
		}
	}
	if counts.Verified == 0 && counts.Candidate == 0 {
		return nil
	}
	return counts
}

// MarshalJSON adds query-derived confidence to every edge inside a flow path.
func (path flowPath) MarshalJSON() ([]byte, error) {
	type flowPathView struct {
		PathRef          *toolscontract.ShortReference  `json:"path_ref,omitempty"`
		Nodes            []*graphview.Node              `json:"nodes"`
		Edges            []*graphview.Edge              `json:"edges"`
		Direction        string                         `json:"direction"`
		Confidence       float64                        `json:"confidence"`
		ConfidenceSource string                         `json:"confidence_source"`
		State            basetypes.QueryResolutionState `json:"state"`
		Classification   string                         `json:"classification,omitempty"`
		RootID           string                         `json:"root_id,omitempty"`
		SourceID         string                         `json:"source_id,omitempty"`
		TargetID         string                         `json:"target_id,omitempty"`
		EntryEvidence    []flowEntryEvidence            `json:"entry_evidence,omitempty"`
	}
	return json.Marshal(flowPathView{
		PathRef: path.PathRef,
		Nodes:   path.Nodes, Edges: graphview.ProjectEdges(path.Edges), Direction: path.Direction,
		Confidence: path.Confidence, ConfidenceSource: path.ConfidenceSource, State: path.State, Classification: path.Classification, RootID: path.RootID, SourceID: path.SourceID, TargetID: path.TargetID, EntryEvidence: path.EntryEvidence,
	})
}

type flowResult struct {
	NodeRefs            map[string]toolscontract.ShortReference `json:"node_refs,omitempty"`
	Profile             basetypes.FlowProfile                   `json:"-"`
	CallPathCounts      *callPathCounts                         `json:"call_path_counts,omitempty"`
	Roots               []*graphview.Node                       `json:"roots"`
	Paths               []flowPath                              `json:"paths"`
	Truncation          toolscontract.QueryTruncation           `json:"truncation"`
	CoverageLimited     bool                                    `json:"coverage_limited"`
	LowerBound          int                                     `json:"lower_bound,omitempty"`
	Gaps                []string                                `json:"gaps,omitempty"`
	GapEvidence         []flowEvidenceGap                       `json:"gap_evidence,omitempty"`
	FullValueFlowStatus string                                  `json:"full_value_flow_status,omitempty"`
	PathCounts          *flowPathCounts                         `json:"path_counts,omitempty"`
	PathCountsScope     string                                  `json:"path_counts_scope,omitempty"`
}

type flowSearchRequest struct {
	FromIDs             []string                         `json:"from_ids,omitempty"`
	ToIDs               []string                         `json:"to_ids,omitempty"`
	WorkspaceID         string                           `json:"workspace_id,omitempty"`
	RepoPrefix          string                           `json:"repo_prefix,omitempty"`
	ProjectID           string                           `json:"project_id,omitempty"`
	ScopeID             string                           `json:"scope_id,omitempty"`
	Package             string                           `json:"package,omitempty"`
	Depth               int                              `json:"depth"`
	MaxPaths            int                              `json:"max_paths"`
	IncludeCallFlow     bool                             `json:"include_call_flow"`
	IncludeDataFlow     bool                             `json:"include_data_flow"`
	Origins             []string                         `json:"origins,omitempty"`
	States              []basetypes.QueryResolutionState `json:"states,omitempty"`
	SourceReturnIndexes map[string][]int                 `json:"source_return_indexes,omitempty"`
	TargetArgIndexes    map[string][]int                 `json:"target_arg_indexes,omitempty"`
	DataClassifications []string                         `json:"data_classifications,omitempty"`
	PathSort            string                           `json:"path_sort,omitempty"`
	ResultDedup         chaindedup.QueryScheme           `json:"result_dedup,omitempty"`
	ResultDedupSteps    []chaindedup.Step                `json:"result_dedup_steps,omitzero"`
	flowModesSet        bool
	targetOrigins       map[string][]string
}

// UnmarshalJSON decodes flow options while preserving the default-enabled
// semantics for omitted call-flow and data-flow flags.
func (request *flowSearchRequest) UnmarshalJSON(data []byte) error {
	var supplied map[string]json.RawMessage
	if err := json.Unmarshal(data, &supplied); err != nil {
		return err
	}
	if _, removed := supplied["path_retention"]; removed {
		return errors.New(removedFlowRetentionMessage)
	}

	type alias flowSearchRequest
	decoded := struct {
		*alias
		IncludeCallFlow *bool `json:"include_call_flow"`
		IncludeDataFlow *bool `json:"include_data_flow"`
		LegacyDataFlow  *bool `json:"include_dataflow"`
	}{alias: (*alias)(request)}
	if err := json.Unmarshal(data, &decoded); err != nil {
		return err
	}
	request.IncludeCallFlow = true
	request.IncludeDataFlow = true
	if decoded.LegacyDataFlow != nil {
		request.IncludeDataFlow = *decoded.LegacyDataFlow
	}
	if decoded.IncludeCallFlow != nil {
		request.IncludeCallFlow = *decoded.IncludeCallFlow
	}
	if decoded.IncludeDataFlow != nil {
		request.IncludeDataFlow = *decoded.IncludeDataFlow
	}
	request.flowModesSet = decoded.IncludeCallFlow != nil || decoded.IncludeDataFlow != nil || decoded.LegacyDataFlow != nil
	return nil
}

// normalizeFlowSearchRequest applies defaults and validates the flow mode.
func (request *flowSearchRequest) normalizeFlowSearchRequest() error {
	if !request.flowModesSet && !request.IncludeCallFlow && !request.IncludeDataFlow {
		request.IncludeCallFlow = true
		request.IncludeDataFlow = true
	}
	if !request.IncludeCallFlow && !request.IncludeDataFlow {
		return errors.New("at least one flow mode must be enabled")
	}
	pathSort, err := normalizeFlowPathSort(request.PathSort)
	if err != nil {
		return err
	}
	request.PathSort = pathSort
	plan, err := normalizeFlowDedup(chaindedup.Options{Scheme: request.ResultDedup, Steps: request.ResultDedupSteps})
	if err != nil {
		return err
	}
	request.ResultDedup, request.ResultDedupSteps = plan.Scheme, plan.Steps
	return nil
}

type codeFlowLocation struct {
	FilePath  string `json:"file_path"`
	StartLine int    `json:"start_line"`
	StartCol  int    `json:"start_col,omitempty"`
	EndLine   int    `json:"end_line,omitempty"`
	EndCol    int    `json:"end_col,omitempty"`
	Role      string `json:"role"`
}

// SearchResponse retains paths, uncertainty, and truncation in the HTTP flow contract.
type SearchResponse struct {
	NodeRefs          map[string]toolscontract.ShortReference `json:"node_refs,omitempty"`
	IncludeCallFlow   bool                                    `json:"include_call_flow"`
	IncludeDataFlow   bool                                    `json:"include_data_flow"`
	CallPathCounts    *callPathCounts                         `json:"call_path_counts,omitempty"`
	Diagnostics       []flowQueryDiagnostics                  `json:"diagnostics"`
	Sources           []*graphview.Node                       `json:"sources"`
	Targets           []*graphview.Node                       `json:"targets"`
	Paths             []flowPath                              `json:"paths"`
	DataPaths         []flowPath                              `json:"data_paths,omitempty"`
	Truncation        toolscontract.QueryTruncation           `json:"truncation"`
	LowerBound        int                                     `json:"lower_bound,omitempty"`
	Pairs             []flowPairView                          `json:"pairs,omitempty"`
	DataPairs         []flowPairView                          `json:"data_pairs,omitempty"`
	PathCounts        *flowPathCounts                         `json:"path_counts,omitempty"`
	PathCountsScope   string                                  `json:"path_counts_scope,omitempty"`
	SourceDiscoveries []flowSourceDiscovery                   `json:"source_discoveries,omitempty"`
	SinkDiscoveries   []flowSinkDiscovery                     `json:"sink_discoveries,omitempty"`
}

func (s *handler) flowCallers(w http.ResponseWriter, r *http.Request) {
	s.flowTree(w, r, "backward")
}

func (s *handler) flowCallees(w http.ResponseWriter, r *http.Request) {
	s.flowTree(w, r, "forward")
}

func (s *handler) flowTree(w http.ResponseWriter, r *http.Request, direction string) {
	confidence, err := requestConfidenceFilter(r)
	if err != nil {
		httpapi.WriteError(w, http.StatusBadRequest, err)
		return
	}
	if !httpapi.RequireQueries(w, s.state.Ready()) {
		return
	}
	pinned, release, err := s.state.PinProjectQueries(r.Context())
	if err != nil {
		httpapi.WriteError(w, http.StatusConflict, err)
		return
	}
	defer release()
	r = r.WithContext(pinned)
	pathSort, err := normalizeFlowPathSort(r.URL.Query().Get("path_sort"))
	if err != nil {
		httpapi.WriteError(w, http.StatusBadRequest, err)
		return
	}
	plan, err := flowDedupFromURL(r)
	if err != nil {
		httpapi.WriteError(w, http.StatusBadRequest, err)
		return
	}
	rootIDs := requestIDList(r, "root_ids")
	result, err := s.flowTreeMultiple(r, direction, rootIDs, confidence, plan)
	if err != nil {
		httpapi.WriteError(w, http.StatusBadRequest, err)
		return
	}
	sortFlowPaths(result.Paths, pathSort)
	if !s.attachFlowReferences(w, r, &result.NodeRefs, result.Roots, result.Paths) {
		return
	}
	httpapi.WriteJSON(w, http.StatusOK, result)
}

func (s *handler) flowSearch(w http.ResponseWriter, r *http.Request) {
	var input flowSearchRequest
	if err := httpapi.DecodeJSONBody(w, r, &input); err != nil {
		httpapi.WriteError(w, http.StatusBadRequest, err)
		return
	}
	if err := input.normalizeFlowSearchRequest(); err != nil {
		httpapi.WriteError(w, http.StatusBadRequest, err)
		return
	}
	confidence, err := input.confidenceFilter()
	if err != nil {
		httpapi.WriteError(w, http.StatusBadRequest, err)
		return
	}
	if !httpapi.RequireQueries(w, s.state.Ready()) {
		return
	}
	pinned, release, err := s.state.PinProjectQueries(r.Context())
	if err != nil {
		httpapi.WriteError(w, http.StatusConflict, err)
		return
	}
	defer release()
	r = r.WithContext(pinned)
	result, err := s.flowSearchMultiple(r, input, normalizeIDs(input.FromIDs), normalizeIDs(input.ToIDs), confidence)
	if err != nil {
		httpapi.WriteError(w, http.StatusBadRequest, err)
		return
	}
	roots := append(append([]*graphview.Node{}, result.Sources...), result.Targets...)
	if !s.attachFlowReferences(w, r, &result.NodeRefs, roots, result.Paths, result.DataPaths) {
		return
	}
	httpapi.WriteJSON(w, http.StatusOK, result)
}

func matchesOptionalProject(node *graphview.Node, workspaceID, repoPrefix, projectID, scopeID string) bool {
	return node == nil || graphview.MatchesScope(node, toolscontract.ScopeFilter{WorkspaceID: workspaceID, RepoPrefix: repoPrefix, ProjectID: projectID, ScopeID: scopeID})
}

func matchesOptionalPackage(node *graphview.Node, packageName string) bool {
	return node == nil || graphview.MatchesPackage(node, []string{packageName})
}

func traverseFlowRootsWithOptions(r *http.Request, state Workspace, roots []*graphview.Node, direction string, maxDepth, maxPaths int, confidence flowConfidenceFilter) (flowResult, error) {
	maxDepth = normalizeFlowDepth(maxDepth)
	return traverseFlowRootsWithKinds(r, state, roots, direction, string(basetypes.FlowCall), nil, maxDepth, maxPaths, confidence)
}

func betweenFlows(r *http.Request, state Workspace, from, to []*graphview.Node, input flowSearchRequest, confidence flowConfidenceFilter) (SearchResponse, error) {
	maxDepth := input.Depth
	maxDepth = normalizeFlowDepth(maxDepth)
	maxPaths := normalizeFlowPathLimit(input.MaxPaths)
	result := SearchResponse{Sources: from, Targets: to}
	if input.IncludeCallFlow {
		callResult, err := queryFlowPaths(r, state, graphNodeIDs(from), graphNodeIDs(to), basetypes.FlowCall, callFlowEdgeKinds(), maxDepth, maxPaths, confidence, nil, nil)
		if err != nil && !errors.Is(err, toolscontract.ErrNodeNotFound) {
			return SearchResponse{}, err
		}
		result.Paths = flowPathsFromEvidence(callResult.Evidence, "forward", maxPaths)
		result.Truncation = callResult.Evidence.Truncation
		result.Diagnostics = append(result.Diagnostics, queryDiagnostics(basetypes.FlowCall, flowResult{Truncation: callResult.Evidence.Truncation, Gaps: evidenceGapCodes(callResult.Evidence.Gaps), GapEvidence: callResult.Evidence.Gaps, FullValueFlowStatus: callResult.Evidence.FullValueFlowStatus}))
		result.Pairs = callResult.Pairs
	}
	if input.IncludeDataFlow {
		dataResult, dataErr := queryFlowPaths(r, state, graphNodeIDs(from), graphNodeIDs(to), basetypes.FlowTaint, nil, maxDepth, maxPaths, confidence, input.SourceReturnIndexes, input.TargetArgIndexes, input.targetOrigins)
		if dataErr != nil && !errors.Is(dataErr, toolscontract.ErrNodeNotFound) {
			return SearchResponse{}, dataErr
		}
		result.DataPaths = flowPathsFromEvidence(dataResult.Evidence, "forward", maxPaths)
		result.DataPairs = dataResult.Pairs
		result.Diagnostics = append(result.Diagnostics, queryDiagnostics(basetypes.FlowTaint, flowResult{Truncation: dataResult.Evidence.Truncation, Gaps: evidenceGapCodes(dataResult.Evidence.Gaps), GapEvidence: dataResult.Evidence.Gaps, FullValueFlowStatus: dataResult.Evidence.FullValueFlowStatus}))
		result.Truncation = mergeTruncation(result.Truncation, dataResult.Evidence.Truncation)
	}
	result = filterFlowSearchScope(result, flowSearchScope(input))
	result.IncludeCallFlow, result.IncludeDataFlow = input.IncludeCallFlow, input.IncludeDataFlow
	refreshSearchCounts(&result)
	return result, nil
}

func graphNodeIDs(nodes []*graphview.Node) []string {
	result := make([]string, 0, len(nodes))
	for _, node := range nodes {
		if node != nil && node.ID != "" {
			result = append(result, node.ID)
		}
	}
	return result
}

// mergeTruncation combines diagnostics from independent bounded graph queries.
func mergeTruncation(left, right toolscontract.QueryTruncation) toolscontract.QueryTruncation {
	left.Truncated = left.Truncated || right.Truncated
	left.Reasons = appendUniqueStrings(left.Reasons, right.Reasons...)
	left.ScannedNodes += right.ScannedNodes
	left.ScannedEdges += right.ScannedEdges
	left.Depth = max(left.Depth, right.Depth)
	return left
}

func flowSearchScope(input flowSearchRequest) toolscontract.ScopeFilter {
	return toolscontract.ScopeFilter{WorkspaceID: input.WorkspaceID, RepoPrefix: input.RepoPrefix, ProjectID: input.ProjectID, ScopeID: input.ScopeID}
}

func callFlowEdgeKinds() []string {
	kinds := basetypes.FlowKinds(basetypes.FlowCall)
	out := make([]string, 0, len(kinds))
	for _, kind := range kinds {
		out = append(out, string(kind))
	}
	return out
}
