package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_sqlite"
	"github.com/winezer0/codeindex/mcp/toolapi"
	toolscontract "github.com/winezer0/codeindex/tools/contract"
	mcp "github.com/winezer0/codeindex/tools/query"
	"github.com/winezer0/parser/basetypes"
)

type testEnvelope struct {
	OK     bool            `json:"ok"`
	Result json.RawMessage `json:"result,omitempty"`
	Error  *ErrorDetail    `json:"error,omitempty"`
}

func TestHandlerHealthAndTools(t *testing.T) {
	handler := newTestHandler(t)

	health := requestJSON(t, handler, http.MethodGet, "/health", nil)
	if !health.OK || string(health.Result) != `{"state":"ok"}` {
		t.Fatalf("health = %+v, want ok state", health)
	}

	tools := requestJSON(t, handler, http.MethodGet, "/v1/tools", nil)
	var list []toolapi.ToolInfo
	if err := json.Unmarshal(tools.Result, &list); err != nil {
		t.Fatalf("decode tools: %v", err)
	}
	assertStableToolNames(t, list)
}

func assertStableToolNames(t *testing.T, tools []toolapi.ToolInfo) {
	t.Helper()
	want := []string{
		"code_snippet", "codeindex_status", "dead_code_candidates", "dependency_impact",
		"explain_node_edges", "file_glob", "file_list", "file_read", "find_callees", "find_callers", "find_dataflow_paths", "find_entrypoints", "find_reachable_sinks", "find_source_to_sink_candidates", "flow_between",
		"get_audit_context", "get_file_summary", "get_symbol_context", "graph_query",
		"grep_code", "query_performance_report", "risk_hotspots", "search_code", "search_symbols", "trace_call_path",
	}
	if len(tools) != len(want) {
		t.Fatalf("tool count = %d, want %d", len(tools), len(want))
	}
	for i, name := range want {
		if tools[i].Name != name {
			t.Fatalf("tool %d = %q, want %q", i, tools[i].Name, name)
		}
	}
}

func TestHandlerCallsToolsThroughGenericAndRestRoutes(t *testing.T) {
	handler := newTestHandler(t)
	body := []byte(`{"query":"Handle","limit":5}`)

	generic := requestJSON(t, handler, http.MethodPost, "/v1/tools/search_symbols", body)
	assertSearchHit(t, generic)

	rest := requestJSON(t, handler, http.MethodPost, "/v1/search_symbols", body)
	assertSearchHit(t, rest)

	status := requestJSON(t, handler, http.MethodGet, "/v1/status", nil)
	var result toolscontract.StatusResult
	if err := json.Unmarshal(status.Result, &result); err != nil {
		t.Fatalf("decode status: %v", err)
	}
	if !result.Ready || result.NodeCount != 2 || result.EdgeCount != 1 {
		t.Fatalf("status = %+v, want ready counts", result)
	}
}

func TestHandlerTraceCallPathPreservesGapContract(t *testing.T) {
	handler := newTestHandler(t)
	env := requestJSON(t, handler, http.MethodPost, "/v1/tools/trace_call_path", []byte(`{"source":"main.go","target":"missing","include_dispatch":false,"include_evidence_edges":true}`))
	var result toolscontract.CallPathResult
	if err := json.Unmarshal(env.Result, &result); err != nil {
		t.Fatalf("decode call path result: %v", err)
	}
	if len(result.Paths) != 0 || len(result.Gaps) != 1 || result.Gaps[0].Code != "target_not_found" {
		t.Fatalf("result = %+v, want target gap", result)
	}
	if result.Gaps[0].LowerBound != nil {
		t.Fatalf("gap lower bound = %v, want null", result.Gaps[0].LowerBound)
	}
}

func TestHandlerTraceCallPathReturnsSuccessPathEvidence(t *testing.T) {
	handler := newCallPathHandler(t)
	env := requestJSON(t, handler, http.MethodPost, "/v1/tools/trace_call_path", []byte(`{"source":"source","target":"target","include_dispatch":false}`))
	var result toolscontract.CallPathResult
	if err := json.Unmarshal(env.Result, &result); err != nil {
		t.Fatalf("decode call path result: %v", err)
	}
	if len(result.Paths) != 1 || result.LowerBound == nil || *result.LowerBound != 2 || len(result.Paths[0].Edges) != 2 {
		t.Fatalf("result = %+v, want complete two-hop path", result)
	}
}

func TestHandlerReturnsStableErrors(t *testing.T) {
	tests := []struct {
		name       string
		method     string
		path       string
		body       []byte
		wantStatus int
		wantCode   string
	}{
		{name: "unknown route", method: http.MethodGet, path: "/missing", wantStatus: http.StatusNotFound, wantCode: "unknown_tool"},
		{name: "bad json", method: http.MethodPost, path: "/v1/search_symbols", body: []byte(`{`), wantStatus: http.StatusBadRequest, wantCode: "bad_request"},
		{name: "empty query", method: http.MethodPost, path: "/v1/search_symbols", body: []byte(`{}`), wantStatus: http.StatusBadRequest, wantCode: "empty_query"},
		{name: "method not allowed", method: http.MethodGet, path: "/v1/search_symbols", wantStatus: http.StatusMethodNotAllowed, wantCode: "method_not_allowed"},
		{name: "body too large", method: http.MethodPost, path: "/v1/search_symbols", body: []byte(`{"query":"Handle"}`), wantStatus: http.StatusRequestEntityTooLarge, wantCode: "request_too_large"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			handler := newTestHandler(t)
			if tc.name == "body too large" {
				handler = newTestHandlerWithMaxBody(t, 4)
			}
			rec := performRequest(handler, tc.method, tc.path, tc.body)
			if rec.Code != tc.wantStatus {
				t.Fatalf("status = %d, want %d, body=%s", rec.Code, tc.wantStatus, rec.Body.String())
			}
			env := decodeEnvelope(t, rec)
			if env.OK || env.Error == nil || env.Error.Code != tc.wantCode {
				t.Fatalf("error = %+v, want code %q", env, tc.wantCode)
			}
		})
	}
}

func TestHandlerPropagatesCancellationTimeoutAndBackendErrors(t *testing.T) {
	tests := []struct {
		name       string
		ctx        context.Context
		handler    http.Handler
		path       string
		wantStatus int
		wantCode   string
	}{
		{name: "cancelled", ctx: canceledContext(), handler: newTestHandler(t), path: "/v1/search_symbols", wantStatus: 499, wantCode: "cancelled"},
		{name: "deadline", ctx: expiredContext(), handler: newTestHandler(t), path: "/v1/search_symbols", wantStatus: http.StatusRequestTimeout, wantCode: "deadline_exceeded"},
		{name: "backend", ctx: context.Background(), handler: newClosedSQLiteHandler(t), path: "/v1/status", wantStatus: http.StatusServiceUnavailable, wantCode: "backend_unavailable"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, tc.path, bytes.NewReader([]byte(`{"query":"Handle"}`))).WithContext(tc.ctx)
			if tc.path == "/v1/status" {
				req = httptest.NewRequest(http.MethodGet, tc.path, nil).WithContext(tc.ctx)
			}
			rec := httptest.NewRecorder()
			tc.handler.ServeHTTP(rec, req)
			if rec.Code != tc.wantStatus {
				t.Fatalf("status = %d, want %d; body=%s", rec.Code, tc.wantStatus, rec.Body.String())
			}
			env := decodeEnvelope(t, rec)
			if env.Error == nil || env.Error.Code != tc.wantCode {
				t.Fatalf("error = %+v, want code %q", env.Error, tc.wantCode)
			}
		})
	}
}

func canceledContext() context.Context {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	return ctx
}

func expiredContext() context.Context {
	ctx, cancel := context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
	cancel()
	return ctx
}

func newClosedSQLiteHandler(t *testing.T) http.Handler {
	t.Helper()
	store, err := graph_sqlite.Open(filepath.Join(t.TempDir(), "closed.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	service, err := mcp.NewService(store)
	if err != nil {
		t.Fatal(err)
	}
	registry, err := toolapi.NewRegistry(context.Background(), service)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	return NewHandler(registry)
}

func assertSearchHit(t *testing.T, env testEnvelope) {
	t.Helper()
	if !env.OK {
		t.Fatalf("response not ok: %+v", env)
	}
	var hits []toolscontract.SymbolSearchHit
	if err := json.Unmarshal(env.Result, &hits); err != nil {
		t.Fatalf("decode hits: %v", err)
	}
	if len(hits) != 1 || hits[0].Node.ID != "main.go::Handle" {
		t.Fatalf("hits = %+v, want Handle", hits)
	}
}

func requestJSON(t *testing.T, handler http.Handler, method, path string, body []byte) testEnvelope {
	t.Helper()
	rec := performRequest(handler, method, path, body)
	if rec.Code != http.StatusOK {
		t.Fatalf("%s %s status = %d, body=%s", method, path, rec.Code, rec.Body.String())
	}
	return decodeEnvelope(t, rec)
}

func performRequest(handler http.Handler, method, path string, body []byte) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, bytes.NewReader(body))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	return rec
}

func decodeEnvelope(t *testing.T, rec *httptest.ResponseRecorder) testEnvelope {
	t.Helper()
	var env testEnvelope
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
		t.Fatalf("decode envelope: %v body=%s", err, rec.Body.String())
	}
	return env
}

func newTestHandler(t *testing.T) http.Handler {
	t.Helper()
	return newTestHandlerWithMaxBody(t, 0)
}

func newTestHandlerWithMaxBody(t *testing.T, maxBody int64) http.Handler {
	t.Helper()
	g := graph_memory.New()
	g.AddBatchContext(context.Background(),
		[]*basetypes.Node{
			testNode("main.go", basetypes.KindFile, "main.go", "main.go", 1),
			testNode("main.go::Handle", basetypes.KindFunction, "Handle", "main.go", 3),
		},
		[]*basetypes.Edge{
			testEdge("main.go", "main.go::Handle", basetypes.EdgeDefines, 3),
		},
	)
	service, err := mcp.NewService(g)
	if err != nil {
		t.Fatalf("NewService: %v", err)
	}
	registry, err := toolapi.NewRegistry(context.Background(), service)
	if err != nil {
		t.Fatalf("NewRegistry: %v", err)
	}
	if maxBody > 0 {
		return NewHandler(registry, WithMaxBodyBytes(maxBody))
	}
	return NewHandler(registry)
}

func newCallPathHandler(t *testing.T) http.Handler {
	t.Helper()
	g := graph_memory.New()
	g.AddBatchContext(context.Background(),
		[]*basetypes.Node{
			testNode("source", basetypes.KindFunction, "source", "main.go", 1),
			testNode("middle", basetypes.KindFunction, "middle", "main.go", 2),
			testNode("target", basetypes.KindFunction, "target", "main.go", 3),
		},
		[]*basetypes.Edge{
			testEdge("source", "middle", basetypes.EdgeCalls, 1),
			testEdge("middle", "target", basetypes.EdgeCalls, 2),
		},
	)
	service, err := mcp.NewService(g)
	if err != nil {
		t.Fatalf("NewService: %v", err)
	}
	registry, err := toolapi.NewRegistry(context.Background(), service)
	if err != nil {
		t.Fatalf("NewRegistry: %v", err)
	}
	return NewHandler(registry)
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
