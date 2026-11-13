package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/winezer0/codeindex/cmd/codeindexui/internal/workspace"
)

// TestServerRoutes verifies the workbench rejects requests without a loaded graph.
func TestServerRoutes(t *testing.T) {
	handler := NewServer(newTestDependencies(t))
	tests := []struct {
		name   string
		method string
		path   string
		body   string
		want   int
	}{
		{name: "initial status", method: http.MethodGet, path: "/api/codegraph/status", want: http.StatusOK},
		{name: "close before project", method: http.MethodPost, path: "/api/codegraph/project/close", want: http.StatusOK},
		{name: "search before project", method: http.MethodGet, path: "/api/codegraph/search?q=main", want: http.StatusConflict},
		{name: "symbol before project", method: http.MethodGet, path: "/api/codegraph/symbol/main", want: http.StatusConflict},
		{name: "hotspots before project", method: http.MethodGet, path: "/api/codegraph/hotspots", want: http.StatusConflict},
		{name: "entrypoints before project", method: http.MethodGet, path: "/api/codegraph/entrypoints", want: http.StatusConflict},
		{name: "contract relations before project", method: http.MethodGet, path: "/api/codegraph/contracts/relations", want: http.StatusConflict},
		{name: "unknown flow state", method: http.MethodGet, path: "/api/codegraph/flow/callers?states=invalid", want: http.StatusBadRequest},
		{name: "unknown search origin", method: http.MethodPost, path: "/api/codegraph/flow/search", body: `{"origins":["unsupported"]}`, want: http.StatusBadRequest},
		{name: "empty async project task", method: http.MethodPost, path: "/api/codegraph/project/tasks", body: `{}`, want: http.StatusBadRequest},
		{name: "projects before project", method: http.MethodGet, path: "/api/codegraph/codeindex/projects", want: http.StatusOK},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			req := httptest.NewRequest(test.method, test.path, bytes.NewBufferString(test.body))
			if test.body != "" {
				req.Header.Set("Content-Type", "application/json")
			}
			res := httptest.NewRecorder()
			handler.ServeHTTP(res, req)
			if res.Code != test.want {
				t.Fatalf("status = %d, want %d; body=%s", res.Code, test.want, res.Body.String())
			}
			if !strings.Contains(res.Header().Get("Content-Type"), "application/json") {
				t.Fatalf("content type = %q", res.Header().Get("Content-Type"))
			}
		})
	}
}

func TestLegacyAPIRoutesAreNotRegistered(t *testing.T) {
	handler := NewServer(newTestDependencies(t))
	for _, path := range []string{"/api/status", "/api/codegraph/project", "/api/codegraph/flows", "/api/codegraph/graph", "/api/codegraph/contracts", "/api/codegraph/contracts/overview", "/api/codegraph/insights"} {
		t.Run(path, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodGet, path, nil)
			response := httptest.NewRecorder()

			handler.ServeHTTP(response, request)

			if response.Code != http.StatusNotFound {
				t.Fatalf("legacy route status = %d, want %d", response.Code, http.StatusNotFound)
			}
		})
	}
}

func TestProjectTaskAcceptsSemanticConfig(t *testing.T) {
	server := NewServer(newTestDependencies(t))
	semanticConfig := map[string]bool{"enable_lsp": true, "enable_scip": false, "enable_ts_types": true, "enable_go_analysis": true, "enable_stdlib_callable_fallback": true}
	body, err := json.Marshal(map[string]any{"root": t.TempDir(), "action": "load", "semantic_config": semanticConfig})
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(http.MethodPost, "/api/codegraph/project/tasks", bytes.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	server.ServeHTTP(response, request)
	if response.Code != http.StatusAccepted {
		t.Fatalf("status = %d, body = %s", response.Code, response.Body.String())
	}
	var task workspace.ProjectTaskStatus
	if err := json.Unmarshal(response.Body.Bytes(), &task); err != nil {
		t.Fatal(err)
	}
	if !task.SemanticConfig.EnableLSP || task.SemanticConfig.EnableSCIP || !task.SemanticConfig.EnableTSTypes || !task.SemanticConfig.EnableGoAnalysis || !task.SemanticConfig.EnableStdlibCallableFallback {
		t.Fatalf("task semantic config = %+v", task.SemanticConfig)
	}
}
