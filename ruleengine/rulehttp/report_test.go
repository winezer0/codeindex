package rulehttp

import (
	"encoding/json"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/ruleengine/engine"
	"github.com/winezer0/codeindex/ruleengine/finding"
	"github.com/winezer0/codeindex/ruleengine/pathmatch"
	"github.com/winezer0/codeindex/ruleengine/plan"
	"github.com/winezer0/codeindex/ruleengine/rule"
	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

// TestScanResponseEmptySelection distinguishes successful selection from zero findings after scanning.
func TestScanResponseEmptySelection(t *testing.T) {
	result := &engine.ScanExecutionReport{Selection: plan.SelectionSummary{CandidateCount: 10, ExcludedCount: 10}}
	report := ScanResponse(&rule.RuleSet{}, result, nil)["report"].(map[string]any)
	require.Equal(t, noApplicableRulesSummary, report["summary"])
	require.Equal(t, plan.NoApplicableRules, report["rule_selection_outcome"])
	failed := ScanResponse(&rule.RuleSet{}, result, errors.New("selection failed"))
	require.Equal(t, "selection failed", failed["partial_error"])
	require.NotContains(t, failed["report"], "rule_selection_outcome")
}

// TestScanLocationWalksUpstream preserves exact source and finds the nearest local ancestor.
func TestScanLocationWalksUpstream(t *testing.T) {
	local := &toolscontract.NodeInfo{ID: "local", FilePath: "pkg/conf/conf.go", StartLine: 45, EndLine: 100}
	wrapper := &toolscontract.NodeInfo{ID: "wrapper"}
	sink := &toolscontract.NodeInfo{ID: "external-sink"}
	path := []finding.PathHop{{From: local, To: wrapper}, {From: wrapper, To: sink}}
	for _, test := range []struct {
		name       string
		item       finding.Finding
		file       string
		start, end int
	}{
		{name: "nearest ancestor", item: finding.Finding{Target: sink, Path: path}, file: local.FilePath, start: 45, end: 100},
		{name: "local callsite", item: finding.Finding{Target: sink, Path: []finding.PathHop{{From: local, To: wrapper, Edge: &toolscontract.EdgeInfo{SourceFile: "pkg/conf/conf.go", Line: 82}}, {From: wrapper, To: sink}}}, file: local.FilePath, start: 82, end: 82},
		{name: "exact match wins", item: finding.Finding{FilePath: "exact.go", StartLine: 8, EndLine: 9, Target: sink, Path: path}, file: "exact.go", start: 8, end: 9},
		{name: "endpoint wins", item: finding.Finding{Target: local, Path: path}, file: local.FilePath, start: 45, end: 100},
		{name: "all external", item: finding.Finding{Target: sink, Path: []finding.PathHop{{From: wrapper, To: sink}}}},
		{name: "unrelated path", item: finding.Finding{Target: &toolscontract.NodeInfo{ID: "other"}, Path: path}},
		{name: "no endpoint", item: finding.Finding{}},
		{name: "zero line skipped", item: finding.Finding{Target: sink, Path: []finding.PathHop{{From: local, To: sink, Edge: &toolscontract.EdgeInfo{SourceFile: "invalid.go"}}}}, file: local.FilePath, start: 45, end: 100},
	} {
		t.Run(test.name, func(t *testing.T) {
			expected := map[string]any{"file_path": test.file, "line_start": test.start, "line_end": test.end}
			require.Equal(t, expected, scanLocation(&test.item))
			require.Equal(t, expected, scanCandidate(&test.item, 0)["location"])
		})
	}
}

// TestScanResponsePreservesRootOnlyEvidence projects native single-node results into the UI contract.
func TestScanResponsePreservesRootOnlyEvidence(t *testing.T) {
	for _, shape := range []finding.QueryShape{finding.QueryShapeSourceOnly, finding.QueryShapeSinkOnly} {
		t.Run(string(shape), func(t *testing.T) {
			current := rule.Rule{ID: "root-rule", Name: "root rule", Mode: rule.ModeCF, Locate: rule.LocateNode}
			items := make([]*finding.Finding, 0, 2)
			for _, name := range []string{"first", "second"} {
				node := &toolscontract.NodeInfo{ID: name, Name: name, FilePath: "main.go", StartLine: 3, EndLine: 4}
				candidate := pathmatch.Candidate{RootID: name, SourceIndex: -1, SinkIndex: 0,
					Path: toolscontract.GraphPath{NodeIDs: []string{name}}, Nodes: map[string]*toolscontract.NodeInfo{name: node}}
				if shape == finding.QueryShapeSourceOnly {
					candidate.SourceIndex, candidate.SinkIndex = 0, -1
				}
				item := finding.Project(finding.Projection{Rule: &current, Candidate: candidate,
					Source: finding.Endpoint{Node: node}, Sink: finding.Endpoint{Node: node}})
				require.Empty(t, item.Path)
				items = append(items, item)
			}
			data, err := json.Marshal(ScanResponse(&rule.RuleSet{Rules: []rule.Rule{current}}, &engine.ScanExecutionReport{Findings: items}, nil))
			require.NoError(t, err)
			var decoded map[string]any
			require.NoError(t, json.Unmarshal(data, &decoded))
			candidates := decoded["report"].(map[string]any)["candidates"].(map[string]any)["candidates"].([]any)
			pathIDs := make([]string, 0, len(candidates))
			for index, value := range candidates {
				item := value.(map[string]any)
				require.Equal(t, string(shape), item["status"])
				require.Equal(t, toolscontract.FlowPathCandidate, item["evidence_status"])
				require.Equal(t, false, item["source_proven"])
				require.Equal(t, "main.go", item["location"].(map[string]any)["file_path"])
				evidence := item["evidence"].([]any)
				require.Len(t, evidence, 1)
				graph := evidence[0].(map[string]any)
				path := graph["graph_path"].(map[string]any)
				require.Equal(t, []any{items[index].RootID}, path["node_ids"])
				require.Empty(t, path["edges"])
				require.Equal(t, items[index].RootID, graph["graph_nodes"].(map[string]any)[items[index].RootID].(map[string]any)["name"])
				pathIDs = append(pathIDs, path["id"].(string))
			}
			require.NotEqual(t, pathIDs[0], pathIDs[1])
		})
	}
}

// TestScanResponsePreservesEvidence exercises the shared UI's actual JSON contract.
func TestScanResponsePreservesEvidence(t *testing.T) {
	from := &toolscontract.NodeInfo{ID: "source", Name: "Source", FilePath: "main.go", StartLine: 1}
	to := &toolscontract.NodeInfo{ID: "sink", Name: "Sink", FilePath: "main.go", StartLine: 5}
	edge := &toolscontract.EdgeInfo{From: from.ID, To: to.ID, Kind: basetypes.EdgeCalls, SourceFile: "main.go", Line: 3, Origin: "syntax"}
	item := &finding.Finding{RuleID: "one", RuleName: "duplicate name", RuleType: rule.ModeCF, Target: to,
		QueryShape: finding.QueryShapeSinkOnly, MatchedText: "Sink()", PatternUsed: "Sink", Confidence: 0.8,
		Path:           []finding.PathHop{{From: from, Edge: edge, To: to}},
		SourceSnippets: []finding.SourceSnippet{{FilePath: "main.go", StartLine: 3, EndLine: 3, Content: "Sink()"}}}
	sources := map[string]rule.RuleSource{"one": {Origin: "user", Revision: "revision", BuiltinRevision: "original"}}
	rules := &rule.RuleSet{Rules: []rule.Rule{{ID: "one", Name: "duplicate name"}}, Sources: sources}
	result := &engine.ScanExecutionReport{Findings: []*finding.Finding{item},
		Diagnostics: []engine.TargetFailure{{RuleID: "one", Code: "bounded", Message: "query incomplete"}}}
	data, err := json.Marshal(ScanResponse(rules, result, errors.New("partial")))
	require.NoError(t, err)
	var decoded map[string]any
	require.NoError(t, json.Unmarshal(data, &decoded))
	require.Equal(t, "partial", decoded["partial_error"])
	report := decoded["report"].(map[string]any)
	require.Equal(t, map[string]any{"one": map[string]any{"origin": "user", "revision": "revision", "builtin_revision": "original"}}, report["rule_sources"])
	candidate := report["candidates"].(map[string]any)["candidates"].([]any)[0].(map[string]any)
	require.Equal(t, "one", candidate["rule_id"])
	require.Equal(t, "duplicate name", candidate["rule_name"])
	require.Equal(t, "sink_only", candidate["status"])
	require.Equal(t, map[string]any{"file_path": "main.go", "line_start": float64(5), "line_end": float64(0)}, candidate["location"])
	evidence := candidate["evidence"].([]any)
	match := evidence[0].(map[string]any)
	require.Equal(t, "Sink()", match["matched_text"])
	path := evidence[1].(map[string]any)["graph_path"].(map[string]any)
	require.Equal(t, []any{"source", "sink"}, path["node_ids"])
	require.NotEmpty(t, path["id"])
	require.Equal(t, path["id"], match["path_id"])
	require.Equal(t, "syntax", path["edges"].([]any)[0].(map[string]any)["origin"])
	require.Equal(t, "Sink()", evidence[2].(map[string]any)["snippet"])
	require.Len(t, report["incomplete_analyses"], 1)
	item.RuleID = "two"
	require.NotEqual(t, path["id"], scanPathID(item))
}
