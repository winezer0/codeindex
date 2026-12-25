package flowhttp

import (
	"errors"
	"net/http"
	"strings"

	"github.com/winezer0/codeindex/cmd/codeindexui/internal/graphview"
	"github.com/winezer0/codeindex/cmd/codeindexui/internal/httpapi"
	"github.com/winezer0/codeindex/cmd/codeindexui/internal/workspace"
	"github.com/winezer0/codeindex/graph/graphquery"
	"github.com/winezer0/codeindex/graph/graphquery/chaindedup"
	"github.com/winezer0/codeindex/ruleengine/valueendpoint"
	codequery "github.com/winezer0/codeindex/tools/queryserv"
	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

type flowPathMeta struct {
	RootID   string
	SourceID string
	TargetID string
}

// appendFlowPaths is the single boundary where partial query paths enter a result.
// Keeping annotation and append together prevents callers from forgetting metadata.
func appendFlowPaths(dst *[]flowPath, paths []flowPath, meta flowPathMeta) {
	for _, path := range paths {
		if meta.RootID != "" {
			path.RootID = meta.RootID
		}
		if meta.SourceID != "" {
			path.SourceID = meta.SourceID
		}
		if meta.TargetID != "" {
			path.TargetID = meta.TargetID
		}
		*dst = append(*dst, path)
	}
}

type flowPathBudget struct {
	limit int
	used  int
}

func newFlowPathBudget(limit int) *flowPathBudget {
	return &flowPathBudget{limit: limit}
}

func (b *flowPathBudget) exhausted() bool { return b.used >= b.limit }

func (b *flowPathBudget) remaining() int {
	if b.used >= b.limit {
		return 0
	}
	return b.limit - b.used
}

func (b *flowPathBudget) reserve(requested int) int {
	accepted := requested
	if accepted > b.remaining() {
		accepted = b.remaining()
	}
	b.used += accepted
	return accepted
}

type flowPathAccumulator struct {
	budget     *flowPathBudget
	paths      []flowPath
	truncation toolscontract.QueryTruncation
	lowerBound int
}

func newFlowPathAccumulator(budget *flowPathBudget) *flowPathAccumulator {
	return &flowPathAccumulator{budget: budget, paths: make([]flowPath, 0)}
}

func (c *flowPathAccumulator) remaining() int {
	return c.budget.remaining()
}

func (c *flowPathAccumulator) add(paths []flowPath, meta flowPathMeta, truncation toolscontract.QueryTruncation, lowerBound int) {
	c.truncation = mergeTruncation(c.truncation, truncation)
	c.lowerBound += lowerBound
	accepted := c.budget.reserve(len(paths))
	if accepted < len(paths) {
		c.truncation.Truncated = true
	}
	appendFlowPaths(&c.paths, paths[:accepted], meta)
}

type flowResultCollector struct {
	sources     []*graphview.Node
	targets     []*graphview.Node
	dataBudget  *flowPathBudget
	paths       *flowPathAccumulator
	dataPaths   []flowPath
	pairs       []flowPairView
	dataPairs   []flowPairView
	diagnostics []flowQueryDiagnostics
}

func newFlowResultCollector(sources, targets []*graphview.Node, maxPaths int) *flowResultCollector {
	callBudget := newFlowPathBudget(maxPaths)
	return &flowResultCollector{sources: sources, targets: targets, dataBudget: newFlowPathBudget(maxPaths), paths: newFlowPathAccumulator(callBudget), dataPaths: make([]flowPath, 0)}
}

func (c *flowResultCollector) remaining() int { return c.paths.remaining() }

func (c *flowResultCollector) dataExhausted() bool { return c.dataBudget.exhausted() }

func (c *flowResultCollector) dataRemaining() int { return c.dataBudget.remaining() }

func (c *flowResultCollector) addFlow(part flowResult, meta flowPathMeta) {
	c.addSearch(SearchResponse{Paths: part.Paths, Truncation: part.Truncation, LowerBound: part.LowerBound,
		Diagnostics: []flowQueryDiagnostics{queryDiagnostics(basetypes.FlowCall, part)}}, meta)
}

func (c *flowResultCollector) addSearch(part SearchResponse, meta flowPathMeta) {
	c.diagnostics = mergeQueryDiagnostics(c.diagnostics, part.Diagnostics...)
	if len(part.Paths) > c.paths.remaining() {
		c.diagnostics = limitQueryDiagnostics(c.diagnostics, basetypes.FlowCall)
	}
	c.paths.add(part.Paths, meta, part.Truncation, part.LowerBound)
	accepted := c.dataBudget.reserve(len(part.DataPaths))
	if accepted < len(part.DataPaths) {
		c.paths.truncation.Truncated = true
		c.diagnostics = limitQueryDiagnostics(c.diagnostics, basetypes.FlowTaint)
	}
	appendFlowPaths(&c.dataPaths, part.DataPaths[:accepted], meta)
	c.pairs = append(c.pairs, part.Pairs...)
	c.dataPairs = append(c.dataPairs, part.DataPairs...)
}

func (c *flowResultCollector) addData(part flowResult, meta flowPathMeta) {
	c.addSearch(SearchResponse{DataPaths: part.Paths, Truncation: part.Truncation, LowerBound: part.LowerBound,
		Diagnostics: []flowQueryDiagnostics{queryDiagnostics(basetypes.FlowTaint, part)}}, meta)
}

func (c *flowResultCollector) response() SearchResponse {
	response := SearchResponse{Sources: c.sources, Targets: c.targets, Paths: c.paths.paths, DataPaths: c.dataPaths, Truncation: c.paths.truncation, LowerBound: c.paths.lowerBound, Diagnostics: c.diagnostics, Pairs: c.pairs, DataPairs: c.dataPairs}
	for _, query := range response.Diagnostics {
		response.Truncation.Truncated = response.Truncation.Truncated || query.Truncation.Truncated
		response.Truncation.Reasons = appendUniqueStrings(response.Truncation.Reasons, query.Truncation.Reasons...)
	}
	refreshSearchCounts(&response)
	return response
}

func normalizeIDs(groups ...[]string) []string {
	seen := make(map[string]struct{})
	result := make([]string, 0)
	for _, values := range groups {
		for _, value := range values {
			for _, item := range strings.Split(value, ",") {
				item = strings.TrimSpace(item)
				if item == "" {
					continue
				}
				if _, ok := seen[item]; ok {
					continue
				}
				seen[item] = struct{}{}
				result = append(result, item)
			}
		}
	}
	return result
}

// resolveFlowNodes resolves all endpoints inside one native read lease.
func resolveFlowNodes(r *http.Request, state Workspace, ids []string) ([]*graphview.Node, error) {
	result := make([]*graphview.Node, 0, len(ids))
	if len(ids) == 0 {
		return result, nil
	}
	err := state.WithConnectionService(r.Context(), func(service *codequery.Service, connection workspace.ProjectView) error {
		scope := httpapi.Scope(r)
		for _, id := range ids {
			context, err := service.GetSymbolContext(r.Context(), toolscontract.SymbolContextRequest{
				Query: id, WorkspaceID: scope.WorkspaceID, RepoPrefix: scope.RepoPrefix,
				ProjectID: scope.ProjectID, ScopeID: scope.ScopeID, MaxEdges: 1})
			if err != nil {
				return err
			}
			result = append(result, graphview.PresentNode(context.Node))
		}
		return nil
	})
	return result, err
}

func (s *handler) flowTreeMultiple(r *http.Request, direction string, ids []string, confidence flowConfidenceFilter, plan chaindedup.Options) (flowResult, error) {
	if len(ids) == 0 {
		return flowResult{}, errors.New("root_ids is required")
	}
	roots, err := resolveFlowNodes(r, s.state, ids)
	if err != nil {
		return flowResult{}, err
	}
	scope := httpapi.Scope(r)
	packages := httpapi.Split(r, "package")
	maxPaths := flowMaxPaths(r.URL.Query().Get("maxPaths"))
	for _, root := range roots {
		if !graphview.MatchesScope(root, scope) || !graphview.MatchesPackage(root, packages) {
			return flowResult{}, toolscontract.ErrNodeNotFound
		}
	}
	result, err := traverseFlowRootsWithOptions(r, s.state, roots, direction, flowDepth(r), maxPaths, confidence)
	if err != nil {
		return flowResult{}, err
	}
	result = filterFlowResultScope(result, scope)

	result.Paths, err = s.selectFlowPaths(r.Context(), result.Paths, plan)
	if err != nil {
		return flowResult{}, err
	}
	diagnostics := queryDiagnostics(result.Profile, result)
	result.Truncation, result.CoverageLimited = diagnostics.Truncation, diagnostics.CoverageLimited
	result.GapEvidence = diagnostics.GapEvidence
	refreshFlowCounts(&result)
	return result, nil
}

func (s *handler) flowSearchMultiple(r *http.Request, input flowSearchRequest, fromIDs, toIDs []string, confidence flowConfidenceFilter) (SearchResponse, error) {
	var sourceDiscoveries []flowSourceDiscovery
	var sinkDiscoveries []flowSinkDiscovery
	if len(fromIDs) == 0 && len(toIDs) == 0 {
		return SearchResponse{}, errors.New("from_ids or to_ids is required")
	}
	fromNodes, err := resolveFlowNodes(r, s.state, fromIDs)
	if err != nil {
		return SearchResponse{}, err
	}
	toNodes, err := resolveFlowNodes(r, s.state, toIDs)
	if err != nil {
		return SearchResponse{}, err
	}
	for _, node := range append(append([]*graphview.Node{}, fromNodes...), toNodes...) {
		if !matchesOptionalProject(node, input.WorkspaceID, input.RepoPrefix, input.ProjectID, input.ScopeID) || !matchesOptionalPackage(node, input.Package) {
			return SearchResponse{}, toolscontract.ErrNodeNotFound
		}
	}
	maxPaths := input.MaxPaths
	if maxPaths < 1 || maxPaths > 500 {
		maxPaths = 100
	}
	candidatePaths := flowPathCandidateBudget(maxPaths)
	dataFromNodes := fromNodes
	dataToNodes := toNodes
	dataSourceSlots := cloneFlowSlotMap(input.SourceReturnIndexes)
	dataTargetSlots := cloneFlowSlotMap(input.TargetArgIndexes)
	var sourceEndpoints []valueendpoint.Endpoint
	var sinkEndpoints []valueendpoint.Endpoint
	if input.IncludeDataFlow && len(fromNodes) > 0 {
		resolved, sourceErr := s.resolveFlowEndpoints(r, flowEndpointRequest{roots: fromNodes, slots: input.SourceReturnIndexes, sourceSide: true, depth: input.Depth, maxPaths: maxPaths, confidence: confidence})
		sourceEndpoints, sourceDiscoveries = resolved.endpoints, resolved.sources
		if sourceErr != nil && !errors.Is(sourceErr, toolscontract.ErrCapabilityUnavailable) {
			return SearchResponse{}, sourceErr
		}
		if len(sourceEndpoints) > 0 {
			dataFromNodes = flowSourceQueryNodes(fromNodes, sourceEndpoints)
			dataSourceSlots = flowSourceQueryReturnIndexes(sourceEndpoints)
		}
	}
	if input.IncludeDataFlow && len(toNodes) > 0 {
		resolved, sinkErr := s.resolveFlowEndpoints(r, flowEndpointRequest{roots: toNodes, slots: input.TargetArgIndexes, depth: input.Depth, maxPaths: maxPaths, confidence: confidence})
		sinkEndpoints, sinkDiscoveries = resolved.endpoints, resolved.sinks
		if sinkErr != nil && !errors.Is(sinkErr, toolscontract.ErrCapabilityUnavailable) {
			return SearchResponse{}, sinkErr
		}
		if len(sinkEndpoints) > 0 {
			dataToNodes = flowEndpointNodes(sinkEndpoints)
			dataTargetSlots = flowEndpointArgumentIndexes(sinkEndpoints)
			input.targetOrigins = valueendpoint.TargetOrigins(sinkEndpoints)
		}
	}
	collector := newFlowResultCollector(fromNodes, toNodes, candidatePaths)
	if len(fromNodes) == 0 {
		if input.IncludeCallFlow {
			part, queryErr := traverseFlowRootsWithBindings(r, s.state, toNodes, "backward", string(basetypes.FlowCall), nil, input.Depth, collector.remaining(), confidence, nil, nil)
			if queryErr != nil {
				return SearchResponse{}, queryErr
			}
			collector.addFlow(part, flowPathMeta{})
		}
		if input.IncludeDataFlow && !collector.dataExhausted() {
			part, queryErr := traverseFlowRootsWithBindings(r, s.state, dataToNodes, "backward", string(basetypes.FlowTaint), nil, input.Depth, collector.dataRemaining(), confidence, dataSourceSlots, dataTargetSlots, input.targetOrigins)
			if queryErr != nil {
				return SearchResponse{}, queryErr
			}
			collector.addData(part, flowPathMeta{})
		}
	} else if len(toNodes) == 0 {
		if input.IncludeCallFlow {
			part, queryErr := traverseFlowRootsWithBindings(r, s.state, fromNodes, "forward", string(basetypes.FlowCall), nil, input.Depth, collector.remaining(), confidence, nil, nil)
			if queryErr != nil {
				return SearchResponse{}, queryErr
			}
			collector.addFlow(part, flowPathMeta{})
		}
		if input.IncludeDataFlow && !collector.dataExhausted() {
			part, queryErr := traverseFlowRootsWithBindings(r, s.state, dataFromNodes, "forward", string(basetypes.FlowTaint), nil, input.Depth, collector.dataRemaining(), confidence, dataSourceSlots, dataTargetSlots)
			if queryErr != nil {
				return SearchResponse{}, queryErr
			}
			collector.addData(part, flowPathMeta{})
		}
	} else {
		if input.IncludeCallFlow {
			callInput := input
			callInput.IncludeDataFlow = false
			callPart, queryErr := betweenFlows(r, s.state, fromNodes, toNodes, callInput, confidence)
			if queryErr != nil {
				return SearchResponse{}, queryErr
			}
			collector.addSearch(callPart, flowPathMeta{})
		}
		if input.IncludeDataFlow && !collector.dataExhausted() {
			dataInput := input
			dataInput.IncludeCallFlow = false
			dataInput.SourceReturnIndexes = dataSourceSlots
			dataInput.TargetArgIndexes = dataTargetSlots
			dataPart, queryErr := betweenFlows(r, s.state, dataFromNodes, dataToNodes, dataInput, confidence)
			if queryErr != nil {
				return SearchResponse{}, queryErr
			}
			collector.addSearch(dataPart, flowPathMeta{})
		}
	}
	result := collector.response()
	result.IncludeCallFlow, result.IncludeDataFlow = input.IncludeCallFlow, input.IncludeDataFlow
	result.SourceDiscoveries = sourceDiscoveries
	result.SinkDiscoveries = sinkDiscoveries
	result = filterFlowSearchScope(result, flowSearchScope(input))
	classifications := normalizeFlowPathClassifications(input.DataClassifications)
	result.DataPaths = filterFlowPathsClassifications(result.DataPaths, classifications)

	result.Paths, err = s.selectFlowPaths(r.Context(), result.Paths, chaindedup.Options{Scheme: input.ResultDedup, Steps: input.ResultDedupSteps})
	if err != nil {
		return SearchResponse{}, err
	}
	result.DataPaths, err = s.selectFlowPaths(r.Context(), result.DataPaths, chaindedup.Options{Scheme: input.ResultDedup, Steps: input.ResultDedupSteps})
	if err != nil {
		return SearchResponse{}, err
	}
	sortFlowPaths(result.Paths, input.PathSort)
	sortFlowPaths(result.DataPaths, input.PathSort)
	var callLimited, dataLimited bool
	result.Paths, callLimited = limitFlowPaths(result.Paths, maxPaths)
	result.DataPaths, dataLimited = limitFlowPaths(result.DataPaths, maxPaths)
	result.Truncation.Truncated = result.Truncation.Truncated || callLimited || dataLimited
	if callLimited || dataLimited {
		result.Truncation.Reasons = appendUniqueStrings(result.Truncation.Reasons, graphquery.TruncationPathBudget)
	}
	if callLimited {
		result.Diagnostics = limitQueryDiagnostics(result.Diagnostics, basetypes.FlowCall)
	}
	if dataLimited {
		result.Diagnostics = limitQueryDiagnostics(result.Diagnostics, basetypes.FlowTaint)
	}
	refreshSearchCounts(&result)
	return result, nil
}

func appendFlowNode(nodes []*graphview.Node, node *graphview.Node) []*graphview.Node {
	if node == nil || node.ID == "" {
		return nodes
	}
	for _, existing := range nodes {
		if existing != nil && existing.ID == node.ID {
			return nodes
		}
	}
	return append(nodes, node)
}

func appendUniqueStrings(values []string, additions ...string) []string {
	seen := make(map[string]struct{}, len(values)+len(additions))
	for _, value := range values {
		seen[value] = struct{}{}
	}
	for _, value := range additions {
		if value == "" {
			continue
		}
		if _, ok := seen[value]; ok {
			continue
		}
		seen[value] = struct{}{}
		values = append(values, value)
	}
	return values
}
