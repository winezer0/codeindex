package main

import (
	"context"
	"encoding/json"
	"io/fs"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/winezer0/codeindex/cmd/codeindexui/internal/workspace"
	"github.com/winezer0/codeindex/indexprep"
	"github.com/winezer0/codeindex/internal/testfixture"
)

// TestWorkbenchRoutes verifies the graph-only HTTP contract and embedded entrypoint.
func TestWorkbenchRoutes(t *testing.T) {
	assets, err := fs.Sub(frontend, frontendPath)
	if err != nil {
		t.Fatal(err)
	}
	handler, state, err := newWorkbench(assets)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := state.Shutdown(context.Background()); err != nil {
			t.Error(err)
		}
	})
	for _, test := range []struct {
		name, method, path, body string
		status                   int
		contains                 string
	}{
		{"status", "GET", "/api/codegraph/status", "", 200, `"ready":false`},
		{"projects", "GET", "/api/codegraph/codeindex/projects", "", 200, "[]"},
		{"invalid task", "POST", "/api/codegraph/project/tasks", "{", 400, `"error"`},
		{"missing task", "GET", "/api/codegraph/project/tasks/missing", "", 404, `"error"`},
		{"no rule scans", "POST", "/api/codegraph/scan", "{}", 404, "404 page not found"},
		{"no rule management", "GET", "/api/codegraph/rules", "", 404, "404 page not found"},
		{"no AI audit", "GET", "/api/aisast/audits", "", 404, "404 page not found"},
		{"assets", "GET", "/", "", 200, "<html"},
	} {
		t.Run(test.name, func(t *testing.T) {
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, httptest.NewRequest(test.method, test.path, strings.NewReader(test.body)))
			if response.Code != test.status || !strings.Contains(response.Body.String(), test.contains) {
				t.Fatalf("status=%d body=%s", response.Code, response.Body.String())
			}
		})
	}
}

// TestNativeProjectGraph verifies persisted CodeIndex facts through the real HTTP handlers.
func TestNativeProjectGraph(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping native SQLite indexing and HTTP integration in short mode")
	}
	root, err := testfixture.Path("others/go-cli-flow")
	if err != nil {
		t.Fatal(err)
	}
	request := indexprep.DefaultRequest(root)
	request.OutputPath = filepath.Join(t.TempDir(), "codeindex.sqlite")
	request.IndexConfig.EnableGoAnalysis = false
	request.IndexConfig.EnableLSP = false
	request.IndexConfig.EnableSCIP = false
	request.IndexConfig.EnableTSTypes = false
	if _, err := indexprep.Generate(context.Background(), request); err != nil {
		t.Fatal(err)
	}
	handler, state, err := newWorkbench(nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := state.Shutdown(context.Background()); err != nil {
			t.Error(err)
		}
	})
	if err := state.OpenProject(context.Background(), workspace.OpenOptions{Root: request.OutputPath, Action: workspace.IndexActionLoad}, nil); err != nil {
		t.Fatal(err)
	}
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest("GET", "/api/codegraph/nodes?q=main", nil))
	if response.Code != 200 {
		t.Fatalf("nodes: %d %s", response.Code, response.Body.String())
	}
	var page struct {
		Items []struct {
			Name string `json:"name"`
		} `json:"items"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &page); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, item := range page.Items {
		if item.Name == "main" {
			found = true
		}
	}
	if !found {
		t.Fatalf("missing main: %s", response.Body.String())
	}
	for _, path := range []string{"/api/codegraph/stats", "/api/codegraph/entrypoints", "/api/codegraph/edges", "/api/codegraph/graph/all?limit=10"} {
		t.Run(path, func(t *testing.T) {
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, httptest.NewRequest("GET", path, nil))
			if response.Code != 200 {
				t.Fatalf("status=%d body=%s", response.Code, response.Body.String())
			}
		})
	}
	if err := state.CloseProject(); err != nil {
		t.Fatal(err)
	}
	if state.Ready() {
		t.Fatal("closed project retained its query session")
	}
}
