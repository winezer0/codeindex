package flowhttp

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"path/filepath"
	"strings"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_sqlite"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/internal/testfixture"
	"github.com/winezer0/parser/basetypes"

	"github.com/winezer0/codeindex/cmd/codeindexui/internal/graphview"
	"github.com/winezer0/codeindex/cmd/codeindexui/internal/webtest/httpfixture"
)

// TestPythonRouteBindingSQLite verifies non-Go route bindings through a real SQLite index.
func TestPythonRouteBindingSQLite(t *testing.T) {
	root, err := testfixture.Path("simple/pythonvulnweb")
	if err != nil {
		t.Fatal(err)
	}
	provider := httpfixture.NewIndexedWebProvider(t, root, "python-route-binding.sqlite")
	edges, err := provider.QueryEdgesContext(t.Context(), graph_store.EdgeQuery{
		Kinds: []basetypes.EdgeKind{basetypes.EdgeProvides}, Limit: 2000,
	})
	if err != nil {
		t.Fatal(err)
	}
	var persistedBinding bool
	for _, edge := range edges {
		binding, exists := basetypes.FrameworkBindingFromMeta(edge.Meta)
		if exists && binding.HasRouteIdentity() && strings.EqualFold(filepath.Ext(edge.SourceFile), ".py") {
			persistedBinding = true
			break
		}
	}
	if !persistedBinding {
		t.Fatalf("no authoritative Python route binding found in %d persisted provides edges", len(edges))
	}

	handlerID := pythonRouteHandlerID(t, provider)
	body := fmt.Sprintf(`{"to_ids":[%q],"depth":8,"max_paths":100,"include_call_flow":true,"include_data_flow":false,"path_retention":"semantic_dedup"}`, handlerID)
	response := httpfixture.Serve(testHandler(t, provider), http.MethodPost, "/api/codegraph/flow/search", body)
	if response.Code != http.StatusOK {
		t.Fatalf("flow response = %d %s", response.Code, response.Body.String())
	}
	var result SearchResponse
	if err = json.Unmarshal(response.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	assertPythonHTTPEntryDedup(t, result, handlerID)
}

func pythonRouteHandlerID(t *testing.T, provider *graph_sqlite.Store) string {
	t.Helper()
	query := url.Values{
		"limit": {"2000"}, "node_kinds": {"function,method,contract,event"},
		"edge_kinds": {"provides,route_to_handler"}, "include_unrs": {"false"}, "include_isolated": {"true"},
	}
	response := httpfixture.Serve(testHandler(t, provider), http.MethodGet, "/api/codegraph/graph/all?"+query.Encode(), "")
	if response.Code != http.StatusOK {
		t.Fatalf("graph response = %d %s", response.Code, response.Body.String())
	}
	var graph struct {
		Nodes []*graphview.Node `json:"nodes"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &graph); err != nil {
		t.Fatal(err)
	}
	for _, node := range graph.Nodes {
		if node != nil && node.Kind == string(basetypes.KindFunction) && node.Name == "cmd_exec_sub_class" {
			return node.ID
		}
	}
	t.Fatal("Python Flask route handler was not returned by graph HTTP API")
	return ""
}

func assertPythonHTTPEntryDedup(t *testing.T, result SearchResponse, handlerID string) {
	t.Helper()
	var contractPath bool
	for _, path := range result.Paths {
		if len(path.Nodes) == 0 || path.Nodes[0] == nil {
			continue
		}
		if path.Nodes[0].Kind == string(basetypes.KindEvent) {
			t.Fatalf("event entry remained as a duplicate root: %+v", path.Nodes[0])
		}
		if path.Nodes[0].Kind != string(basetypes.KindContract) || path.Nodes[len(path.Nodes)-1].ID != handlerID {
			continue
		}
		if len(path.EntryEvidence) == 0 || path.EntryEvidence[0].Kind != string(basetypes.KindEvent) {
			t.Fatalf("contract path entry evidence = %+v, want merged event", path.EntryEvidence)
		}
		if len(path.Edges) == 0 {
			t.Fatal("contract path has no route edge")
		}
		binding, exists := graphview.FrameworkBindingOf(path.Edges[0])
		if !exists || !binding.HasRouteIdentity() {
			t.Fatalf("HTTP route binding = %+v", binding)
		}
		contractPath = true
	}
	if !contractPath {
		t.Fatalf("no contract-backed HTTP path reached handler %q: paths=%+v gaps=%+v", handlerID, result.Paths, result.diagnosticsFor(basetypes.FlowCall).Gaps)
	}
}
