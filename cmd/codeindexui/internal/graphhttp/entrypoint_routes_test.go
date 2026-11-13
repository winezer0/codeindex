package graphhttp

import (
	"encoding/json"
	"fmt"
	"net/http"
	"reflect"
	"slices"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/scope"
	codequery "github.com/winezer0/codeindex/tools/queryserv"
	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"

	"github.com/winezer0/codeindex/cmd/codeindexui/internal/webtest/httpfixture"
)

// TestEntrypointsRoutePropagatesQueryAndRouteContractRoot validates real native discovery and HTTP paging.
func TestEntrypointsRoutePropagatesQueryAndRouteContractRoot(t *testing.T) {
	scopeID, err := scope.BuildScopeID("ws", "repo", "project")
	if err != nil {
		t.Fatal(err)
	}
	reader := &webStatisticsReader{Graph: graph_memory.New()}
	for index := range 8 {
		names := []string{fmt.Sprintf("handler%d", index), fmt.Sprintf("GET /%d", index)}
		if index == 0 {
			names[0] = "TestHandler"
		}
		ids := make([]string, 2)
		for slot, kind := range []basetypes.NodeKind{basetypes.KindFunction, basetypes.KindContract} {
			node := &basetypes.Node{Name: names[slot], Kind: kind, FilePath: "main.go", StartLine: index + 1,
				WorkspaceID: "ws", RepoPrefix: "repo", ProjectID: "project", ScopeID: scopeID, PkgName: "net/http", Language: basetypes.LanguageGo}
			node.ID = (basetypes.ToNode{ScopeID: scopeID, NodeKind: kind, Name: node.Name, PkgName: node.PkgName, FilePath: node.FilePath, StartLine: node.StartLine, Language: node.Language, IsResolved: true}).ToNodeID()
			if kind == basetypes.KindContract {
				node.Meta = map[string]any{basetypes.MetaContractType: basetypes.ContractHTTP, basetypes.MetaRole: string(basetypes.ContractRoleProvider)}
			}
			if err := reader.AddNodeContext(t.Context(), node); err != nil {
				t.Fatal(err)
			}
			ids[slot] = node.ID
		}
		if err := reader.AddEdgeContext(t.Context(), &basetypes.Edge{From: ids[0], To: ids[1], Kind: basetypes.EdgeProvides}); err != nil {
			t.Fatal(err)
		}
	}
	server := webQueryServer(t, httpfixture.WebCatalogSource{Reader: reader})
	mux := http.NewServeMux()
	server.registerTestRoutes(mux)
	response := httpfixture.Serve(mux, http.MethodGet, "/api/codegraph/entrypoints?workspace_id=ws&repo_prefix=repo&project_id=project&scope_id="+scopeID+"&package=net/http&language=go&include_tests=true&page=2&page_size=7", "")
	var body entrypointResponse
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if response.Code != http.StatusOK || len(body.Items) != 1 || body.Items[0].Node.Kind != basetypes.KindContract || len(body.Items[0].Evidence) == 0 || body.Items[0].Evidence[0].SourceNode == "" {
		t.Fatalf("entrypoint HTTP=%d %s", response.Code, response.Body.String())
	}
	if len(reader.nodeQueries) == 0 {
		t.Fatal("native node catalog was not queried")
	}
	query := reader.nodeQueries[0]
	if !reflect.DeepEqual(query.WorkspaceIDs, []string{"ws"}) || !reflect.DeepEqual(query.RepoPrefixes, []string{"repo"}) || !reflect.DeepEqual(query.ProjectIDs, []string{"project"}) || !reflect.DeepEqual(query.ScopeIDs, []string{scopeID}) || !reflect.DeepEqual(query.Packages, []string{"net/http"}) || !reflect.DeepEqual(query.Languages, []string{basetypes.LanguageGo}) || !slices.Contains(query.Kinds, string(basetypes.KindFile)) {
		t.Fatalf("native entrypoint query=%+v", query)
	}
	var want toolscontract.FindEntrypointsResult
	err = testConnection(server.state).Index.Queries.WithService(t.Context(), func(service *codequery.Service) error {
		var err error
		want, err = service.FindEntrypoints(t.Context(), toolscontract.FindEntrypointsRequest{WorkspaceID: "ws", RepoPrefix: "repo", ProjectID: "project", ScopeID: scopeID, Package: "net/http", Language: basetypes.LanguageGo, IncludeTests: true, IncludeModules: true, Limit: 7, Offset: 7, ScanBudget: graphInfoQueryLimit})
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(body.Items, want.Findings) || body.Total != want.Total || body.TotalExact != want.TotalExact || body.ScannedNodes != want.ScannedNodes || body.Page != 2 || body.PageSize != 7 || body.TotalPages != 2 || body.Truncation.Truncated != want.Truncated {
		t.Fatalf("HTTP=%+v native=%+v", body, want)
	}
}
