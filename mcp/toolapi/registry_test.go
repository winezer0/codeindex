package toolapi

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"slices"
	"sort"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_memory"
	queryserv "github.com/winezer0/codeindex/tools/queryserv"
	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

func TestRegistryListReturnsStableTools(t *testing.T) {
	reg := newTestRegistry(t)
	got := reg.List()
	want := []string{
		"code_flow_query",
		"code_path_context",
		"code_route_sink_query",
		"codeindex_status",
		"dependency_impact",
		"explain_node_edges",
		"file_glob",
		"file_read",
		"find_callees",
		"find_callers",
		"find_entrypoints",
		"find_reachable_sinks",
		"get_audit_context",
		"get_file_summary",
		"get_symbol_context",
		"graph_query",
		"grep_code",
		"query_performance_report",
		"risk_hotspots",
		"search_code",
		"search_symbols",
	}
	if len(got) != len(want) {
		t.Fatalf("tool count = %d, want %d", len(got), len(want))
	}
	for i := range want {
		if got[i].Name != want[i] {
			t.Fatalf("tool %d = %q, want %q", i, got[i].Name, want[i])
		}
		if got[i].Description == "" {
			t.Fatalf("tool %q has empty description", got[i].Name)
		}
	}
}
func TestFlowQuerySchemaMatchesConsumerContract(t *testing.T) {
	tool := findToolInfo(t, newTestRegistry(t).List(), "code_flow_query")
	properties, ok := tool.InputSchema["properties"].(map[string]any)
	if !ok {
		t.Fatalf("properties type = %T, want map[string]any", tool.InputSchema["properties"])
	}
	wantProperties := []string{"edge_kinds", "include_dynamic_candidates", "include_evidence_edges", "include_potential_candidates", "language", "limit", "max_candidate_branches", "max_depth", "package", "profile", "project_id", "repo_prefix", "scan_budget", "scope_id", "source_ids", "target_ids", "workspace_id"}
	gotProperties := make([]string, 0, len(properties))
	for name := range properties {
		gotProperties = append(gotProperties, name)
	}
	sort.Strings(gotProperties)
	if !slices.Equal(gotProperties, wantProperties) {
		t.Fatalf("properties = %v, want %v", gotProperties, wantProperties)
	}
	required, ok := tool.InputSchema["required"].([]string)
	if !ok || !slices.Equal(required, []string{"source_ids", "target_ids", "profile"}) {
		t.Fatalf("required = %#v, want source_ids, target_ids, and profile", tool.InputSchema["required"])
	}
}

// TestRiskHotspotsSchemaMatchesConsumerContract verifies optional filters and sorting metadata.
func TestRiskHotspotsSchemaMatchesConsumerContract(t *testing.T) {
	tool := findToolInfo(t, newTestRegistry(t).List(), "risk_hotspots")
	properties, ok := tool.InputSchema["properties"].(map[string]any)
	if !ok {
		t.Fatalf("properties type = %T, want map[string]any", tool.InputSchema["properties"])
	}
	want := []string{"entrypoint_only", "file", "include_external", "language", "limit", "node_kind", "package", "page", "page_size", "project_id", "repo_prefix", "scope_id", "sort_by", "sort_order", "workspace_id"}
	got := make([]string, 0, len(properties))
	for name := range properties {
		got = append(got, name)
	}
	sort.Strings(got)
	if !slices.Equal(got, want) {
		t.Fatalf("properties = %v, want %v", got, want)
	}
	if _, ok := tool.InputSchema["required"]; ok {
		t.Fatalf("required = %#v, want no required properties", tool.InputSchema["required"])
	}
	for _, tc := range []struct {
		name         string
		values       []string
		defaultValue string
	}{
		{"sort_by", []string{toolscontract.HotspotSortScore, toolscontract.HotspotSortFanIn, toolscontract.HotspotSortFanOut}, toolscontract.HotspotSortScore},
		{"sort_order", []string{toolscontract.HotspotSortAscending, toolscontract.HotspotSortDescending}, toolscontract.HotspotSortDescending},
	} {
		t.Run(tc.name, func(t *testing.T) {
			property, ok := properties[tc.name].(map[string]any)
			if !ok {
				t.Fatalf("property type = %T, want map[string]any", properties[tc.name])
			}
			values, ok := property["enum"].([]string)
			if !ok || !slices.Equal(values, tc.values) || property["type"] != "string" || property["default"] != tc.defaultValue {
				t.Fatalf("sorting property = %#v, want string enum %v with default %q", property, tc.values, tc.defaultValue)
			}
		})
	}
}
func TestRouteSinkSchemaMatchesEvidenceContract(t *testing.T) {
	tool := findToolInfo(t, newTestRegistry(t).List(), "code_route_sink_query")
	properties, ok := tool.InputSchema["properties"].(map[string]any)
	if !ok {
		t.Fatalf("properties type = %T, want map[string]any", tool.InputSchema["properties"])
	}
	want := []string{"languages", "limit", "max_depth", "paths", "route_ids", "scan_budget", "sink_ids"}
	got := make([]string, 0, len(properties))
	for name := range properties {
		got = append(got, name)
	}
	sort.Strings(got)
	if !slices.Equal(got, want) {
		t.Fatalf("properties = %v, want %v", got, want)
	}
}
func findToolInfo(t *testing.T, tools []ToolInfo, name string) ToolInfo {
	t.Helper()
	for _, tool := range tools {
		if tool.Name == name {
			return tool
		}
	}
	t.Fatalf("missing tool %q", name)
	return ToolInfo{}
}
func TestPerformanceReportAggregatesBoundedSafeMetrics(t *testing.T) {
	reg := newTestRegistry(t)
	for i := 0; i < metricsWindowCapacity+4; i++ {
		payload := json.RawMessage(`{"symbol":"main.go::Handle","scan_budget":1}`)
		if _, err := reg.Call("find_callers", payload); err != nil {
			t.Fatalf("Call(find_callers): %v", err)
		}
	}
	if _, err := reg.Call("search_symbols", json.RawMessage(`{}`)); !errors.Is(err, toolscontract.ErrEmptyQuery) {
		t.Fatalf("Call(search_symbols) err = %v, want ErrEmptyQuery", err)
	}
	if _, err := reg.Call("get_file_summary", json.RawMessage(`{"file_path":"main.go"}`)); err != nil {
		t.Fatalf("Call(get_file_summary): %v", err)
	}
	report := performanceReport(t, reg)
	callers := performanceTool(t, report, "find_callers")
	if callers.Calls != metricsWindowCapacity || callers.Backend != "memory" || callers.ExecutionPath != "direct" ||
		callers.ScannedNodes == 0 || callers.ScannedEdges == 0 {
		t.Fatalf("find_callers metrics = %+v, want bounded memory traversal metrics", callers)
	}
	search := performanceTool(t, report, "search_symbols")
	if search.Calls != 1 || search.Errors != 1 || search.ExecutionPath != "fallback" {
		t.Fatalf("search metrics = %+v, want one fallback error", search)
	}
	summary := performanceTool(t, report, "get_file_summary")
	if summary.Calls != 1 || summary.Errors != 0 || summary.ExecutionPath != "fast_path" {
		t.Fatalf("summary metrics = %+v, want one successful fast-path call", summary)
	}
	reportAfterRead := performanceReport(t, reg)
	if len(reportAfterRead.Tools) != len(report.Tools) {
		t.Fatalf("report tool count changed after report read: before=%d after=%d", len(report.Tools), len(reportAfterRead.Tools))
	}
}
func performanceReport(t *testing.T, reg *Registry) PerformanceReport {
	t.Helper()
	result, err := reg.Call("query_performance_report", nil)
	if err != nil {
		t.Fatalf("Call(query_performance_report): %v", err)
	}
	report, ok := result.(PerformanceReport)
	if !ok {
		t.Fatalf("result type = %T, want PerformanceReport", result)
	}
	if report.WindowCapacity != metricsWindowCapacity {
		t.Fatalf("window capacity = %d, want %d", report.WindowCapacity, metricsWindowCapacity)
	}
	return report
}
func performanceTool(t *testing.T, report PerformanceReport, name string) ToolPerformance {
	t.Helper()
	for _, tool := range report.Tools {
		if tool.ToolName == name {
			return tool
		}
	}
	t.Fatalf("missing performance tool %q in %+v", name, report.Tools)
	return ToolPerformance{}
}
func TestRegistryCallDispatchesSearchSymbols(t *testing.T) {
	reg := newTestRegistry(t)
	payload := json.RawMessage(`{"query":"Handle","limit":5}`)
	result, err := reg.Call("search_symbols", payload)
	if err != nil {
		t.Fatalf("Call(search_symbols): %v", err)
	}
	hits, ok := result.([]toolscontract.SymbolSearchHit)
	if !ok {
		t.Fatalf("result type = %T, want []toolscontract.SymbolSearchHit", result)
	}
	if len(hits) != 1 || hits[0].Node.ID != "main.go::Handle" {
		t.Fatalf("hits = %+v, want Handle", hits)
	}
}
func TestRegistryCallDispatchesSearchCode(t *testing.T) {
	reg := newTestRegistry(t)
	result, err := reg.Call("search_code", json.RawMessage(`{"query":"Handle","limit":5}`))
	if err != nil {
		t.Fatalf("Call(search_code): %v", err)
	}
	hits, ok := result.([]toolscontract.CodeSearchHit)
	if !ok {
		t.Fatalf("result type = %T, want []toolscontract.CodeSearchHit", result)
	}
	if len(hits) == 0 || hits[0].Node.Name != "Handle" {
		t.Fatalf("hits = %+v, want Handle", hits)
	}
}
func TestRegistrySearchCodeMatchesDirectPackageCall(t *testing.T) {
	g := graph_memory.New()
	g.AddBatchContext(context.Background(),
		[]*basetypes.Node{testNode("main.go::Handle", basetypes.KindFunction, "Handle", "main.go", 3)},
		nil,
	)
	service, err := queryserv.NewService(g)
	if err != nil {
		t.Fatal(err)
	}
	registry, err := NewRegistry(context.Background(), service)
	if err != nil {
		t.Fatal(err)
	}
	req := toolscontract.SearchCodeRequest{Query: "Handle", Limit: 5}
	direct, err := service.SearchCode(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	viaMCP, err := registry.CallContext(context.Background(), "search_code", json.RawMessage(`{"query":"Handle","limit":5}`))
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(viaMCP, direct) {
		t.Fatalf("MCP result = %#v, direct result = %#v", viaMCP, direct)
	}
}
func TestRegistryPropagatesCancellation(t *testing.T) {
	registry := newTestRegistry(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := registry.CallContext(ctx, "search_code", json.RawMessage(`{"query":"Handle"}`))
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("CallContext error = %v, want context.Canceled", err)
	}
}
func TestRegistryCallDispatchesAnalysisTools(t *testing.T) {
	reg := newTestRegistry(t)
	tests := []struct {
		name    string
		tool    string
		payload json.RawMessage
	}{
		{name: "entrypoints", tool: "find_entrypoints", payload: json.RawMessage(`{}`)},
		{name: "flow paths", tool: "code_flow_query", payload: json.RawMessage(`{"source_ids":["a"],"target_ids":["b"],"profile":"taint"}`)},
		{name: "hotspots", tool: "risk_hotspots", payload: json.RawMessage(`{}`)},
		{name: "impact", tool: "dependency_impact", payload: json.RawMessage(`{"target":"main.go::Handle"}`)},
		{name: "edge explanation", tool: "explain_node_edges", payload: json.RawMessage(`{"id":"main.go::Handle"}`)},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := reg.Call(tc.tool, tc.payload); err != nil {
				t.Fatalf("Call(%s): %v", tc.tool, err)
			}
		})
	}
}

func TestRegistryEntrypointsExposeRouteContractForClosureHandler(t *testing.T) {
	ctx := context.Background()
	graph := graph_memory.New()
	route := testNode("routes::GET /", basetypes.KindContract, "GET /", "routes.go", 1)
	route.Meta = map[string]any{basetypes.MetaContractType: basetypes.ContractHTTP, basetypes.MetaRole: string(basetypes.ContractRoleProvider)}
	closure := testNode("routes::lambda", basetypes.KindClosure, "lambda", "routes.go", 2)
	if err := graph.AddBatchContext(ctx, []*basetypes.Node{route, closure}, []*basetypes.Edge{
		testEdge(closure.ID, route.ID, basetypes.EdgeProvides, 2),
	}); err != nil {
		t.Fatalf("AddBatchContext: %v", err)
	}
	service, err := queryserv.NewService(graph)
	if err != nil {
		t.Fatalf("NewService: %v", err)
	}
	registry, err := NewRegistry(ctx, service)
	if err != nil {
		t.Fatalf("NewRegistry: %v", err)
	}
	value, err := registry.Call("find_entrypoints", json.RawMessage(`{"include_modules":true}`))
	if err != nil {
		t.Fatalf("Call(find_entrypoints): %v", err)
	}
	result, ok := value.(toolscontract.FindEntrypointsResult)
	if !ok {
		t.Fatalf("result type = %T, want FindEntrypointsResult", value)
	}
	if len(result.Findings) != 1 || result.Findings[0].Node.ID != route.ID || result.Findings[0].Category != toolscontract.EntrypointCategoryRoute || result.Findings[0].Evidence[0].SourceNode != closure.ID {
		t.Fatalf("entrypoints = %+v, want route Contract root with closure evidence", result.Findings)
	}
}

func TestRegistryCallDispatchesStatusWithEmptyPayload(t *testing.T) {
	reg := newTestRegistry(t)
	result, err := reg.Call("codeindex_status", nil)
	if err != nil {
		t.Fatalf("Call(codeindex_status): %v", err)
	}
	status, ok := result.(toolscontract.StatusResult)
	if !ok {
		t.Fatalf("result type = %T, want toolscontract.StatusResult", result)
	}
	if !status.Ready || status.NodeCount != 3 || status.EdgeCount != 2 {
		t.Fatalf("status = %+v, want ready graph counts", status)
	}
}
func TestRegistryCallReturnsStableErrors(t *testing.T) {
	tests := []struct {
		name    string
		tool    string
		payload json.RawMessage
		wantErr error
	}{
		{name: "unknown tool", tool: "missing", payload: nil, wantErr: ErrUnknownTool},
		{name: "bad json", tool: "search_symbols", payload: json.RawMessage(`{`), wantErr: ErrInvalidRequest},
		{name: "empty query", tool: "search_symbols", payload: json.RawMessage(`{}`), wantErr: toolscontract.ErrEmptyQuery},
	}
	reg := newTestRegistry(t)
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := reg.Call(tc.tool, tc.payload)
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("err = %v, want %v", err, tc.wantErr)
			}
		})
	}
}
func TestNewRegistryRejectsNilService(t *testing.T) {
	_, err := NewRegistry(context.Background(), nil)
	if !errors.Is(err, ErrNilService) {
		t.Fatalf("NewRegistry(nil) err = %v, want ErrNilService", err)
	}
}
func newTestRegistry(t *testing.T) *Registry {
	t.Helper()
	g := graph_memory.New()
	g.AddBatchContext(context.Background(),
		[]*basetypes.Node{
			testNode("main.go", basetypes.KindFile, "main.go", "main.go", 1),
			testNode("main.go::Handle", basetypes.KindFunction, "Handle", "main.go", 3),
			testNode("main.go::Caller", basetypes.KindFunction, "Caller", "main.go", 8),
		},
		[]*basetypes.Edge{
			testEdge("main.go", "main.go::Handle", basetypes.EdgeDefines, 3),
			testEdge("main.go::Caller", "main.go::Handle", basetypes.EdgeCalls, 9),
		},
	)
	service, err := queryserv.NewService(g)
	if err != nil {
		t.Fatalf("NewService: %v", err)
	}
	reg, err := NewRegistry(context.Background(), service)
	if err != nil {
		t.Fatalf("NewRegistry: %v", err)
	}
	return reg
}
func testNode(id string, kind basetypes.NodeKind, name, file string, line int) *basetypes.Node {
	return &basetypes.Node{
		ID:        id,
		Kind:      kind,
		Name:      name,
		FilePath:  file,
		StartLine: line,
		EndLine:   line,
		Language:  "go",
	}
}
func testEdge(from, to string, kind basetypes.EdgeKind, line int) *basetypes.Edge {
	return &basetypes.Edge{
		From:       from,
		To:         to,
		Kind:       kind,
		SourceFile: "main.go",
		Line:       line,
		Origin:     basetypes.OriginASTResolved,
	}
}
