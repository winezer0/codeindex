package queryserv

import (
	"context"
	"path"

	"github.com/winezer0/codeindex/graph/graphquery"
	"github.com/winezer0/codeindex/graph/graphquery/callpath"
	querypolicy "github.com/winezer0/codeindex/graph/graphquery/policy"
	"github.com/winezer0/codeindex/graph/graphquery/traverse"
	toolscontract "github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

// GetAuditContext returns bounded graph evidence around a symbol, entry point, or file.
func (s *Service) GetAuditContext(ctx context.Context, req toolscontract.AuditContextRequest) (toolscontract.AuditContextResult, error) {
	anchor, err := s.auditAnchor(ctx, req)
	if err != nil {
		return toolscontract.AuditContextResult{}, err
	}
	limit := clampLimit(req.Limit)
	budget := normalizeBudget(limit, req.MaxDepth, req.ScanBudget)
	tracker := newQueryBudgetTracker(budget.scanBudget)
	result := toolscontract.AuditContextResult{Anchor: &anchor}
	symbolContext, err := s.GetSymbolContext(ctx, toolscontract.SymbolContextRequest{ID: anchor.ID, WorkspaceID: req.WorkspaceID, RepoPrefix: req.RepoPrefix, ProjectID: req.ProjectID, ScopeID: req.ScopeID, Package: req.Package, Language: req.Language, MaxEdges: limit})
	if err != nil {
		return toolscontract.AuditContextResult{}, err
	}
	if !req.IncludeDataflow {
		symbolContext.DataFlows = nil
	}
	result.SymbolContext = &symbolContext
	callers, err := s.FindCallers(ctx, toolscontract.CallQueryRequest{Symbol: anchor.ID, WorkspaceID: req.WorkspaceID, RepoPrefix: req.RepoPrefix, ProjectID: req.ProjectID, ScopeID: req.ScopeID, Package: req.Package, Language: req.Language, Depth: budget.maxDepth, Limit: limit, ScanBudget: tracker.remaining, IncludePotentialCandidates: true, IncludeDynamicCandidates: true})
	if err != nil {
		return toolscontract.AuditContextResult{}, err
	}
	tracker.consumeResult(callers.ScannedNodes, callers.ScannedEdges, callers.Truncated, callers.TruncationReason)
	if tracker.remaining == 0 {
		result.Callers = &callers
		result.Truncated = true
		result.Uncertainties = []string{"shared_scan_budget_exhausted"}
		return result, nil
	}
	callees, err := s.FindCallees(ctx, toolscontract.CallQueryRequest{Symbol: anchor.ID, WorkspaceID: req.WorkspaceID, RepoPrefix: req.RepoPrefix, ProjectID: req.ProjectID, ScopeID: req.ScopeID, Package: req.Package, Language: req.Language, Depth: budget.maxDepth, Limit: limit, ScanBudget: tracker.remaining, IncludePotentialCandidates: true, IncludeDynamicCandidates: true})
	if err != nil {
		return toolscontract.AuditContextResult{}, err
	}
	tracker.consumeResult(callees.ScannedNodes, callees.ScannedEdges, callees.Truncated, callees.TruncationReason)
	if tracker.remaining == 0 {
		result.Callers, result.Callees = &callers, &callees
		result.Truncated = true
		result.Uncertainties = []string{"shared_scan_budget_exhausted"}
		return result, nil
	}
	impact, err := s.DependencyImpact(ctx, toolscontract.DependencyImpactRequest{Target: anchor.ID, WorkspaceID: req.WorkspaceID, RepoPrefix: req.RepoPrefix, ProjectID: req.ProjectID, ScopeID: req.ScopeID, Package: req.Package, Language: req.Language, MaxDepth: budget.maxDepth, Limit: limit, ScanBudget: tracker.remaining})
	if err != nil {
		return toolscontract.AuditContextResult{}, err
	}
	result.Callers, result.Callees, result.Impact = &callers, &callees, &impact
	tracker.consumeResult(impact.ScannedNodes, impact.ScannedEdges, impact.Truncated, impact.TruncationReason)
	if tracker.remaining == 0 {
		result.Truncated = true
		result.Uncertainties = []string{"shared_scan_budget_exhausted"}
		return result, nil
	}
	result.Truncated = callers.Truncated || callees.Truncated || impact.Truncated
	result.Uncertainties = append(result.Uncertainties, symbolContext.Uncertainties...)
	if anchor.FilePath != "" {
		summary, summaryErr := s.GetFileSummary(ctx, toolscontract.FileSummaryRequest{FilePath: anchor.FilePath, WorkspaceID: req.WorkspaceID, RepoPrefix: req.RepoPrefix, ProjectID: req.ProjectID, ScopeID: req.ScopeID, Package: req.Package, Language: req.Language, Limit: limit, ScanBudget: tracker.remaining})
		if summaryErr == nil {
			result.FileSummary = &summary
			tracker.consumeResult(summary.ScannedNodes, summary.ScannedEdges, summary.Truncated, summary.TruncationReason)
			result.Truncated = result.Truncated || summary.Truncated
		}
	}
	entrypoints, entryErr := s.FindEntrypoints(ctx, toolscontract.FindEntrypointsRequest{WorkspaceID: req.WorkspaceID, RepoPrefix: req.RepoPrefix, ProjectID: req.ProjectID, ScopeID: req.ScopeID, Package: req.Package, Language: req.Language, Limit: limit, ScanBudget: tracker.remaining})
	if entryErr == nil {
		result.Entrypoints = entrypoints.Findings
		result.Truncated = result.Truncated || entrypoints.Truncated
	}
	if tracker.stats.truncated {
		result.Truncated = true
		result.Uncertainties = append(result.Uncertainties, "shared_scan_budget_exhausted")
	}
	return result, nil
}
func (s *Service) auditAnchor(ctx context.Context, req toolscontract.AuditContextRequest) (toolscontract.NodeInfo, error) {
	filter := requestScopeFilter(req.WorkspaceID, req.RepoPrefix, req.ProjectID, req.ScopeID, req.Package, req.Language)
	query := firstNonEmpty(req.Entry, req.Symbol)
	if query != "" {
		node, err := s.resolveNodeWithFilter(ctx, query, filter)
		return nodeInfo(node), err
	}
	if req.FilePath == "" {
		return toolscontract.NodeInfo{}, toolscontract.ErrEmptyQuery
	}
	nodes, err := readFileNodes(ctx, s.store, req.FilePath)
	if err != nil {
		return toolscontract.NodeInfo{}, err
	}
	nodes = filterNodesByScope(nodes, filter)
	if len(nodes) == 0 {
		return toolscontract.NodeInfo{}, toolscontract.ErrNodeNotFound
	}
	sortNodes(nodes)
	return nodeInfo(nodes[0]), nil
}

// FindReachableSinks finds caller-provided sink patterns reachable from an entry.
func (s *Service) FindReachableSinks(ctx context.Context, req toolscontract.ReachableSinksRequest) (toolscontract.ReachableSinksResult, error) {
	if req.Entry == "" || len(req.SinkPatterns) == 0 {
		return toolscontract.ReachableSinksResult{}, toolscontract.ErrEmptyQuery
	}
	filter := requestScopeFilter(req.WorkspaceID, req.RepoPrefix, req.ProjectID, req.ScopeID, req.Package, req.Language)
	root, err := s.resolveNodeWithFilter(ctx, req.Entry, filter)
	if err != nil {
		return toolscontract.ReachableSinksResult{}, err
	}
	budget := normalizeBudget(req.Limit, req.MaxDepth, req.ScanBudget)
	tracker := newQueryBudgetTracker(budget.scanBudget)
	allNodes, err := readAllNodes(ctx, s.store)
	if err != nil {
		return toolscontract.ReachableSinksResult{}, err
	}
	sinks := matchingNodes(allNodes, req.SinkPatterns, filter, budget.limit, tracker)
	result := toolscontract.ReachableSinksResult{Root: nodeInfo(root)}
	nodeByID := make(map[string]*basetypes.Node, len(allNodes))
	for _, node := range allNodes {
		if node != nil {
			nodeByID[node.ID] = node
		}
	}
	var traced graphquery.MultiTargetCallPathResult
	if tracker.remaining > 0 {
		tracer, tracerErr := s.newCallPathTracer(ctx)
		if tracerErr != nil {
			return toolscontract.ReachableSinksResult{}, tracerErr
		}
		targetIDs := make([]string, 0, len(sinks))
		for _, sink := range sinks {
			targetIDs = append(targetIDs, sink.ID)
		}
		traced, err = tracer.TraceToTargets(ctx, root.ID, targetIDs, querypolicy.Policy{Profile: basetypes.FlowCall, Budget: querypolicy.Budget{MaxDepth: budget.maxDepth, MaxPaths: 1, MaxEdges: tracker.remaining}, IncludeMethodDispatch: true, IncludePotentialCandidates: true, IncludeDynamicCandidates: true, Confidence: auditGraphConfidence(req.Confidence)})
		if err != nil {
			return toolscontract.ReachableSinksResult{}, err
		}
		tracker.consumeResult(traced.Stats.VisitedStates, traced.Stats.TraversedEdges, traced.Truncated, lastTruncationReason(traced.Stats.TruncationReasons))
		for _, gap := range traced.Gaps {
			result.Gaps = append(result.Gaps, callPathGapInfo(gap))
		}
		for _, sink := range sinks {
			paths := traced.Paths[sink.ID]
			if len(paths) == 0 {
				continue
			}
			matched, matchErr := nodeIDsMatchScope(ctx, s.store, paths[0].Nodes, filter)
			if matchErr != nil {
				return toolscontract.ReachableSinksResult{}, matchErr
			}
			if matched {
				result.Sinks = append(result.Sinks, nodeInfo(sink))
				result.Paths = append(result.Paths, graphPathFromCallPath(paths[0]))
			}
		}
	}
	result.PotentialFindings = potentialFindingsFromPaths(traced.PotentialPaths, nodeByID, req.SinkPatterns, filter, budget.limit)
	result.ScannedNodes = tracker.stats.scannedNodes
	result.ScannedEdges = tracker.stats.scannedEdges
	if tracker.stats.truncated {
		result.Truncated = true
		result.TruncationReason = tracker.stats.truncationReason
	}
	return result, nil
}
func auditGraphConfidence(filter toolscontract.ConfidenceFilter) querypolicy.ConfidenceFilter {
	return toGraphQueryConfidence(filter)
}
func potentialFindingsFromPaths(
	paths []graphquery.PotentialPath, nodes map[string]*basetypes.Node,
	patterns []string, filter toolscontract.ScopeFilter, limit int,
) []toolscontract.PotentialSinkFinding {
	findings := make([]toolscontract.PotentialSinkFinding, 0)
	for _, potential := range paths {
		edge := potential.BoundaryEdge
		if len(findings) >= limit || edge == nil || edge.Kind != basetypes.EdgeCalls || !unresolvedSinkMatches(edge, patterns) {
			continue
		}
		caller := nodes[edge.From]
		if caller == nil || !nodeMatchesScopeFilter(caller, filter) {
			continue
		}
		prefix := toolscontract.GraphPath{NodeIDs: append([]string(nil), potential.PrefixNodes...), Confidence: potential.Confidence, State: potential.Status}
		for _, prefixEdge := range potential.PrefixEdges {
			prefix.Edges = append(prefix.Edges, edgeInfo(prefixEdge))
			prefix.Explanations = append(prefix.Explanations, edgeDescription(prefixEdge.Kind))
		}
		prefix.Edges = append(prefix.Edges, edgeInfo(edge))
		prefix.Explanations = append(prefix.Explanations, edgeDescription(edge.Kind))
		prefix.Confidence = minCallPathConfidence(prefix.Confidence, callpath.EffectiveCallEdgeConfidence(edge))
		findings = append(findings, toolscontract.PotentialSinkFinding{
			Sink: potentialSinkInfo(edge), Path: prefix,
		})
	}
	return findings
}
func graphPathFromCallPath(path graphquery.CallPath) toolscontract.GraphPath {
	result := toolscontract.GraphPath{NodeIDs: append([]string(nil), path.Nodes...), Confidence: path.Confidence, ConfidenceSource: toolscontract.ConfidenceSourceOriginPolicy, State: string(path.State)}
	for _, edge := range path.Edges {
		result.Edges = append(result.Edges, edgeInfo(edge))
		result.Explanations = append(result.Explanations, edgeDescription(edge.Kind))
	}
	return result
}
func lastTruncationReason(reasons []string) string {
	if len(reasons) == 0 {
		return ""
	}
	return reasons[len(reasons)-1]
}
func minCallPathConfidence(left, right float64) float64 {
	if right <= 0 {
		return left
	}
	if left <= 0 || right < left {
		return right
	}
	return left
}
func unresolvedSinkMatches(edge *basetypes.Edge, patterns []string) bool {
	if edge == nil {
		return false
	}
	target := basetypes.ToNodeFromID(edge.To)
	importPath, importedName := target.PkgName, target.Name
	if edge.Meta != nil {
		if value, ok := edge.Meta[basetypes.MetaImportPath].(string); ok && value != "" {
			importPath = value
		}
		if value, ok := edge.Meta[basetypes.MetaImportedName].(string); ok && value != "" {
			importedName = value
		}
	}
	values := []string{target.ID, target.Name, target.Method, importedName}
	for _, candidate := range traverse.CandidateEvidenceFromEdge(edge) {
		values = append(values, candidate.CandidateID)
		for _, support := range candidate.Supports {
			values = append(values, support.ImportPath, support.ImportedName)
			if support.ImportPath != "" && support.ImportedName != "" {
				values = append(values, support.ImportPath+"."+support.ImportedName, support.ImportPath+"/"+support.ImportedName)
			}
		}
	}
	if importPath != "" && importedName != "" {
		values = append(values, importPath+"."+importedName, importPath+"/"+importedName)
	}
	for _, pattern := range patterns {
		for _, value := range values {
			if value == pattern {
				return true
			}
			if value != "" {
				if matched, _ := path.Match(pattern, value); matched {
					return true
				}
			}
		}
	}
	return false
}
func potentialSinkInfo(edge *basetypes.Edge) toolscontract.PotentialSinkInfo {
	target := basetypes.ToNodeFromID(edge.To)
	info := toolscontract.PotentialSinkInfo{
		Edge:         edgeInfo(edge),
		ImportPath:   target.PkgName,
		ImportedName: target.Name,
		CallName:     target.Name,
		Confidence:   callpath.EffectiveCallEdgeConfidence(edge),
		Reason:       basetypes.ResolverReasonCrossFileOrDynamic,
	}
	if edge.Meta != nil {
		if value, ok := edge.Meta[basetypes.MetaImportPath].(string); ok && value != "" {
			info.ImportPath = value
		}
		if value, ok := edge.Meta[basetypes.MetaImportedName].(string); ok && value != "" {
			info.ImportedName = value
			info.CallName = value
		}
		if value, ok := edge.Meta[basetypes.MetaResolverReason].(string); ok && value != "" {
			info.Reason = value
		}
		info.Candidates = append(info.Candidates, traverse.CandidateEvidenceFromEdge(edge)...)
	}
	return info
}

// FindSourceToSinkCandidates finds static data-flow candidates from caller-specified patterns.
func (s *Service) FindSourceToSinkCandidates(ctx context.Context, req toolscontract.SourceSinkCandidatesRequest) (toolscontract.SourceSinkCandidatesResult, error) {
	if len(req.SourcePatterns) == 0 || len(req.SinkPatterns) == 0 {
		return toolscontract.SourceSinkCandidatesResult{}, toolscontract.ErrEmptyQuery
	}
	budget := normalizeBudget(req.Limit, req.MaxDepth, req.ScanBudget)
	tracker := newQueryBudgetTracker(budget.scanBudget)
	candidateLimit := positiveOrDefault(req.CandidateLimit, budget.limit)
	allNodes, err := queryDataflowAnchorNodes(ctx, s.store)
	if err != nil {
		return toolscontract.SourceSinkCandidatesResult{}, err
	}
	filter := requestScopeFilter(req.WorkspaceID, req.RepoPrefix, req.ProjectID, req.ScopeID, req.Package, req.Language)
	sources := matchingSourceNodes(allNodes, req.SourcePatterns, filter, candidateLimit, tracker)
	sinks := matchingNodes(allNodes, req.SinkPatterns, filter, candidateLimit, tracker)
	result := toolscontract.SourceSinkCandidatesResult{ScannedNodes: tracker.stats.scannedNodes}
	for _, source := range sources {
		for _, sink := range sinks {
			if len(result.Candidates) >= budget.limit || tracker.remaining == 0 {
				reason := truncationLimit
				if tracker.remaining == 0 {
					reason = truncationScanBudget
				}
				result.Truncated, result.TruncationReason = true, reason
				return result, nil
			}
			paths, err := s.FindDataflowPaths(ctx, toolscontract.DataflowPathsRequest{SourceIDs: []string{source.ID}, TargetIDs: []string{sink.ID}, WorkspaceID: req.WorkspaceID, RepoPrefix: req.RepoPrefix, ProjectID: req.ProjectID, ScopeID: req.ScopeID, Package: req.Package, Language: req.Language, MaxDepth: budget.maxDepth, Limit: budget.limit, ScanBudget: tracker.remaining, Confidence: req.Confidence})
			if err != nil {
				return result, err
			}
			result.ScannedNodes += paths.ScannedNodes
			result.ScannedEdges += paths.ScannedEdges
			tracker.consumeResult(paths.ScannedNodes, paths.ScannedEdges, paths.Truncated, paths.TruncationReason)
			if len(paths.Paths) > 0 {
				result.Candidates = append(result.Candidates, toolscontract.SourceSinkCandidate{Source: nodeInfo(source), Sink: nodeInfo(sink), Paths: paths.Paths})
			}
			if paths.Truncated {
				result.Truncated, result.TruncationReason = true, paths.TruncationReason
			}
		}
	}
	return result, nil
}
func matchingNodes(nodes []*basetypes.Node, patterns []string, filter toolscontract.ScopeFilter, limit int, tracker *queryBudgetTracker) []*basetypes.Node {
	out := make([]*basetypes.Node, 0)
	for _, node := range nodes {
		if !tracker.allowNode() {
			break
		}
		if !nodeMatchesScopeFilter(node, filter) || !matchesAny(node, patterns) {
			continue
		}
		out = append(out, node)
		if len(out) >= limit {
			tracker.stats.truncate(truncationLimit)
			break
		}
	}
	sortNodes(out)
	return out
}

func matchesAny(node *basetypes.Node, patterns []string) bool {
	for _, pattern := range patterns {
		if nodeMatches(node, pattern) {
			return true
		}
	}
	return false
}
func nodeMatches(node *basetypes.Node, pattern string) bool {
	if node == nil {
		return false
	}
	for _, value := range []string{node.ID, node.QualName, node.Name} {
		if patternMatchesValue(pattern, value) {
			return true
		}
	}
	return false
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if value != "" {
			return value
		}
	}
	return ""
}
