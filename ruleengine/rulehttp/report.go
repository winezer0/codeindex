package rulehttp

import (
	"fmt"

	"github.com/winezer0/codeindex/ruleengine/engine"
	"github.com/winezer0/codeindex/ruleengine/finding"
	"github.com/winezer0/codeindex/ruleengine/plan"
	"github.com/winezer0/codeindex/ruleengine/rule"
	"github.com/winezer0/codeindex/tools/toolscontract"
)

const noApplicableRulesSummary = "Rule scan: no_applicable_rules (no rules matched the selected files)"

// ScanResponse preserves generic deterministic evidence for the shared rule pages.
// Application-specific classification and verification remain the host's responsibility.
func ScanResponse(rules *rule.RuleSet, result *engine.ScanExecutionReport, runErr error) map[string]any {
	candidates := make([]map[string]any, 0, len(result.Findings))
	for position, item := range result.Findings {
		candidates = append(candidates, scanCandidate(item, position))
	}
	incomplete := make([]map[string]any, 0)
	for _, failure := range append(append([]engine.TargetFailure{}, result.Failures...), result.Diagnostics...) {
		incomplete = append(incomplete, map[string]any{"engine": "rule", "rule_id": failure.RuleID, "code": failure.Code, "message": failure.Message, "evidence": failure.NativeExecution})
	}
	report := map[string]any{"summary": fmt.Sprintf("Rule scan: %d candidates", len(candidates)), "rules": rules.Rules,
		"candidates": map[string]any{"candidates": candidates}, "incomplete_analyses": incomplete, "rule_scan_executions": []*engine.ScanExecutionReport{result}}
	if runErr == nil && result.Selection.CandidateCount > 0 && result.Selection.SelectedCount == 0 {
		report["summary"] = noApplicableRulesSummary
		report["rule_selection_outcome"] = plan.NoApplicableRules
	}
	response := map[string]any{"report": report}
	report["rule_sources"] = rules.Sources
	if runErr != nil {
		response["partial_error"] = runErr.Error()
	}
	return response
}

// scanCandidate maps exact text and graph paths without losing the native finding.
func scanCandidate(item *finding.Finding, position int) map[string]any {
	location := scanLocation(item)
	evidence := make([]map[string]any, 0)
	if item.MatchedText != "" {
		evidence = append(evidence, map[string]any{"role": "match", "type": "rule_match", "matched_text": item.MatchedText, "snippet": item.ContextText, "location": location, "pattern": item.PatternUsed})
	}
	if path := scanPath(item); path != nil {
		evidence = append(evidence, path)
		if item.MatchedText != "" {
			evidence[0]["path_id"] = scanPathID(item)
		}
	}
	for _, snippet := range item.SourceSnippets {
		evidence = append(evidence, map[string]any{"role": "context", "type": "source_code", "snippet": snippet.Content, "location": map[string]any{"file_path": snippet.FilePath, "line_start": snippet.StartLine, "line_end": snippet.EndLine}})
	}
	status := "detected"
	if item.QueryShape == finding.QueryShapeSinkOnly {
		status = "sink_only"
	}
	if item.QueryShape == finding.QueryShapeSourceOnly {
		status = "source_only"
	}
	return map[string]any{"id": fmt.Sprintf("rule-result-%d", position), "status": status, "type": item.Category, "rule_id": item.RuleID, "rule_name": item.RuleName, "rule_type": item.RuleType, "locate": item.Locate, "query_shape": item.QueryShape, "source_proven": item.SourceProven, "evidence_status": item.EvidenceStatus, "severity": item.Severity, "location": location, "evidence": evidence, "raw_finding": item}
}

// scanLocation walks upstream from the observed endpoint until source evidence is available.
func scanLocation(item *finding.Finding) map[string]any {
	location := map[string]any{"file_path": item.FilePath, "line_start": item.StartLine, "line_end": item.EndLine}
	if item.FilePath != "" {
		return location
	}
	endpoint := item.Target
	if item.QueryShape == finding.QueryShapeSourceOnly {
		endpoint = scanRoot(item)
	}
	if endpoint == nil {
		endpoint = scanRoot(item)
	}
	if endpoint != nil {
		location = map[string]any{"file_path": endpoint.FilePath, "line_start": endpoint.StartLine, "line_end": endpoint.EndLine}
		if endpoint.FilePath != "" && endpoint.StartLine > 0 {
			return location
		}
	}
	start := -1
	for index, hop := range item.Path {
		if endpoint != nil && ((hop.To != nil && hop.To.ID == endpoint.ID) || (hop.From != nil && hop.From.ID == endpoint.ID)) {
			start = index
		}
	}
	for index := start; index >= 0; index-- {
		hop := item.Path[index]
		if edge := hop.Edge; edge != nil && edge.SourceFile != "" && edge.Line > 0 {
			return map[string]any{"file_path": edge.SourceFile, "line_start": edge.Line, "line_end": edge.Line}
		}
		if node := hop.From; node != nil && node.FilePath != "" && node.StartLine > 0 {
			return map[string]any{"file_path": node.FilePath, "line_start": node.StartLine, "line_end": node.EndLine}
		}
	}
	return location
}

// scanPath preserves path nodes, edge provenance and uncertainty for graph inspection.
func scanPath(item *finding.Finding) map[string]any {
	ids := make([]string, 0)
	nodes := map[string]*toolscontract.NodeInfo{}
	edges := make([]*toolscontract.EdgeInfo, 0, len(item.Path))
	for _, hop := range item.Path {
		if hop.From != nil {
			nodes[hop.From.ID] = hop.From
			if len(ids) == 0 {
				ids = append(ids, hop.From.ID)
			}
		}
		if hop.To != nil {
			nodes[hop.To.ID] = hop.To
			ids = append(ids, hop.To.ID)
		}
		if hop.Edge != nil {
			edges = append(edges, hop.Edge)
		}
	}
	if len(ids) == 0 {
		root := scanRoot(item)
		if root == nil || root.ID == "" {
			return nil
		}
		ids = append(ids, root.ID)
		nodes[root.ID] = root
	}
	return map[string]any{"role": "flow", "type": "graph_path", "graph_nodes": nodes, "graph_path": map[string]any{"id": scanPathID(item), "node_ids": ids, "edges": edges, "confidence": item.Confidence, "confidence_source": "rule", "state": item.ResolutionState}}
}

// scanRoot retains an observed endpoint without inventing a connection between two nodes.
func scanRoot(item *finding.Finding) *toolscontract.NodeInfo {
	for _, node := range []*toolscontract.NodeInfo{item.Subject, item.Target} {
		if node != nil && node.ID != "" && node.ID == item.RootID {
			return node
		}
	}
	switch item.QueryShape {
	case finding.QueryShapeSourceOnly:
		return item.Subject
	case finding.QueryShapeSinkOnly:
		return item.Target
	default:
		return nil
	}
}

// scanPathID ties retained graph evidence to the rule identity and semantic path.
func scanPathID(item *finding.Finding) string {
	path := item.Path
	if len(path) == 0 {
		if root := scanRoot(item); root != nil {
			path = []finding.PathHop{{From: root}}
		}
	}
	return item.RuleID + ":" + finding.SemanticPathID(path)
}
