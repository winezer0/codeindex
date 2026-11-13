package graphhttp

import (
	"encoding/json"
	"net/http"
	"net/url"
	"path/filepath"
	"testing"

	"github.com/winezer0/parser/basetypes"

	"github.com/winezer0/codeindex/cmd/codeindexui/internal/flowhttp"
	"github.com/winezer0/codeindex/cmd/codeindexui/internal/graphview"
	"github.com/winezer0/codeindex/cmd/codeindexui/internal/webtest/httpfixture"
)

// TestHTTPFlowSearchPreservesRealCLIEntry verifies that entry dedup keeps genuine calls from main.
func TestHTTPFlowSearchPreservesRealCLIEntry(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping real CLI indexing and HTTP integration in short mode")
	}
	root, err := filepath.Abs(filepath.Join("..", "..", "..", "..", "..", "vulndemo", "others", "go-cli-flow"))
	if err != nil {
		t.Fatal(err)
	}
	provider := httpfixture.NewIndexedWebProvider(t, root, "go-cli-flow.sqlite")
	query := url.Values{"limit": {"200"}, "node_kinds": {"function,method"}, "edge_kinds": {"calls"}, "include_unrs": {"true"}, "include_isolated": {"true"}}
	response := httpfixture.Serve(testHandler(t, provider), http.MethodGet, "/api/codegraph/graph/all?"+query.Encode(), "")
	if response.Code != http.StatusOK {
		t.Fatalf("graph response = %d %s", response.Code, response.Body.String())
	}
	var graph struct {
		Nodes []*graphview.Node `json:"nodes"`
	}
	if err = json.Unmarshal(response.Body.Bytes(), &graph); err != nil {
		t.Fatal(err)
	}
	var sinkID string
	for _, node := range graph.Nodes {
		if node != nil && node.QualName == "os/exec.Command" {
			sinkID = node.ID
		}
	}
	if sinkID == "" {
		t.Fatal("os/exec.Command node not found")
	}
	flowResponse := httpfixture.Serve(testHandler(t, provider), http.MethodPost, "/api/codegraph/flow/search", `{"to_ids":["`+sinkID+`"],"depth":16,"max_paths":50,"include_call_flow":true,"include_data_flow":false,"path_retention":"all"}`)
	if flowResponse.Code != http.StatusOK {
		t.Fatalf("flow response = %d %s", flowResponse.Code, flowResponse.Body.String())
	}
	var result flowhttp.SearchResponse
	if err = json.Unmarshal(flowResponse.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	for _, path := range result.Paths {
		if len(path.Nodes) > 0 && path.Nodes[0] != nil && path.Nodes[0].Kind == string(basetypes.KindFunction) && path.Nodes[0].QualName == "main.main" {
			return
		}
	}
	t.Fatalf("CLI main entry missing from call paths: %+v", result.Paths)
}
