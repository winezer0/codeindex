package graphhttp

import (
	"context"
	"errors"
	"net/http"

	"github.com/winezer0/codeindex/analysiscontract"
	codequery "github.com/winezer0/codeindex/tools/queryserv"
	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"

	"github.com/winezer0/codeindex/cmd/codeindexui/internal/graphview"
	"github.com/winezer0/codeindex/cmd/codeindexui/internal/httpapi"
	"github.com/winezer0/codeindex/cmd/codeindexui/internal/workspace"
)

const (
	localDataFlowIncompleteMessage = "local data-flow context is incomplete"
	symbolSourceIncompleteMessage  = "symbol source range is incomplete"
	symbolSourcePreviewLines       = 80
	symbolRelationLimit            = 100
)

// symbolRequest groups the HTTP endpoint's optional bounded context queries.
type symbolRequest struct {
	id              string
	relationDepth   int
	includeDataFlow bool
}

// symbolByID adapts HTTP options to one compound public query lease.
func (s *handler) symbolByID(w http.ResponseWriter, r *http.Request) {
	s.writeSymbol(w, r, r.PathValue("id"), symbolDepth(r), httpapi.QueryBool(r, "include_dataflow"))
}

// writeSymbol keeps graph, type and source evidence on the project's same leased snapshot.
func (s *handler) writeSymbol(w http.ResponseWriter, r *http.Request, id string, relationDepth int, includeDataFlow bool) {
	if !s.state.Metadata().Open {
		httpapi.WriteError(w, http.StatusConflict, httpapi.ErrProjectNotLoaded)
		return
	}
	var response map[string]any
	err := s.state.WithConnectionService(r.Context(), func(service *codequery.Service, connection workspace.ProjectView) error {
		var err error
		response, err = querySymbol(r, service, symbolRequest{id: id, relationDepth: relationDepth, includeDataFlow: includeDataFlow})
		return err
	})
	if err != nil {
		status := http.StatusServiceUnavailable
		if errors.Is(err, toolscontract.ErrNodeNotFound) {
			status = http.StatusNotFound
		}
		httpapi.WriteError(w, status, err)
		return
	}
	httpapi.WriteJSON(w, http.StatusOK, response)
}

// querySymbol assembles display context without opening nested query sessions.
func querySymbol(r *http.Request, service *codequery.Service, request symbolRequest) (map[string]any, error) {
	scope := httpapi.SymbolScope(r)
	nodes, err := service.GetNodes(r.Context(), toolscontract.NodeBatchRequest{IDs: []string{request.id}, Scope: scope})
	if err != nil {
		return nil, err
	}
	if len(nodes.Nodes) == 0 || !graphview.MatchesPackageName(nodes.Nodes[0].Package, httpapi.Split(r, "package")) {
		return nil, toolscontract.ErrNodeNotFound
	}
	node := nodes.Nodes[0]
	callers, callerErr := querySymbolRelations(r, service, request, toolscontract.FlowDirectionReverse)
	callees, calleeErr := querySymbolRelations(r, service, request, toolscontract.FlowDirectionForward)
	typeEvidence, typeErr := service.QueryNodeTypeEvidence(r.Context(), toolscontract.NodeTypeEvidenceRequest{SourceID: node.ID})
	source, sourceErr := readSymbolSource(r.Context(), service, node)
	response := map[string]any{
		"node": graphview.PresentNode(node), "callers": symbolDisplayNodes(callers.nodes), "callees": symbolDisplayNodes(callees.nodes),
		"caller_edges": graphview.NativeEdges(callers.edges), "callee_edges": graphview.NativeEdges(callees.edges),
		"code": source.Content, "source": source, "snapshot_identity": nodes.SnapshotIdentity,
		"caller_flow": summarizeSymbolFlow(callers.evidence), "callee_flow": summarizeSymbolFlow(callees.evidence),
	}
	var dataflowErr error
	if request.includeDataFlow {
		var dataflow toolscontract.LocalDataFlowResult
		dataflow, dataflowErr = service.QueryLocalDataFlow(r.Context(), toolscontract.LocalDataFlowRequest{
			NodeID: node.ID, MaxEdges: toolscontract.DefaultSymbolCandidateLimit, Scope: scope,
		})
		if dataflowErr == nil && dataflow.Truncation.Truncated {
			dataflowErr = errors.New(localDataFlowIncompleteMessage)
		}
		response["dataflow"] = graphview.NativeEdges(dataflow.Edges)
		response["dataflow_truncation"] = dataflow.Truncation
		response["dataflow_snapshot_identity"] = dataflow.SnapshotIdentity
	}
	response["errors"] = httpapi.CompactErrors(callerErr, calleeErr, typeErr, sourceErr, dataflowErr)
	if len(typeEvidence.Views) > 0 {
		response["type_evidence"] = typeEvidence.Views
	}
	return response, nil
}

// symbolDisplayNodes reuses the temporary field-preserving HTTP projection without another graph read.
// Removing the remaining GraphNode wire DTO is a separate consumer migration.
func symbolDisplayNodes(nodes []toolscontract.NodeInfo) []*graphview.Node {
	result := make([]*graphview.Node, 0, len(nodes))
	for _, node := range nodes {
		result = append(result, graphview.PresentNode(node))
	}
	return result
}

// symbolRelations separates display endpoints from bounded native query diagnostics.
type symbolRelations struct {
	nodes    []toolscontract.NodeInfo
	edges    []toolscontract.EdgeInfo
	evidence toolscontract.FlowNeighborhoodResult
}

// symbolFlowRoot retains root outcomes without references to paths absent from the display response.
type symbolFlowRoot struct {
	RootID      string                      `json:"root_id"`
	State       toolscontract.FlowRootState `json:"state"`
	GapIDs      []string                    `json:"gap_ids,omitempty"`
	BoundaryIDs []string                    `json:"boundary_ids,omitempty"`
}

// symbolFlowSummary retains query diagnostics without repeating display nodes, edges or complete paths.
type symbolFlowSummary struct {
	SnapshotIdentity string                         `json:"snapshot_identity"`
	AnalysisRevision analysiscontract.Revision      `json:"analysis_revision"`
	Profile          basetypes.FlowProfile          `json:"profile"`
	Direction        toolscontract.FlowDirection    `json:"direction"`
	EffectiveOptions toolscontract.FlowQueryOptions `json:"effective_options"`
	Budget           toolscontract.FlowQueryBudget  `json:"budget"`
	Stats            toolscontract.FlowQueryStats   `json:"stats"`
	Roots            []symbolFlowRoot               `json:"roots"`
	Gaps             []toolscontract.Gap            `json:"gaps,omitempty"`
	PotentialPaths   []toolscontract.PotentialPath  `json:"potential_paths,omitempty"`
	Truncation       toolscontract.QueryTruncation  `json:"truncation"`
	LowerBound       *int                           `json:"lower_bound"`
}

// summarizeSymbolFlow projects diagnostics while display relation arrays remain the sole ordinary evidence carrier.
func summarizeSymbolFlow(flow toolscontract.FlowNeighborhoodResult) symbolFlowSummary {
	result := symbolFlowSummary{SnapshotIdentity: flow.SnapshotIdentity, AnalysisRevision: flow.AnalysisRevision,
		Profile: flow.Profile, Direction: flow.Direction, EffectiveOptions: flow.EffectiveOptions, Budget: flow.Budget, Stats: flow.Stats,
		Gaps: flow.Gaps, PotentialPaths: flow.PotentialPaths, LowerBound: flow.LowerBound,
		Truncation: toolscontract.QueryTruncation{Truncated: flow.Truncated, Reasons: flow.TruncationReasons,
			ScannedNodes: flow.ScannedNodes, ScannedEdges: flow.ScannedEdges, Depth: flow.TruncationDepth}}
	if len(result.Truncation.Reasons) == 0 && flow.TruncationReason != "" {
		result.Truncation.Reasons = []string{flow.TruncationReason}
	}
	for _, root := range flow.Roots {
		result.Roots = append(result.Roots, symbolFlowRoot{RootID: root.RootID, State: root.State, GapIDs: root.GapIDs, BoundaryIDs: root.BoundaryIDs})
	}
	return result
}

// querySymbolRelations reuses public call-flow traversal and exact endpoint lookup on one lease.
func querySymbolRelations(r *http.Request, service *codequery.Service, request symbolRequest, direction toolscontract.FlowDirection) (symbolRelations, error) {
	scope := httpapi.SymbolScope(r)
	flow, err := service.QueryFlowNeighborhood(r.Context(), toolscontract.FlowNeighborhoodRequest{
		RootIDs: []string{request.id}, Direction: direction,
		FlowQueryOptions: toolscontract.FlowQueryOptions{Profile: basetypes.FlowCall, MaxDepth: request.relationDepth, Limit: symbolRelationLimit,
			WorkspaceID: scope.WorkspaceID, RepoPrefix: scope.RepoPrefix, ProjectID: scope.ProjectID, ScopeID: scope.ScopeID, Language: scope.Language},
	})
	result := symbolRelations{nodes: []toolscontract.NodeInfo{}, edges: []toolscontract.EdgeInfo{}, evidence: flow}
	if err != nil {
		return result, err
	}
	ids := make([]string, 0, len(flow.Edges))
	for _, edge := range flow.Edges {
		ids = append(ids, symbolRelationEndpoint(edge, direction))
	}
	endpoints, err := service.GetNodes(r.Context(), toolscontract.NodeBatchRequest{IDs: ids, Scope: httpapi.SymbolScope(r)})
	if err != nil {
		return result, err
	}
	allowed := make(map[string]bool, len(endpoints.Nodes))
	for _, node := range endpoints.Nodes {
		if graphview.MatchesPackageName(node.Package, httpapi.Split(r, "package")) {
			result.nodes = append(result.nodes, node)
			allowed[node.ID] = true
		}
	}
	for _, edge := range flow.Edges {
		if allowed[symbolRelationEndpoint(edge, direction)] {
			result.edges = append(result.edges, edge)
		}
	}
	return result, nil
}

// symbolRelationEndpoint selects the display endpoint without changing path orientation.
func symbolRelationEndpoint(edge toolscontract.EdgeInfo, direction toolscontract.FlowDirection) string {
	if direction == toolscontract.FlowDirectionReverse {
		return edge.From
	}
	return edge.To
}

// readSymbolSource preserves bounded source ranges using the active public service lease.
func readSymbolSource(ctx context.Context, service *codequery.Service, node toolscontract.NodeInfo) (toolscontract.ReadFileResult, error) {
	start, end := max(node.StartLine, 1), node.EndLine
	if end < start {
		end = start + symbolSourcePreviewLines - 1
	}
	result, err := service.ReadFile(ctx, toolscontract.ReadFileRequest{FilePath: node.FilePath, StartLine: start, EndLine: end})
	if err == nil && (result.StartLine > result.TargetStartLine || result.EndLine < result.TargetEndLine) {
		err = errors.New(symbolSourceIncompleteMessage)
	}
	return result, err
}
