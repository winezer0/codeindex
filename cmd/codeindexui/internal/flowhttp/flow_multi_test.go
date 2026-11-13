package flowhttp

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graphquery"
	querypolicy "github.com/winezer0/codeindex/graph/graphquery/policy"
	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

func TestFlowPathAccumulatorAnnotatesAndBoundsPaths(t *testing.T) {
	budget := newFlowPathBudget(1)
	collector := newFlowPathAccumulator(budget)
	collector.add([]flowPath{{}, {}}, flowPathMeta{RootID: "root", SourceID: "source", TargetID: "target"}, toolscontract.QueryTruncation{}, 0)

	if len(collector.paths) != 1 || !collector.truncation.Truncated {
		t.Fatalf("paths = %d, truncation = %+v", len(collector.paths), collector.truncation)
	}
	path := collector.paths[0]
	if path.RootID != "root" || path.SourceID != "source" || path.TargetID != "target" {
		t.Fatalf("path metadata = %+v", path)
	}
}

func TestFlowResultCollectorSeparatesCallAndDataPathBudgets(t *testing.T) {
	collector := newFlowResultCollector(nil, nil, 1)
	collector.addSearch(SearchResponse{Paths: []flowPath{{}}, DataPaths: []flowPath{{}}}, flowPathMeta{SourceID: "source", TargetID: "target"})

	if len(collector.paths.paths) != 1 || len(collector.dataPaths) != 1 || collector.paths.truncation.Truncated {
		t.Fatalf("call paths = %d, data paths = %d, truncation = %+v", len(collector.paths.paths), len(collector.dataPaths), collector.paths.truncation)
	}
}

func TestFlowResultCollectorReportsClassificationCounts(t *testing.T) {
	collector := newFlowResultCollector(nil, nil, 4)
	collector.addSearch(SearchResponse{
		Paths:     []flowPath{{Classification: toolscontract.FlowPathExecutionOnly, State: querypolicy.StateResolved}, {Classification: toolscontract.FlowPathExecutionOnly, State: querypolicy.StatePotential}},
		DataPaths: []flowPath{{Classification: basetypes.ValueProofVerified}},
	}, flowPathMeta{})
	result := collector.response()
	require.Equal(t, &flowPathCounts{Verified: 1}, result.PathCounts)
	require.Equal(t, &callPathCounts{Resolved: 1, Candidate: 1}, result.CallPathCounts)
	if result.PathCountsScope != flowPathCountsScopeShown {
		t.Fatalf("path counts scope = %q, want %q", result.PathCountsScope, flowPathCountsScopeShown)
	}
}

func TestFlowSearchResponseMarksPathCountsAsShown(t *testing.T) {
	response := SearchResponse{PathCounts: &flowPathCounts{Verified: 1}, PathCountsScope: flowPathCountsScopeShown}
	encoded, err := json.Marshal(response)
	if err != nil {
		t.Fatal(err)
	}
	if string(encoded) == "" || !containsJSONField(encoded, "path_counts_scope", "shown") {
		t.Fatalf("response JSON = %s", encoded)
	}
}

// TestFlowSummariesSeparateResolutionFromPropagation preserves both dimensions after filtering.
func TestFlowSummariesSeparateResolutionFromPropagation(t *testing.T) {
	paths := []flowPath{
		{State: querypolicy.StateResolved, Classification: toolscontract.FlowPathExecutionOnly},
		{State: querypolicy.StatePotential, Classification: toolscontract.FlowPathExecutionOnly},
		{State: querypolicy.StateUnresolved, Classification: toolscontract.FlowPathExecutionOnly},
		{Classification: toolscontract.FlowPathExecutionOnly},
		{State: basetypes.QueryResolutionState("unsupported"), Classification: toolscontract.FlowPathExecutionOnly},
	}
	view := flowResult{Profile: basetypes.FlowCall, Paths: paths}
	refreshFlowCounts(&view)
	require.Equal(t, &callPathCounts{Resolved: 1, Candidate: 1, Unresolved: 1, Unknown: 2}, view.CallPathCounts)
	require.Nil(t, view.PathCounts)
	view.Paths = view.Paths[1:2]
	refreshFlowCounts(&view)
	require.Equal(t, &callPathCounts{Candidate: 1}, view.CallPathCounts)
	view.Profile = basetypes.FlowTaint
	view.Paths = append(view.Paths, flowPath{Classification: basetypes.ValueProofCandidate})
	refreshFlowCounts(&view)
	require.Nil(t, view.CallPathCounts)
	require.Equal(t, &flowPathCounts{Candidate: 1}, view.PathCounts)
	view.Paths = nil
	refreshFlowCounts(&view)
	require.Nil(t, view.PathCounts)
	require.Empty(t, view.PathCountsScope)
}

// TestDataCompletenessDoesNotInheritCallLoss retains only data-query incompleteness.
func TestDataCompletenessDoesNotInheritCallLoss(t *testing.T) {
	for _, test := range []struct {
		name             string
		part             flowResult
		search, coverage bool
	}{
		{name: "complete_negative", part: flowResult{Gaps: []string{graphquery.GapNoPath}}},
		{name: "binding_missing", part: flowResult{Gaps: []string{graphquery.GapCallerMissing}}, coverage: true},
		{name: "bounded", part: flowResult{Truncation: toolscontract.QueryTruncation{Truncated: true}}, search: true},
		{name: "both", part: flowResult{Truncation: toolscontract.QueryTruncation{Truncated: true}, Gaps: []string{graphquery.GapCallerMissing}}, search: true, coverage: true},
		{name: "path_budget", part: flowResult{Paths: []flowPath{{}, {}}}, search: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			collector := newFlowResultCollector(nil, nil, 1)
			collector.addFlow(flowResult{Truncation: toolscontract.QueryTruncation{Truncated: true}, Gaps: []string{graphquery.GapCallerMissing}}, flowPathMeta{})
			collector.addData(test.part, flowPathMeta{})
			d := collector.response().diagnosticsFor(basetypes.FlowTaint)
			require.Equal(t, test.search, d.Truncation.Truncated)
			require.Equal(t, test.coverage, d.CoverageLimited)
		})
	}
}

func containsJSONField(encoded []byte, field, value string) bool {
	needle := `"` + field + `":"` + value + `"`
	return string(encoded) != "" && strings.Contains(string(encoded), needle)
}
