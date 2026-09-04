package jsonrpc

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_sqlite"
	"github.com/winezer0/codeindex/mcp/toolapi"
	queryserv "github.com/winezer0/codeindex/tools/queryserv"
	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

type testResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Result  json.RawMessage `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

func TestHandleInitializeToolsListAndPing(t *testing.T) {
	server := newTestServer(t)
	tests := []struct {
		name   string
		raw    string
		assert func(*testing.T, testResponse)
	}{
		{name: "initialize", raw: `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-03-26"}}`, assert: assertInitialize},
		{name: "tools list", raw: `{"jsonrpc":"2.0","id":"tools","method":"tools/list"}`, assert: assertToolsList},
		{name: "ping", raw: `{"jsonrpc":"2.0","id":3,"method":"ping"}`, assert: assertEmptyObject},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			raw, ok := server.Handle([]byte(tc.raw))
			if !ok {
				t.Fatalf("Handle returned no response")
			}
			tc.assert(t, decodeResponse(t, raw))
		})
	}
}
func TestHandleToolsCallReturnsContentText(t *testing.T) {
	server := newTestServer(t)
	raw := `{"jsonrpc":"2.0","id":7,"method":"tools/call","params":{"name":"search_symbols","arguments":{"query":"Handle","limit":5}}}`
	resp := callAndDecode(t, server, raw)
	var result toolCallResult
	if err := json.Unmarshal(resp.Result, &result); err != nil {
		t.Fatalf("decode tool result: %v", err)
	}
	if result.IsError || len(result.Content) != 1 || result.Content[0].Type != "text" {
		t.Fatalf("tool result = %+v, want successful text content", result)
	}
	if !strings.Contains(result.Content[0].Text, `"id": "main.go::Handle"`) {
		t.Fatalf("tool text = %s, want Handle result", result.Content[0].Text)
	}
}
func TestHandleToolsCallTraceCallPathPreservesGapContract(t *testing.T) {
	server := newTestServer(t)
	raw := `{"jsonrpc":"2.0","id":9,"method":"tools/call","params":{"name":"trace_call_path","arguments":{"source":"main.go","target":"missing","include_evidence_edges":true}}}`
	resp := callAndDecode(t, server, raw)
	if resp.Error != nil {
		t.Fatalf("jsonrpc error = %+v, want tool result", resp.Error)
	}
	var toolResult toolCallResult
	if err := json.Unmarshal(resp.Result, &toolResult); err != nil {
		t.Fatalf("decode tool result: %v", err)
	}
	if toolResult.IsError || len(toolResult.Content) != 1 {
		t.Fatalf("tool result = %+v, want successful content", toolResult)
	}
	var result toolscontract.CallPathResult
	if err := json.Unmarshal([]byte(toolResult.Content[0].Text), &result); err != nil {
		t.Fatalf("decode call path result: %v text=%s", err, toolResult.Content[0].Text)
	}
	if len(result.Paths) != 0 || len(result.Gaps) != 1 || result.Gaps[0].Code != "target_not_found" || result.Gaps[0].LowerBound != nil {
		t.Fatalf("result = %+v, want target gap with null lower bound", result)
	}
}
func TestHandleToolsCallTraceCallPathReturnsSuccessPathEvidence(t *testing.T) {
	server := newCallPathServer(t)
	raw := `{"jsonrpc":"2.0","id":10,"method":"tools/call","params":{"name":"trace_call_path","arguments":{"source":"source","target":"target"}}}`
	resp := callAndDecode(t, server, raw)
	if resp.Error != nil {
		t.Fatalf("jsonrpc error = %+v, want tool result", resp.Error)
	}
	var toolResult toolCallResult
	if err := json.Unmarshal(resp.Result, &toolResult); err != nil {
		t.Fatalf("decode tool result: %v", err)
	}
	var result toolscontract.CallPathResult
	if len(toolResult.Content) != 1 || toolResult.IsError || json.Unmarshal([]byte(toolResult.Content[0].Text), &result) != nil {
		t.Fatalf("tool result = %+v, want successful path content", toolResult)
	}
	if len(result.Paths) != 1 || result.LowerBound == nil || *result.LowerBound != 2 || len(result.Paths[0].Edges) != 2 {
		t.Fatalf("result = %+v, want complete two-hop path", result)
	}
}
func TestHandleToolsCallReturnsToolErrorResult(t *testing.T) {
	server := newTestServer(t)
	raw := `{"jsonrpc":"2.0","id":8,"method":"tools/call","params":{"name":"search_symbols","arguments":{}}}`
	resp := callAndDecode(t, server, raw)
	if resp.Error != nil {
		t.Fatalf("jsonrpc error = %+v, want tool result error", resp.Error)
	}
	var result toolCallResult
	if err := json.Unmarshal(resp.Result, &result); err != nil {
		t.Fatalf("decode tool result: %v", err)
	}
	if !result.IsError || result.Content[0].Text != "empty query" {
		t.Fatalf("tool result = %+v, want empty query tool error", result)
	}
}
func TestHandleContextPropagatesCancellationTimeoutAndBackendErrors(t *testing.T) {
	tests := []struct {
		name     string
		ctx      context.Context
		server   *Server
		wantCode string
	}{
		{name: "cancelled", ctx: canceledContext(), server: newTestServer(t), wantCode: "cancelled"},
		{name: "deadline", ctx: expiredContext(), server: newTestServer(t), wantCode: "deadline_exceeded"},
		{name: "backend", ctx: context.Background(), server: newClosedSQLiteServer(t), wantCode: "backend_unavailable"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			toolName := statusToolName(tc.name)
			arguments := `{"query":"Handle"}`
			if toolName == "codeindex_status" {
				arguments = `{}`
			}
			raw := []byte(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"` + toolName + `","arguments":` + arguments + `}}`)
			responseBytes, ok := tc.server.HandleContext(tc.ctx, raw)
			if !ok {
				t.Fatal("HandleContext returned no response")
			}
			resp := decodeResponse(t, responseBytes)
			if resp.Error != nil {
				t.Fatalf("protocol error = %+v", resp.Error)
			}
			var result toolCallResult
			if err := json.Unmarshal(resp.Result, &result); err != nil {
				t.Fatal(err)
			}
			var structured map[string]string
			data, err := json.Marshal(result.StructuredContent)
			if err != nil || json.Unmarshal(data, &structured) != nil || structured["code"] != tc.wantCode {
				t.Fatalf("structured error = %s, want code %q", data, tc.wantCode)
			}
		})
	}
}
func statusToolName(name string) string {
	if name == "backend" {
		return "codeindex_status"
	}
	return "search_symbols"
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
func newClosedSQLiteServer(t *testing.T) *Server {
	t.Helper()
	store, err := graph_sqlite.Open(filepath.Join(t.TempDir(), "closed.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	service, err := queryserv.NewService(store)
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
	server, err := NewServer(registry)
	if err != nil {
		t.Fatal(err)
	}
	return server
}
func TestHandleProtocolErrorsAndNotifications(t *testing.T) {
	server := newTestServer(t)
	tests := []struct {
		name     string
		raw      string
		wantCode int
	}{
		{name: "parse error", raw: `{`, wantCode: codeParseError},
		{name: "array is invalid request", raw: `[]`, wantCode: codeInvalidRequest},
		{name: "scalar is invalid request", raw: `"text"`, wantCode: codeInvalidRequest},
		{name: "invalid id is invalid request", raw: `{"jsonrpc":"2.0","id":{},"method":"ping"}`, wantCode: codeInvalidRequest},
		{name: "invalid request", raw: `{"jsonrpc":"1.0","id":1,"method":"ping"}`, wantCode: codeInvalidRequest},
		{name: "missing method", raw: `{"jsonrpc":"2.0","id":1}`, wantCode: codeInvalidRequest},
		{name: "missing method handler", raw: `{"jsonrpc":"2.0","id":1,"method":"resources/list"}`, wantCode: codeMethodNotFound},
		{name: "invalid params", raw: `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"arguments":{}}}`, wantCode: codeInvalidParams},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			resp := callAndDecode(t, server, tc.raw)
			if resp.Error == nil || resp.Error.Code != tc.wantCode {
				t.Fatalf("error = %+v, want code %d", resp.Error, tc.wantCode)
			}
			if tc.name == "parse error" && string(resp.ID) != "null" {
				t.Fatalf("parse error id = %s, want null", resp.ID)
			}
		})
	}
	if raw, ok := server.Handle([]byte(`{"jsonrpc":"2.0","method":"notifications/initialized"}`)); ok || raw != nil {
		t.Fatalf("notification response = %s, %v; want none", string(raw), ok)
	}
}
func TestHandleBatchRejectsInitialize(t *testing.T) {
	server := newTestServer(t)
	raw := []byte(`[{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-03-26"}},{"jsonrpc":"2.0","id":2,"method":"ping"}]`)
	responseBytes := server.handleMessage(raw)
	if responseBytes == nil {
		t.Fatal("batch returned no response")
	}
	var responses []testResponse
	if err := json.Unmarshal(responseBytes, &responses); err != nil {
		t.Fatalf("decode batch response: %v", err)
	}
	if len(responses) != 2 || responses[0].Error == nil || responses[0].Error.Code != codeInvalidRequest || responses[1].Error != nil {
		t.Fatalf("batch responses = %+v, want rejected initialize and successful ping", responses)
	}
}
func TestServeStdioProcessesNewlineDelimitedMessages(t *testing.T) {
	server := newTestServer(t)
	messages := []string{
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-03-26"}}`,
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`,
	}
	var input bytes.Buffer
	for _, msg := range messages {
		input.WriteString(msg + "\n")
	}
	var out bytes.Buffer
	err := server.ServeStdio(context.Background(), &input, &out)
	if err != nil {
		t.Fatalf("ServeStdio: %v", err)
	}
	frames := parseFrames(t, out.Bytes())
	if len(frames) != 2 {
		t.Fatalf("response frames = %d, want 2: %q", len(frames), out.String())
	}
	if decodeResponse(t, frames[0]).Error != nil {
		t.Fatalf("first response has error: %s", frames[0])
	}
	if decodeResponse(t, frames[1]).Error != nil {
		t.Fatalf("second response has error: %s", frames[1])
	}
}
func TestServeStdioHandlesBatchRequest(t *testing.T) {
	server := newTestServer(t)
	batch := `[{"jsonrpc":"2.0","id":1,"method":"ping"},{"jsonrpc":"2.0","id":2,"method":"ping"}]`
	var input bytes.Buffer
	input.WriteString(batch + "\n")
	var out bytes.Buffer
	err := server.ServeStdio(context.Background(), &input, &out)
	if err != nil {
		t.Fatalf("ServeStdio batch: %v", err)
	}
	frames := parseFrames(t, out.Bytes())
	if len(frames) != 1 {
		t.Fatalf("batch response frames = %d, want 1", len(frames))
	}
	var responses []testResponse
	if err := json.Unmarshal(frames[0], &responses); err != nil {
		t.Fatalf("decode batch response: %v", err)
	}
	if len(responses) != 2 {
		t.Fatalf("batch responses = %d, want 2", len(responses))
	}
}

// parseFrames extracts JSON bodies from newline-delimited output.
func parseFrames(t *testing.T, data []byte) [][]byte {
	t.Helper()
	var frames [][]byte
	reader := newFrameReader(bytes.NewReader(data))
	for {
		frame, err := reader.readFrame()
		if err != nil {
			break
		}
		frames = append(frames, frame)
	}
	return frames
}
func TestNewServerRejectsNilRegistry(t *testing.T) {
	_, err := NewServer(nil)
	if !errors.Is(err, ErrNilRegistry) {
		t.Fatalf("NewServer(nil) err = %v, want ErrNilRegistry", err)
	}
}
func assertInitialize(t *testing.T, resp testResponse) {
	t.Helper()
	var result initializeResult
	if err := json.Unmarshal(resp.Result, &result); err != nil {
		t.Fatalf("decode initialize: %v", err)
	}
	if result.ProtocolVersion != protocolVersion || result.ServerInfo.Name != "codeindex" {
		t.Fatalf("initialize = %+v, want protocol and server info", result)
	}
	if _, ok := result.Capabilities["tools"]; !ok {
		t.Fatalf("capabilities = %+v, want tools", result.Capabilities)
	}
	if result.Instructions == "" {
		t.Fatalf("instructions = empty, want non-empty usage guidance")
	}
	if !strings.Contains(result.Instructions, "codeindex_status") {
		t.Fatalf("instructions = %q, want mention of codeindex_status", result.Instructions)
	}
}
func assertToolsList(t *testing.T, resp testResponse) {
	t.Helper()
	var result struct {
		Tools []toolapi.ToolInfo `json:"tools"`
	}
	if err := json.Unmarshal(resp.Result, &result); err != nil {
		t.Fatalf("decode tools list: %v", err)
	}
	assertStableToolNames(t, result.Tools)
	if result.Tools[0].InputSchema["type"] != "object" {
		t.Fatalf("input schema = %+v, want object schema", result.Tools[0].InputSchema)
	}
}
func assertStableToolNames(t *testing.T, tools []toolapi.ToolInfo) {
	t.Helper()
	want := []string{
		"code_snippet", "codeindex_status", "dependency_impact",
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
func assertEmptyObject(t *testing.T, resp testResponse) {
	t.Helper()
	if string(resp.Result) != "{}" {
		t.Fatalf("result = %s, want {}", resp.Result)
	}
}
func callAndDecode(t *testing.T, server *Server, raw string) testResponse {
	t.Helper()
	data, ok := server.Handle([]byte(raw))
	if !ok {
		t.Fatalf("Handle returned no response")
	}
	return decodeResponse(t, data)
}
func decodeResponse(t *testing.T, raw []byte) testResponse {
	t.Helper()
	var resp testResponse
	if err := json.Unmarshal(raw, &resp); err != nil {
		t.Fatalf("decode response: %v raw=%s", err, raw)
	}
	if resp.JSONRPC != "2.0" {
		t.Fatalf("jsonrpc = %q, want 2.0", resp.JSONRPC)
	}
	return resp
}
func newTestServer(t *testing.T) *Server {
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
	service, err := queryserv.NewService(g)
	if err != nil {
		t.Fatalf("NewService: %v", err)
	}
	registry, err := toolapi.NewRegistry(context.Background(), service)
	if err != nil {
		t.Fatalf("NewRegistry: %v", err)
	}
	server, err := NewServer(registry)
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}
	return server
}
func newCallPathServer(t *testing.T) *Server {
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
	service, err := queryserv.NewService(g)
	if err != nil {
		t.Fatalf("NewService: %v", err)
	}
	registry, err := toolapi.NewRegistry(context.Background(), service)
	if err != nil {
		t.Fatalf("NewRegistry: %v", err)
	}
	server, err := NewServer(registry)
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}
	return server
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
