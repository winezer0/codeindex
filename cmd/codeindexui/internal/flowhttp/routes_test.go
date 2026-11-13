package flowhttp

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/winezer0/parser/basetypes"
)

func TestFlowSearchRequestDefaultsAndValidatesFlowModes(t *testing.T) {
	tests := []struct {
		name string
		body string
		call bool
		data bool
	}{
		{name: "omitted", body: `{}`, call: true, data: true},
		{name: "call disabled", body: `{"include_call_flow":false}`, call: false, data: true},
		{name: "data disabled", body: `{"include_data_flow":false}`, call: true, data: false},
		{name: "legacy data flag", body: `{"include_dataflow":false}`, call: true, data: false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			var request flowSearchRequest
			if err := json.Unmarshal([]byte(test.body), &request); err != nil {
				t.Fatal(err)
			}
			if err := request.normalizeFlowSearchRequest(); err != nil {
				t.Fatal(err)
			}
			if request.IncludeCallFlow != test.call || request.IncludeDataFlow != test.data {
				t.Fatalf("flow modes = call:%t data:%t", request.IncludeCallFlow, request.IncludeDataFlow)
			}
		})
	}
	var disabled flowSearchRequest
	if err := json.Unmarshal([]byte(`{"include_call_flow":false,"include_data_flow":false}`), &disabled); err != nil {
		t.Fatal(err)
	}
	if err := disabled.normalizeFlowSearchRequest(); err == nil {
		t.Fatal("expected disabled flow modes to be rejected")
	}
}

func TestNewPairPathRequestPreservesSharedQueryContract(t *testing.T) {
	request := httptest.NewRequest(http.MethodGet, "/api/codegraph/graph/source-sink?workspace_id=workspace&repo_prefix=repo&project_id=project&scope_id=scope", nil)
	got := newPairPathRequest(request, []string{"source"}, []string{"sink"}, basetypes.FlowGraph, []string{"calls"}, 12, 50, flowConfidenceFilter{Origins: []string{"ast"}})

	if len(got.SourceIDs) != 1 || got.SourceIDs[0] != "source" || len(got.TargetIDs) != 1 || got.TargetIDs[0] != "sink" {
		t.Fatalf("endpoints = %v -> %v", got.SourceIDs, got.TargetIDs)
	}
	if got.Profile != basetypes.FlowGraph || got.MaxDepth != 12 || got.Limit != 50 {
		t.Fatalf("query contract = %+v", got)
	}
	if got.WorkspaceID != "workspace" || got.RepoPrefix != "repo" || got.ProjectID != "project" || got.ScopeID != "scope" {
		t.Fatalf("graph scope = %+v", got.FlowQueryOptions)
	}
	if len(got.EdgeKinds) != 1 || string(got.EdgeKinds[0]) != "calls" || len(got.Confidence.Origins) != 1 || got.Confidence.Origins[0] != "ast" {
		t.Fatalf("filters = %+v", got.FlowQueryOptions)
	}
}

func TestNormalizeFlowDepthSupportsFrontendRange(t *testing.T) {
	for _, depth := range []int{1, 8, 12, 16, 24, 500} {
		if got := normalizeFlowDepth(depth); got != depth {
			t.Fatalf("normalizeFlowDepth(%d) = %d", depth, got)
		}
	}
	for _, depth := range []int{0} {
		if got := normalizeFlowDepth(depth); got != defaultFlowDepth {
			t.Fatalf("normalizeFlowDepth(%d) = %d, want %d", depth, got, defaultFlowDepth)
		}
	}
	if got := normalizeFlowDepth(501); got != maxFlowDepth {
		t.Fatalf("normalizeFlowDepth(501) = %d, want %d", got, maxFlowDepth)
	}
}

func TestFlowDepthUsesFrontendDefaultAndRange(t *testing.T) {
	for _, test := range []struct {
		query string
		want  int
	}{
		{query: "", want: 24},
		{query: "?depth=24", want: 24},
		{query: "?depth=25", want: 25},
		{query: "?depth=100", want: 100},
		{query: "?depth=500", want: 500},
		{query: "?depth=501", want: 500},
		{query: "?depth=0", want: 24},
	} {
		r := httptest.NewRequest(http.MethodGet, "/api/codegraph/flow/callers"+test.query, nil)
		if got := flowDepth(r); got != test.want {
			t.Fatalf("flowDepth(%q) = %d, want %d", test.query, got, test.want)
		}
	}
}
