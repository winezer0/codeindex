package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestHTTPLanguageFlowMatrix verifies the public HTTP flow contract against
// real Java, Python, and JavaScript indexes.
func TestHTTPLanguageFlowMatrix(t *testing.T) {
	if os.Getenv(httpE2EEnvironment) != "1" {
		t.Skip("set MGSAST_HTTP_E2E=1 to run the HTTP end-to-end test")
	}
	tests := []struct {
		name         string
		files        map[string]string
		baseType     string
		implType     string
		multiHandler bool
	}{
		{
			name: "java spring",
			files: map[string]string{
				"ApiController.java": `import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.RestController;
@RestController
public class ApiController {
    @GetMapping("/run")
    public String handler(String value) { middleware(value); return sink(value); }
    private String middleware(String value) { return value; }
    private String sink(String value) { return leaf(value); }
    private String leaf(String value) { return value; }
}`,
				"Worker.java":     `public interface Worker { String process(String value); }`,
				"WorkerImpl.java": `public class WorkerImpl implements Worker { public String process(String value) { return value; } }`,
			},
			baseType: "Worker", implType: "WorkerImpl",
		},
		{
			name: "python flask",
			files: map[string]string{
				"app.py": `from flask import Flask
app = Flask(__name__)
def leaf(value):
    return value
def sink(value):
    return leaf(value)
def middleware(value):
    return value
@app.route('/run')
def handler():
    middleware('value')
    return sink('value')
class Worker:
    def process(self, value):
        return value
class WorkerImpl(Worker):
    def process(self, value):
        return value
`,
			},
			baseType: "Worker", implType: "WorkerImpl",
		},
		{
			name: "javascript express",
			files: map[string]string{
				"app.js": `const express = require('express');
const app = express();
function leaf(value) { return value; }
function sink(value) { return leaf(value); }
function middleware(req, res, next) { return next(); }
function handler(req, res) { middleware(req, res, () => {}); return res.send(sink('value')); }
app.get('/run', middleware, handler);
`,
				"worker.js":      `class Worker { process(value) { return value; } }`,
				"worker_impl.js": `class WorkerImpl extends Worker { process(value) { return value; } }`,
			},
			baseType: "Worker", implType: "WorkerImpl", multiHandler: true,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			root := t.TempDir()
			for name, content := range test.files {
				path := filepath.Join(root, name)
				if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
					t.Fatalf("write fixture %s: %v", name, err)
				}
			}
			server := e2eNewAPIServer(t)
			client := &http.Client{Timeout: 5 * time.Minute}
			opened := e2eOpenProjectAction(t, client, server.URL, root, "rebuild")
			if !opened.Ready || opened.Stats.TotalNodes == 0 || opened.Stats.TotalEdges == 0 {
				t.Fatalf("invalid %s project status: %+v", test.name, opened)
			}

			contracts := e2eGet[[]graphNodeAlias](t, client, server.URL+"/api/codegraph/search?node_kinds=contract&limit=1000")
			api := e2eFindRouteNode(t, contracts, "/run")
			handler := e2eFindCallableNode(t, e2eGet[[]graphNodeAlias](t, client, server.URL+"/api/codegraph/search?q=handler&limit=100"), "handler")
			sink := e2eFindCallableNode(t, e2eGet[[]graphNodeAlias](t, client, server.URL+"/api/codegraph/search?q=sink&limit=100"), "sink")
			leaf := e2eFindCallableNode(t, e2eGet[[]graphNodeAlias](t, client, server.URL+"/api/codegraph/search?q=leaf&limit=100"), "leaf")
			for _, node := range []graphNodeAlias{api, handler, sink, leaf} {
				if node.FilePath == "" || node.StartLine <= 0 {
					t.Fatalf("node lacks code location: %+v", node)
				}
			}

			e2ePostFlowPair(t, client, server.URL, api.ID, sink.ID)
			e2ePostFlowPair(t, client, server.URL, "", sink.ID)
			e2ePostFlowPair(t, client, server.URL, api.ID, "")

			callers := e2eGet[struct {
				Paths []json.RawMessage `json:"paths"`
			}](t, client, server.URL+"/api/codegraph/flow/callers?root_ids="+url.QueryEscape(sink.ID)+"&depth=8")
			if len(callers.Paths) == 0 {
				t.Fatalf("no callers for %s", sink.Name)
			}
			callees := e2eGet[struct {
				Paths []json.RawMessage `json:"paths"`
			}](t, client, server.URL+"/api/codegraph/flow/callees?root_ids="+url.QueryEscape(sink.ID)+"&depth=8")
			if len(callees.Paths) == 0 {
				t.Fatalf("no callees for %s", sink.Name)
			}
			symbol := e2eGet[struct {
				Code string `json:"code"`
			}](t, client, server.URL+"/api/codegraph/symbol/"+url.PathEscape(sink.ID))
			if strings.TrimSpace(symbol.Code) == "" {
				t.Fatalf("no source code for %s", sink.Name)
			}

			methods := e2eGet[[]graphNodeAlias](t, client, server.URL+"/api/codegraph/search?q=process&node_kinds=method&limit=1000")
			base := e2eFindMethod(t, methods, test.baseType)
			impl := e2eFindMethod(t, methods, test.implType)
			e2ePostFlowPair(t, client, server.URL, base.ID, impl.ID)
			if test.multiHandler {
				middleware := e2eFindCallableNode(t, e2eGet[[]graphNodeAlias](t, client, server.URL+"/api/codegraph/search?q=middleware&limit=100"), "middleware")
				e2ePostFlowPair(t, client, server.URL, api.ID, middleware.ID)
			}
		})
	}
}

func e2eNewAPIServer(t *testing.T) *httptest.Server {
	t.Helper()
	app := &Server{state: newTestWorkspaceState(t)}
	mux := http.NewServeMux()
	app.registerRoutes(mux)
	server := httptest.NewServer(mux)
	t.Cleanup(func() {
		server.Close()
		_, provider, _ := testSnapshot(app.state)
		if provider != nil {
			_ = provider.Close(nil)
		}
	})
	return server
}

func e2eFindRouteNode(t *testing.T, nodes []graphNodeAlias, text string) graphNodeAlias {
	t.Helper()
	for _, node := range nodes {
		if strings.Contains(strings.ToLower(node.Name), strings.ToLower(text)) && (node.Kind == "contract" || node.Kind == "event") {
			return node
		}
	}
	t.Fatalf("could not find route node containing %q in %+v", text, nodes)
	return graphNodeAlias{}
}

func e2eFindCallableNode(t *testing.T, nodes []graphNodeAlias, text string) graphNodeAlias {
	t.Helper()
	for _, node := range nodes {
		if strings.EqualFold(node.Name, text) && (node.Kind == "function" || node.Kind == "method") {
			return node
		}
	}
	t.Fatalf("could not find callable %q in %+v", text, nodes)
	return graphNodeAlias{}
}

func e2eFindMethod(t *testing.T, nodes []graphNodeAlias, typeName string) graphNodeAlias {
	t.Helper()
	for _, node := range nodes {
		if node.Name == "process" && node.TypeName == typeName {
			return node
		}
	}
	t.Fatalf("could not find %s.process in %+v", typeName, nodes)
	return graphNodeAlias{}
}

func e2ePostFlowPair(t *testing.T, client *http.Client, baseURL, from, to string) {
	t.Helper()
	body := mustJSON(t, map[string]any{"from_ids": []string{from}, "to_ids": []string{to}, "depth": 8, "max_paths": 20})
	result := e2eRequest[struct {
		Paths []json.RawMessage `json:"paths"`
	}](t, client, http.MethodPost, baseURL+"/api/codegraph/flow/search", body)
	if len(result.Paths) == 0 {
		t.Fatalf("flow search returned no paths for %s -> %s", from, to)
	}
}

func mustJSON(t *testing.T, value any) []byte {
	t.Helper()
	body, err := json.Marshal(value)
	if err != nil {
		t.Fatalf("encode JSON: %v", err)
	}
	return body
}
