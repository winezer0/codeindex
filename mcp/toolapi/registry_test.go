package toolapi

import (
	"encoding/json"
	"errors"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/mcp"
	"github.com/winezer0/parser/basetypes"
)

func TestRegistryListReturnsStableTools(t *testing.T) {
	reg := newTestRegistry(t)

	got := reg.List()
	want := []string{
		"codeindex_status",
		"dead_code_candidates",
		"dependency_impact",
		"explain_node_edges",
		"find_callees",
		"find_callers",
		"find_dataflow_paths",
		"find_entrypoints",
		"flow_between",
		"get_file_summary",
		"get_symbol_context",
		"risk_hotspots",
		"search_symbols",
		"trace_call_path",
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

func TestRegistryCallDispatchesSearchSymbols(t *testing.T) {
	reg := newTestRegistry(t)
	payload := json.RawMessage(`{"query":"Handle","limit":5}`)

	result, err := reg.Call("search_symbols", payload)
	if err != nil {
		t.Fatalf("Call(search_symbols): %v", err)
	}
	hits, ok := result.([]mcp.SymbolSearchHit)
	if !ok {
		t.Fatalf("result type = %T, want []mcp.SymbolSearchHit", result)
	}
	if len(hits) != 1 || hits[0].Node.ID != "main.go::Handle" {
		t.Fatalf("hits = %+v, want Handle", hits)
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
		{name: "dataflow paths", tool: "find_dataflow_paths", payload: json.RawMessage(`{"source_ids":["a"],"target_ids":["b"]}`)},
		{name: "dead code", tool: "dead_code_candidates", payload: json.RawMessage(`{}`)},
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

func TestRegistryCallDispatchesStatusWithEmptyPayload(t *testing.T) {
	reg := newTestRegistry(t)

	result, err := reg.Call("codeindex_status", nil)
	if err != nil {
		t.Fatalf("Call(codeindex_status): %v", err)
	}
	status, ok := result.(mcp.StatusResult)
	if !ok {
		t.Fatalf("result type = %T, want mcp.StatusResult", result)
	}
	if !status.Ready || status.NodeCount != 2 || status.EdgeCount != 1 {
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
		{name: "empty query", tool: "search_symbols", payload: json.RawMessage(`{}`), wantErr: mcp.ErrEmptyQuery},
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
	_, err := NewRegistry(nil)
	if !errors.Is(err, ErrNilService) {
		t.Fatalf("NewRegistry(nil) err = %v, want ErrNilService", err)
	}
}

func newTestRegistry(t *testing.T) *Registry {
	t.Helper()
	g := graph_memory.New()
	g.AddBatch(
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
	reg, err := NewRegistry(service)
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
