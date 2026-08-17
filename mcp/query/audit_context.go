package query

import (
	"path"
	"strings"

	"github.com/winezer0/parser/basetypes"
)

// GetAuditContext returns bounded graph evidence around a symbol, entry point, or file.
func (s *Service) GetAuditContext(req AuditContextRequest) (AuditContextResult, error) {
	anchor, err := s.auditAnchor(req)
	if err != nil {
		return AuditContextResult{}, err
	}
	limit := clampLimit(req.Limit)
	budget := normalizeBudget(limit, req.MaxDepth, req.ScanBudget)
	tracker := newQueryBudgetTracker(budget.scanBudget)
	result := AuditContextResult{Anchor: &anchor}
	context, err := s.GetSymbolContext(SymbolContextRequest{ID: anchor.ID, MaxEdges: limit})
	if err != nil {
		return AuditContextResult{}, err
	}
	if !req.IncludeDataflow {
		context.DataFlows = nil
	}
	result.SymbolContext = &context
	callers, err := s.FindCallers(CallQueryRequest{Symbol: anchor.ID, Depth: budget.maxDepth, Limit: limit, ScanBudget: tracker.remaining})
	if err != nil {
		return AuditContextResult{}, err
	}
	tracker.consumeResult(callers.ScannedNodes, callers.ScannedEdges, callers.Truncated, callers.TruncationReason)
	if tracker.remaining == 0 {
		result.Callers = &callers
		result.Truncated = true
		result.Uncertainties = []string{"shared_scan_budget_exhausted"}
		return result, nil
	}
	callees, err := s.FindCallees(CallQueryRequest{Symbol: anchor.ID, Depth: budget.maxDepth, Limit: limit, ScanBudget: tracker.remaining})
	if err != nil {
		return AuditContextResult{}, err
	}
	tracker.consumeResult(callees.ScannedNodes, callees.ScannedEdges, callees.Truncated, callees.TruncationReason)
	if tracker.remaining == 0 {
		result.Callers, result.Callees = &callers, &callees
		result.Truncated = true
		result.Uncertainties = []string{"shared_scan_budget_exhausted"}
		return result, nil
	}
	impact, err := s.DependencyImpact(DependencyImpactRequest{Target: anchor.ID, MaxDepth: budget.maxDepth, Limit: limit, ScanBudget: tracker.remaining})
	if err != nil {
		return AuditContextResult{}, err
	}
	result.Callers, result.Callees, result.Impact = &callers, &callees, &impact
	tracker.consumeResult(impact.ScannedNodes, impact.ScannedEdges, impact.Truncated, impact.TruncationReason)
	if tracker.remaining == 0 {
		result.Truncated = true
		result.Uncertainties = []string{"shared_scan_budget_exhausted"}
		return result, nil
	}
	result.Truncated = callers.Truncated || callees.Truncated || impact.Truncated
	result.Uncertainties = append(result.Uncertainties, context.Uncertainties...)
	if anchor.FilePath != "" {
		summary, summaryErr := s.GetFileSummary(FileSummaryRequest{FilePath: anchor.FilePath, Limit: limit, ScanBudget: tracker.remaining})
		if summaryErr == nil {
			result.FileSummary = &summary
			tracker.consumeResult(summary.ScannedNodes, summary.ScannedEdges, summary.Truncated, summary.TruncationReason)
			result.Truncated = result.Truncated || summary.Truncated
		}
	}
	entrypoints, entryErr := s.FindEntrypoints(FindEntrypointsRequest{RepoPrefix: anchor.RepoPrefix, Limit: limit, ScanBudget: tracker.remaining})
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

func (s *Service) auditAnchor(req AuditContextRequest) (NodeInfo, error) {
	query := firstNonEmpty(req.Entry, req.Symbol)
	if query != "" {
		node, err := s.resolveNode(query)
		return nodeInfo(node), err
	}
	if req.FilePath == "" {
		return NodeInfo{}, ErrEmptyQuery
	}
	nodes := readFileNodes(s.store, req.FilePath)
	if len(nodes) == 0 {
		return NodeInfo{}, ErrNodeNotFound
	}
	sortNodes(nodes)
	return nodeInfo(nodes[0]), nil
}

// FindReachableSinks finds caller-provided sink patterns reachable from an entry.
func (s *Service) FindReachableSinks(req ReachableSinksRequest) (ReachableSinksResult, error) {
	if req.Entry == "" || len(req.SinkPatterns) == 0 {
		return ReachableSinksResult{}, ErrEmptyQuery
	}
	root, err := s.resolveNode(req.Entry)
	if err != nil {
		return ReachableSinksResult{}, err
	}
	budget := normalizeBudget(req.Limit, req.MaxDepth, req.ScanBudget)
	tracker := newQueryBudgetTracker(budget.scanBudget)
	sinks := matchingNodes(readAllNodes(s.store), req.SinkPatterns, "", "", budget.limit, tracker)
	result := ReachableSinksResult{Root: nodeInfo(root)}
	for _, sink := range sinks {
		if len(result.Sinks) >= budget.limit {
			result.Truncated, result.TruncationReason = true, truncationLimit
			break
		}
		if tracker.remaining == 0 {
			result.Truncated, result.TruncationReason = true, truncationScanBudget
			break
		}
		pathResult, pathErr := s.TraceCallPath(CallPathRequest{Source: root.ID, Target: sink.ID, MaxDepth: budget.maxDepth, Limit: 1, ScanBudget: tracker.remaining})
		result.ScannedNodes += pathResult.ScannedNodes
		result.ScannedEdges += pathResult.ScannedEdges
		tracker.consumeResult(pathResult.ScannedNodes, pathResult.ScannedEdges, pathResult.Truncated, pathResult.TruncationReason)
		for _, gap := range pathResult.Gaps {
			result.Gaps = append(result.Gaps, Gap{Code: gap.Code, From: gap.From, To: gap.To, Kind: gap.Kind, Origin: gap.Origin, Tier: gap.Tier, Via: gap.Via, Truncated: gap.Truncated, LowerBound: gap.LowerBound})
		}
		if pathErr != nil || len(pathResult.Paths) == 0 {
			continue
		}
		result.Sinks = append(result.Sinks, nodeInfo(sink))
		result.Paths = append(result.Paths, pathResult.Paths[0])
		if pathResult.Truncated {
			result.Truncated, result.TruncationReason = true, pathResult.TruncationReason
		}
	}
	return result, nil
}

// FindSourceToSinkCandidates finds static data-flow candidates from caller-specified patterns.
func (s *Service) FindSourceToSinkCandidates(req SourceSinkCandidatesRequest) (SourceSinkCandidatesResult, error) {
	if len(req.SourcePatterns) == 0 || len(req.SinkPatterns) == 0 {
		return SourceSinkCandidatesResult{}, ErrEmptyQuery
	}
	budget := normalizeBudget(req.Limit, req.MaxDepth, req.ScanBudget)
	tracker := newQueryBudgetTracker(budget.scanBudget)
	candidateLimit := positiveOrDefault(req.CandidateLimit, budget.limit)
	sources := matchingNodes(readAllNodes(s.store), req.SourcePatterns, req.RepoPrefix, req.Language, candidateLimit, tracker)
	sinks := matchingNodes(readAllNodes(s.store), req.SinkPatterns, req.RepoPrefix, req.Language, candidateLimit, tracker)
	result := SourceSinkCandidatesResult{ScannedNodes: tracker.stats.scannedNodes}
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
			paths, err := s.FindDataflowPaths(DataflowPathsRequest{SourceIDs: []string{source.ID}, TargetIDs: []string{sink.ID}, MaxDepth: budget.maxDepth, Limit: budget.limit, ScanBudget: tracker.remaining, MinTier: req.MinTier})
			if err != nil {
				return result, err
			}
			result.ScannedNodes += paths.ScannedNodes
			result.ScannedEdges += paths.ScannedEdges
			tracker.consumeResult(paths.ScannedNodes, paths.ScannedEdges, paths.Truncated, paths.TruncationReason)
			if len(paths.Paths) > 0 {
				result.Candidates = append(result.Candidates, SourceSinkCandidate{Source: nodeInfo(source), Sink: nodeInfo(sink), Paths: paths.Paths})
			}
			if paths.Truncated {
				result.Truncated, result.TruncationReason = true, paths.TruncationReason
			}
		}
	}
	return result, nil
}

func matchingNodes(nodes []*basetypes.Node, patterns []string, repo, language string, limit int, tracker *queryBudgetTracker) []*basetypes.Node {
	out := make([]*basetypes.Node, 0)
	for _, node := range nodes {
		if !tracker.allowNode() {
			break
		}
		if !nodeAllowed(node, repo, language, nil) || !matchesAny(node, patterns) {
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
	pattern = strings.TrimSpace(pattern)
	if pattern == "" {
		return false
	}
	for _, value := range []string{node.ID, node.QualName, node.Name} {
		if value == pattern {
			return true
		}
		if ok, _ := path.Match(pattern, value); ok {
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
