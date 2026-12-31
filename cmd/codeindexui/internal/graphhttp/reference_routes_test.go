package graphhttp

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/graph/graphquery/importbinding"
	"github.com/winezer0/codeindex/tools/queryprojection"
	codequery "github.com/winezer0/codeindex/tools/queryserv"
	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"

	"github.com/winezer0/codeindex/cmd/codeindexui/internal/graphview"
	"github.com/winezer0/codeindex/cmd/codeindexui/internal/httpapi"
	"github.com/winezer0/codeindex/cmd/codeindexui/internal/webtest/httpfixture"
)

func TestNodeMatchesRequestScopeUsesScopeID(t *testing.T) {
	node := &graphview.Node{WorkspaceID: "ws", RepoPrefix: "repo|services/api", ProjectID: ".", ScopeID: "s_project"}
	scope := toolscontract.ScopeFilter{WorkspaceID: "ws", RepoPrefix: "repo|services/api", ProjectID: ".", ScopeID: "s_project"}
	if !graphview.MatchesScope(node, scope) {
		t.Fatal("matching ScopeID should include node")
	}
	scope.ScopeID = "s_other"
	if graphview.MatchesScope(node, scope) {
		t.Fatal("different ScopeID should exclude node")
	}
}

func TestImportBindingsRouteReturnsProjectScopePage(t *testing.T) {
	reader := &webImportPageReader{Graph: graph_memory.New()}
	response := httpfixture.Serve(webCatalogHandler(t, reader), http.MethodGet, "/api/codegraph/imports/all?workspace_id=ws&repo_prefix=repo&project_id=project&scope_id=scope&page=2&page_size=7&unit_id=unit-a", "")
	if response.Code != http.StatusOK {
		t.Fatalf("imports response status = %d, body = %s", response.Code, response.Body.String())
	}
	var body struct {
		Files         []toolscontract.ImportBindingFileGroup `json:"files"`
		TotalFiles    int                                    `json:"total_files"`
		TotalBindings int                                    `json:"total_bindings"`
		Page          int                                    `json:"page"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode imports response: %v", err)
	}
	if len(body.Files) != 1 || len(body.Files[0].Units) != 1 || body.Files[0].Units[0].Bindings[0].ImportPath != "os/exec" || body.TotalFiles != 1 || body.TotalBindings != 1 || body.Page != 2 {
		t.Fatalf("imports response = %+v", body)
	}
	query := reader.query
	if reader.scope.WorkspaceID != "ws" || reader.scope.RepoPrefix != "repo" || reader.scope.ProjectID != "project" || reader.scope.ScopeID != "scope" || query.UnitID != "unit-a" || query.Offset != 7 || query.Limit != 7 {
		t.Fatalf("imports scope = %+v query = %+v", reader.scope, query)
	}
}

func TestImportBindingResponseContract(t *testing.T) {
	files := queryprojection.ImportFiles(importbinding.GroupBindingsByFile([]graph_store.ImportBinding{{}}))
	response := importBindingListResponse{Files: files, TotalFiles: 1, TotalBindings: 1, Page: 1, PageSize: 1, TotalPages: 1}
	encoded, err := json.Marshal(response)
	if err != nil {
		t.Fatal(err)
	}
	for _, field := range []string{`"candidate_unit_ids":[]`, `"start_line":0`, `"module_class":0`, `"resolution_state":0`} {
		if !bytes.Contains(encoded, []byte(field)) {
			t.Fatalf("response %s does not contain %s", encoded, field)
		}
	}
	if strings.Count(string(encoded), `"candidate_unit_ids":[]`) != 2 {
		t.Fatalf("response %s does not contain stable group and binding candidate arrays", encoded)
	}
	if err := validateImportBindingResponseSize(response, len(encoded)-1); err == nil {
		t.Fatal("oversized import response was accepted")
	}
	if err := validateImportBindingResponseSize(response, len(encoded)); err != nil {
		t.Fatalf("bounded import response rejected: %v", err)
	}
}

func TestHotspotsRoutePropagatesQueryAndResponse(t *testing.T) {
	response := httpfixture.Serve(webCatalogHandler(t, graph_memory.New()), http.MethodGet, "/api/codegraph/hotspots?workspace_id=ws&repo_prefix=repo&project_id=project&scope_id=scope&package=net/http&language=go&file=src/main.go&node_kind=method&entrypoint_only=true&include_external=true&page=2&page_size=7", "")
	if response.Code != http.StatusOK {
		t.Fatalf("hotspots response status = %d, body = %s", response.Code, response.Body.String())
	}
	var body hotspotResponse
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode hotspots response: %v", err)
	}
	if !body.Available || body.ScoreVersion != "v2" || body.Hotspots == nil || body.Limit != 7 {
		t.Fatalf("hotspots response = %+v", body)
	}
	query := body.Filter
	if !query.IncludeExternal {
		t.Fatal("external filter was not propagated")
	}
	if query.WorkspaceID != "ws" || query.RepoPrefix != "repo" || query.ProjectID != "project" || query.ScopeID != "scope" || query.Package != "net/http" || query.Language != "go" || query.File != "src/main.go" || query.NodeKind != "method" || !query.EntrypointOnly || query.Limit != 7 || query.Page != 2 || query.PageSize != 7 {
		t.Fatalf("hotspots query = %+v", query)
	}
}

func TestHotspotsRouteSupportsNativePublication(t *testing.T) {
	provider, err := codequery.NewPublishSource(&httpfixture.RouteProvider{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := provider.Close(); err != nil {
			t.Error(err)
		}
	})
	response := httpfixture.Serve(webQueryHandler(t, provider), http.MethodGet, "/api/codegraph/hotspots", "")
	if response.Code != http.StatusOK {
		t.Fatalf("hotspots wrapped response status = %d, body = %s", response.Code, response.Body.String())
	}
	var body hotspotResponse
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode wrapped hotspots response: %v", err)
	}
	if !body.Available || body.ScoreVersion != "v2" || len(body.Hotspots) != 2 {
		t.Fatalf("wrapped hotspots response = %+v", body)
	}
}

func TestHotspotsRouteReturnsServiceUnavailable(t *testing.T) {
	response := httpfixture.Serve(webQueryHandler(t, httpfixture.FailingHotspotSource{}), http.MethodGet, "/api/codegraph/hotspots", "")
	if response.Code != http.StatusServiceUnavailable {
		t.Fatalf("hotspots error status = %d, want %d", response.Code, http.StatusServiceUnavailable)
	}
}

func TestHotspotsRouteRejectsInvalidNodeKind(t *testing.T) {
	provider := &httpfixture.RouteProvider{}
	response := httpfixture.Serve(testHandler(t, provider), http.MethodGet, "/api/codegraph/hotspots?node_kind=file", "")
	if response.Code != http.StatusBadRequest {
		t.Fatalf("hotspots invalid node kind status = %d, want %d", response.Code, http.StatusBadRequest)
	}
}

// TestStatsRoutePropagatesScopeAndPackageFilters verifies the aggregate query contract.
func TestStatsRoutePropagatesScopeAndPackageFilters(t *testing.T) {
	reader := &webStatisticsReader{Graph: graph_memory.New()}
	response := httpfixture.Serve(webCatalogHandler(t, reader), http.MethodGet, "/api/codegraph/stats?workspace_id=ws&repo_prefix=repo&project_id=project&scope_id=scope&package=net/http", "")
	if response.Code != http.StatusOK {
		t.Fatalf("stats response status = %d, body = %s", response.Code, response.Body.String())
	}
	if !slices.Equal(reader.StatsQuery.WorkspaceIDs, []string{"ws"}) || !slices.Equal(reader.StatsQuery.RepoPrefixes, []string{"repo"}) || !slices.Equal(reader.StatsQuery.ProjectIDs, []string{"project"}) || !slices.Equal(reader.StatsQuery.ScopeIDs, []string{"scope"}) {
		t.Fatalf("stats scope = %#v", reader.StatsQuery)
	}
	if !slices.Equal(reader.StatsQuery.Packages, []string{"net/http"}) {
		t.Fatalf("stats packages = %#v", reader.StatsQuery.Packages)
	}
	var fileQueries []graph_store.NodeQuery
	for _, query := range reader.nodeQueries {
		if slices.Equal(query.Kinds, []string{string(basetypes.KindFile)}) {
			fileQueries = append(fileQueries, query)
		}
	}
	if len(fileQueries) != 1 {
		t.Fatalf("file queries = %#v, want one bounded query", fileQueries)
	}
	fileQuery := fileQueries[0]
	if !slices.Equal(fileQuery.WorkspaceIDs, []string{"ws"}) || !slices.Equal(fileQuery.RepoPrefixes, []string{"repo"}) || !slices.Equal(fileQuery.ProjectIDs, []string{"project"}) || !slices.Equal(fileQuery.ScopeIDs, []string{"scope"}) || fileQuery.Limit != toolscontract.MaxCatalogLimit+1 {
		t.Fatalf("file query scope = %#v", fileQuery)
	}
	if len(fileQuery.Packages) != 1 || fileQuery.Packages[0] != "net/http" || len(fileQuery.Kinds) != 1 || fileQuery.Kinds[0] != "file" {
		t.Fatalf("file query filters = %#v", fileQuery)
	}
}

// TestStatsRouteReturnsAllObservedKinds verifies every observed node kind is returned.
func TestStatsRouteReturnsAllObservedKinds(t *testing.T) {
	nodeKinds := map[string]int{"legacy": 1}
	validKinds := []string{
		"file", "package", "function", "method", "type", "interface", "variable", "contract",
		"field", "constant", "enum_member", "param", "closure", "local", "generic_param",
	}
	for _, kind := range validKinds {
		nodeKinds[kind] = 1
	}
	handler := webCatalogHandler(t, &webStatisticsReader{Graph: graph_memory.New(), counts: &toolscontract.GraphStats{
		TotalNodes: 16, TotalEdges: 0, FileCount: 3, NodeKinds: nodeKinds,
		Languages: map[string]int{"go": 16},
	}})
	response := httpfixture.Serve(handler, http.MethodGet, "/api/codegraph/stats", "")
	if response.Code != http.StatusOK {
		t.Fatalf("stats response status = %d, body = %s", response.Code, response.Body.String())
	}
	var result scopedStatsResponse
	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
		t.Fatalf("decode stats response: %v", err)
	}
	if len(result.NodeKinds) != 16 || result.ObservedNodeKindCount != 16 {
		t.Fatalf("node kind coverage = %d/%d, want 16/16", len(result.NodeKinds), result.ObservedNodeKindCount)
	}
	if len(result.UnknownNodeKinds) != 1 || result.UnknownNodeKinds[0] != "legacy" {
		t.Fatalf("unknown node kinds = %#v, want [legacy]", result.UnknownNodeKinds)
	}
}

func TestReferenceRoutes(t *testing.T) {
	provider := &httpfixture.RouteProvider{}
	importReader := &webImportFileReader{Graph: graph_memory.New()}
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "main.go"), []byte("package main\n\nfunc main() {}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	handler := testHandlerWithRoot(t, provider, root)
	tests := []struct {
		name    string
		path    string
		want    string
		handler http.Handler
	}{
		{name: "status", path: "/api/codegraph/status", want: `"total_nodes":3`, handler: webFileCatalog(t)},
		{name: "search", path: "/api/codegraph/search?q=n1", want: `"qual_name":"app.main"`},
		{name: "symbol by path", path: "/api/codegraph/symbol/n1", want: `"code":"func main() {}`},
		{name: "symbol details with dataflow", path: "/api/codegraph/symbol/n1?depth=2&include_dataflow=true", want: `"dataflow"`},
		{name: "all graph", path: "/api/codegraph/graph/all?limit=20", want: `"kind":"calls"`},
		{name: "files", path: "/api/codegraph/files", want: `"node_count":1`, handler: webFileCatalog(t)},
		{name: "imports", path: "/api/codegraph/imports?file=main.go&workspace_id=ws&repo_prefix=repo&project_id=app&scope_id=scope", want: `"import_path":"os/exec"`, handler: webCatalogHandler(t, importReader)},
		{name: "scoped stats", path: "/api/codegraph/stats", want: `"file_count":3`, handler: webFileCatalog(t)},
		{name: "flow callers", path: "/api/codegraph/flow/callers?root_ids=n2&depth=2", want: `"direction":"backward"`},
		{name: "flow callees", path: "/api/codegraph/flow/callees?root_ids=n1&depth=2", want: `"direction":"forward"`},
		{name: "single source sink graph", path: "/api/codegraph/graph/source-sink?source_ids=n1&sink_ids=n2", want: `"path_count":2`},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			selectedHandler := handler
			if test.handler != nil {
				selectedHandler = test.handler
			}
			res := httpfixture.Serve(selectedHandler, http.MethodGet, test.path, "")
			if res.Code != http.StatusOK || !strings.Contains(res.Body.String(), test.want) {
				t.Fatalf("response = %d %s, want body containing %q", res.Code, res.Body.String(), test.want)
			}
		})
	}
	if got := importReader.scope; importReader.file != "main.go" || got.WorkspaceID != "ws" || got.RepoPrefix != "repo" || got.ProjectID != "app" || got.ScopeID != "scope" {
		t.Fatalf("import scope = %+v file = %s", got, importReader.file)
	}
	graphResponse := httpfixture.Serve(handler, http.MethodGet, "/api/codegraph/graph/all?limit=20", "")
	if !strings.Contains(graphResponse.Body.String(), `"confidence":0.9`) || !strings.Contains(graphResponse.Body.String(), `"confidence_source":"origin_policy"`) {
		t.Fatalf("graph response missing derived edge confidence: %s", graphResponse.Body.String())
	}
	pathResponse := httpfixture.Serve(handler, http.MethodGet, "/api/codegraph/graph/source-sink?source_ids=n1&sink_ids=n2", "")
	if pathResponse.Code != http.StatusOK || !strings.Contains(pathResponse.Body.String(), `"path_ref"`) || !strings.Contains(pathResponse.Body.String(), `"node_refs"`) {
		t.Fatalf("source/sink response missing published references: %d %s", pathResponse.Code, pathResponse.Body.String())
	}
	symbolResponse := httpfixture.Serve(handler, http.MethodGet, "/api/codegraph/symbol/n1?include_dataflow=true", "")
	if !strings.Contains(symbolResponse.Body.String(), `"confidence":0`) {
		t.Fatalf("symbol dataflow response missing derived confidence: %s", symbolResponse.Body.String())
	}
	flowResponse := httpfixture.Serve(handler, http.MethodPost, "/api/codegraph/flow/search", `{"from_ids":["n1"],"to_ids":["n2"],"include_dataflow":true}`)
	if flowResponse.Code != http.StatusOK || !strings.Contains(flowResponse.Body.String(), `"sources"`) || !strings.Contains(flowResponse.Body.String(), `"data_paths"`) {
		t.Fatalf("flow search response = %d %s", flowResponse.Code, flowResponse.Body.String())
	}
	classifiedFlow := httpfixture.Serve(handler, http.MethodPost, "/api/codegraph/flow/search", `{"from_ids":["n1"],"to_ids":["n2"],"include_call_flow":true,"include_data_flow":true,"data_classifications":["verified"]}`)
	var classifiedResult struct {
		Paths []json.RawMessage `json:"paths"`
	}
	if err := json.Unmarshal(classifiedFlow.Body.Bytes(), &classifiedResult); err != nil {
		t.Fatal(err)
	}
	if classifiedFlow.Code != http.StatusOK || len(classifiedResult.Paths) == 0 {
		t.Fatalf("data classification removed call paths: %d %s", classifiedFlow.Code, classifiedFlow.Body.String())
	}
}

func TestSampleGraphAddsViewOnlyNodeForUnresolvedEdge(t *testing.T) {
	request := httptest.NewRequest(http.MethodGet, "/api/codegraph/graph/all", nil)
	rawEdges, err := (&httpfixture.UnresolvedGraphProvider{}).EdgesByKind(request.Context(), string(basetypes.EdgeDependsOnModule), 40)
	if err != nil {
		t.Fatal(err)
	}
	nodes, edges := sampleGraph(map[string][]*graphview.Relation{string(basetypes.EdgeDependsOnModule): rawEdges}, httpfixture.TestNodes[:1], 2)
	if len(edges) != 1 || len(nodes) != 2 {
		t.Fatalf("sampleGraph() = %d nodes, %d edges, want one edge and boundary node", len(nodes), len(edges))
	}
	if !nodes[1].ViewOnly || nodes[1].Kind != "unresolved_target" || edges[0].To != nodes[1].ID {
		t.Fatalf("sampleGraph() nodes/edge = %+v / %+v, want view-only UNRS endpoint", nodes, edges[0])
	}
	if len(edges[0].CandidateNodeIDs) != 2 || len(edges[0].CandidateEvidence) != 1 {
		t.Fatalf("sampleGraph() edge evidence = %+v, want candidates and evidence", edges[0])
	}
}

func TestSampleGraphIncludesIsolatedNodesOnlyWhenRequested(t *testing.T) {
	request := httptest.NewRequest(http.MethodGet, "/api/codegraph/graph/all", nil)
	rawEdges, err := (&httpfixture.RouteProvider{}).EdgesByKind(request.Context(), string(basetypes.EdgeCalls), 60)
	if err != nil {
		t.Fatal(err)
	}
	edgesByKind := map[string][]*graphview.Relation{string(basetypes.EdgeCalls): rawEdges}

	nodes, edges := sampleGraph(edgesByKind, httpfixture.TestNodes, 3, graphSampleFilter{edgeKinds: []string{"calls"}})
	if len(nodes) != 2 || len(edges) != 1 {
		t.Fatalf("sampleGraph() = %d nodes, %d edges, want connected nodes only", len(nodes), len(edges))
	}

	nodes, edges = sampleGraph(edgesByKind, httpfixture.TestNodes, 3, graphSampleFilter{edgeKinds: []string{"calls"}, includeIsolated: true})
	if len(nodes) != 3 || len(edges) != 1 || nodes[2].ID != "n3" {
		t.Fatalf("sampleGraph(include isolated) = %+v / %+v, want isolated n3 appended", nodes, edges)
	}
}

func TestGraphSampleTruncatedOnlyWhenDisplayLimitRemovesCandidates(t *testing.T) {
	candidates := make([]*graphview.Node, 401)
	nodes := make([]*graphview.Node, 21)
	if graphSampleTruncated(candidates, nodes, 400) {
		t.Fatal("connected-only sampling below the display limit must not be marked truncated")
	}
	if !graphSampleTruncated(candidates, make([]*graphview.Node, 400), 400) {
		t.Fatal("sampling at the display limit with omitted candidates must be marked truncated")
	}
}

func TestGraphFilterEdgeKindsIncludesQueryProjections(t *testing.T) {
	got := graphFilterEdgeKinds([]*graphview.Relation{{Kind: string(basetypes.EdgeCalls)}})
	want := []string{string(basetypes.EdgeCalls), string(basetypes.EdgeMethodDispatchTo), string(basetypes.EdgeRouteToHandler)}
	if !slices.Equal(got, want) {
		t.Fatalf("graphFilterEdgeKinds() = %v, want %v", got, want)
	}
}

func TestCallableGraphNodeKindsUsesObservedBasetypes(t *testing.T) {
	got := callableGraphNodeKinds(map[string]int{"file": 2, "method": 1, "function": 3, "event": 1})
	want := []string{"function", "method"}
	if !slices.Equal(got, want) {
		t.Fatalf("callableGraphNodeKinds() = %v, want %v", got, want)
	}
}

func TestAllGraphLoadsRouteProjectionEdge(t *testing.T) {
	response := httpfixture.Serve(testHandler(t, &httpfixture.RouteProjectionProvider{}), http.MethodGet, "/api/codegraph/graph/all?limit=3&edge_kinds=route_to_handler", "")
	if response.Code != http.StatusOK {
		t.Fatalf("graph response status = %d, body = %s", response.Code, response.Body.String())
	}
	var result struct {
		Nodes []*graphview.Node     `json:"nodes"`
		Edges []*graphview.Relation `json:"edges"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if len(result.Nodes) != 2 || len(result.Edges) != 1 {
		t.Fatalf("projected graph = %+v / %+v, want route and handler joined by one edge", result.Nodes, result.Edges)
	}
	edge := result.Edges[0]
	if edge.From != "n3" || edge.To != "n1" || edge.Kind != string(basetypes.EdgeRouteToHandler) {
		t.Fatalf("projected edge = %+v, want n3 route_to_handler n1", edge)
	}
}

func TestAllGraphLoadsRouteToSinkExecutionChain(t *testing.T) {
	response := httpfixture.Serve(testHandler(t, &httpfixture.RouteProjectionProvider{}), http.MethodGet,
		"/api/codegraph/graph/all?limit=3&edge_kinds=route_to_handler%2Ccalls", "")
	if response.Code != http.StatusOK {
		t.Fatalf("graph response status = %d, body = %s", response.Code, response.Body.String())
	}
	var result struct {
		Nodes []*graphview.Node     `json:"nodes"`
		Edges []*graphview.Relation `json:"edges"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if len(result.Nodes) != 3 || len(result.Edges) != 2 {
		t.Fatalf("projected chain = %+v / %+v, want route, handler, sink and two edges", result.Nodes, result.Edges)
	}
	want := map[string]bool{string(basetypes.EdgeRouteToHandler): false, string(basetypes.EdgeCalls): false}
	for _, edge := range result.Edges {
		if _, exists := want[edge.Kind]; exists {
			want[edge.Kind] = true
		}
	}
	if !want[string(basetypes.EdgeRouteToHandler)] || !want[string(basetypes.EdgeCalls)] {
		t.Fatalf("projected chain edges = %+v", result.Edges)
	}
}

func TestUnresolvedBoundaryNodeUsesReadableLabel(t *testing.T) {
	methodID := (basetypes.ToNode{
		NodeKind: basetypes.KindMethod, Name: "Render", Method: "Render",
		FilePath: "tui/settings.go", StartLine: 117, Language: basetypes.LanguageGo,
	}).InitToNodeID()
	moduleID := (basetypes.ToNode{
		NodeKind: basetypes.KindModule, Name: "yaml.v3", PkgName: "gopkg.in/yaml.v3",
		Language: basetypes.LanguageGo,
	}).InitToNodeID()

	tests := []struct {
		name string
		id   string
		want string
	}{
		{name: "method", id: methodID, want: "UNRS: Render"},
		{name: "module", id: moduleID, want: "UNRS: gopkg.in/yaml.v3"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			node := graphview.UnresolvedBoundaryNode(&graphview.Relation{To: test.id})
			if node == nil || node.Name != test.want {
				t.Fatalf("unresolvedBoundaryNode() = %+v, want name %q", node, test.want)
			}
			if strings.Contains(node.Name, "UNRS::") {
				t.Fatalf("display label leaks canonical UNRS identity: %q", node.Name)
			}
			if node.ID != test.id || node.QualName != test.id || !node.ViewOnly {
				t.Fatalf("boundary identity = %+v, want raw ID retained as view-only node", node)
			}
		})
	}
}

func TestFileListPagination(t *testing.T) {
	response := httpfixture.Serve(webFileCatalog(t), http.MethodGet, "/api/codegraph/files?page=2&pageSize=1&sort=size&order=desc", "")
	if response.Code != http.StatusOK {
		t.Fatalf("files response = %d %s", response.Code, response.Body.String())
	}
	var body fileListResponse
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode files response: %v", err)
	}
	if body.Page != 2 || body.PageSize != 1 || body.Total != 3 || len(body.Files) != 1 || body.TotalPages != 3 {
		t.Fatalf("files pagination = %+v", body)
	}
}

func TestFileListSupportsUnknownLanguageFilter(t *testing.T) {
	files := []FileSummary{
		{Path: "README", Language: ""},
		{Path: "main.go", Language: "go"},
	}
	filtered := filterFiles(append([]FileSummary(nil), files...), "", unknownLanguageFilter)
	if len(filtered) != 1 || filtered[0].Path != "README" {
		t.Fatalf("unknown language files = %+v", filtered)
	}
	options := []string{fileLanguageOption(files[0].Language), fileLanguageOption(files[1].Language)}
	if options[0] != unknownLanguageFilter || options[1] != "go" {
		t.Fatalf("unknown language options = %+v", options)
	}
	filtered = filterFiles(append([]FileSummary(nil), files...), "", "go,"+unknownLanguageFilter)
	if len(filtered) != 2 {
		t.Fatalf("multiple language files = %+v, want both files", filtered)
	}
}

// TestImportBindingsRejectsEscapingPath verifies graph-only file lookup keeps the project boundary.
func TestImportBindingsRejectsEscapingPath(t *testing.T) {
	provider := &httpfixture.RouteProvider{}
	response := httpfixture.Serve(testHandler(t, provider), http.MethodGet, "/api/codegraph/imports?file=../../secret.go", "")
	if response.Code != http.StatusBadRequest {
		t.Fatalf("imports response = %d %s, want bad request", response.Code, response.Body.String())
	}
	if provider.ImportQuery.FilePath != "" {
		t.Fatalf("provider received escaping import query: %+v", provider.ImportQuery)
	}
}

// TestImportBindingsRequiresRebuildWhenUnavailable verifies stale indexes are not presented as empty results.
func TestImportBindingsRequiresRebuildWhenUnavailable(t *testing.T) {
	reader := struct{ graph_store.ContextReader }{graph_memory.New()}
	response := httpfixture.Serve(webCatalogHandler(t, reader), http.MethodGet, "/api/codegraph/imports?file=main.go", "")
	if response.Code != http.StatusConflict || !strings.Contains(response.Body.String(), "rebuild the project index") {
		t.Fatalf("imports response = %d %s, want rebuild-required conflict", response.Code, response.Body.String())
	}
}

func TestSourceFileReturnsBoundedTargetExcerpt(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "main.go"), []byte("one\ntwo\nthree\nfour\nfive\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	server := webQueryServerWithRoot(t, &httpfixture.RouteProvider{}, root)
	mux := http.NewServeMux()
	server.registerTestRoutes(mux)
	response := httpfixture.Serve(mux, http.MethodGet, "/api/codegraph/source?file=main.go&line=3&context=1", "")
	if response.Code != http.StatusOK {
		t.Fatalf("source response = %d %s", response.Code, response.Body.String())
	}
	var body sourceResponse
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Path != "main.go" || body.TargetLine != 3 || body.StartLine != 2 || body.EndLine != 4 || len(body.Lines) != 3 || !body.Lines[1].Target || body.Lines[1].Text != "three" {
		t.Fatalf("source excerpt = %+v", body)
	}
}

func TestStatusIncludesDatabaseSize(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "codeindex.sqlite")
	const wantSize = 1234
	if err := os.WriteFile(dbPath, bytes.Repeat([]byte{'x'}, wantSize), 0o600); err != nil {
		t.Fatal(err)
	}
	server := webQueryServer(t, httpfixture.WebCatalogSource{Reader: graph_memory.New()})
	connection := testConnection(server.state)
	connection.Root, connection.DBPath = filepath.Dir(dbPath), dbPath
	server.state = testWorkspaceState(t, connection)
	mux := http.NewServeMux()
	server.registerTestRoutes(mux)

	res := httpfixture.Serve(mux, http.MethodGet, "/api/codegraph/status", "")
	if res.Code != http.StatusOK {
		t.Fatalf("status = %d %s", res.Code, res.Body.String())
	}
	var body struct {
		DatabaseSize int64 `json:"database_size"`
	}
	if err := json.Unmarshal(res.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode status: %v", err)
	}
	if body.DatabaseSize != wantSize {
		t.Fatalf("database_size = %d, want %d", body.DatabaseSize, wantSize)
	}
}

func TestSummarizeFilesUsesFileNodeLanguage(t *testing.T) {
	fileNodes := []toolscontract.NodeInfo{{
		ID: "routes-file", Kind: "file", FilePath: "routes.go", Language: "go",
	}}
	nodes := []toolscontract.NodeInfo{{
		ID: "route-contract", Kind: "contract", FilePath: "routes.go", Language: "",
	}}

	files := summarizeFiles("", fileNodes, nodes)
	if len(files) != 1 {
		t.Fatalf("summarizeFiles() returned %d files, want 1", len(files))
	}
	if files[0].Language != "go" {
		t.Fatalf("file language = %q, want go", files[0].Language)
	}
	if files[0].NodeCount != 1 {
		t.Fatalf("file node count = %d, want 1", files[0].NodeCount)
	}
}

// TestSummarizeFilesKeepsProjectScopesSeparate verifies equal paths remain independently traceable.
func TestSummarizeFilesKeepsProjectScopesSeparate(t *testing.T) {
	fileNodes := []toolscontract.NodeInfo{
		{ID: "first", Kind: "file", FilePath: "main.go", Language: "go", ProjectID: "first", ScopeID: "scope-1"},
		{ID: "second", Kind: "file", FilePath: "main.go", Language: "go", ProjectID: "second", ScopeID: "scope-2"},
	}
	nodes := []toolscontract.NodeInfo{
		{ID: "first-fn", FilePath: "main.go", ProjectID: "first", ScopeID: "scope-1"},
		{ID: "second-fn", FilePath: "main.go", ProjectID: "second", ScopeID: "scope-2"},
	}
	files := summarizeFiles("", fileNodes, nodes)
	if len(files) != 2 || files[0].ScopeID != "scope-1" || files[1].ScopeID != "scope-2" || files[0].NodeCount != 1 || files[1].NodeCount != 1 {
		t.Fatalf("scoped files = %+v", files)
	}
}

func TestReferenceRouteErrors(t *testing.T) {
	tests := []struct {
		name   string
		method string
		path   string
		body   string
		want   int
	}{
		{name: "missing symbol", method: http.MethodGet, path: "/api/codegraph/symbol/missing", want: http.StatusNotFound},
		{name: "removed project init alias", method: http.MethodPost, path: "/api/codegraph/init", body: `{}`, want: http.StatusNotFound},
		{name: "removed project sync alias", method: http.MethodPost, path: "/api/codegraph/sync", body: `{}`, want: http.StatusNotFound},
		{name: "removed security scan alias", method: http.MethodGet, path: "/api/codegraph/security/scan", want: http.StatusNotFound},
		{name: "removed query symbol alias", method: http.MethodGet, path: "/api/codegraph/symbol?id=n1", want: http.StatusNotFound},
		{name: "removed call path alias", method: http.MethodGet, path: "/api/codegraph/path?from=missing&to=n2", want: http.StatusNotFound},
		{name: "removed data flow alias", method: http.MethodGet, path: "/api/codegraph/dataflow?from=n1&to=n2", want: http.StatusNotFound},
	}
	handler := testHandler(t, &httpfixture.RouteProvider{})
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			res := httpfixture.Serve(handler, test.method, test.path, test.body)
			if res.Code != test.want {
				t.Fatalf("status = %d, want %d; body=%s", res.Code, test.want, res.Body.String())
			}
		})
	}

	errorHandler := testHandler(t, &httpfixture.RouteProvider{Err: errors.New("query failed")})
	for _, path := range []string{"/api/codegraph/search", "/api/codegraph/graph/all", "/api/codegraph/files"} {
		res := httpfixture.Serve(errorHandler, http.MethodGet, path, "")
		if res.Code != http.StatusInternalServerError {
			t.Fatalf("path %s status = %d, want 500", path, res.Code)
		}
	}
}

func TestReferenceHelpers(t *testing.T) {
	if got := unique([]string{"a", "", "a", "b"}); strings.Join(got, ",") != "a,b" {
		t.Fatalf("unique = %v", got)
	}
	request := httptest.NewRequest(http.MethodGet, "/?page=bad&pageSize=9999", nil)
	page, size := pageParams(request)
	if page != 1 || size != 25 {
		t.Fatalf("page = %d, size = %d", page, size)
	}
}

func TestSymbolDetailOptions(t *testing.T) {
	handler := testHandler(t, &httpfixture.RouteProvider{})
	defaultResponse := httpfixture.Serve(handler, http.MethodGet, "/api/codegraph/symbol/n1", "")
	if defaultResponse.Code != http.StatusOK || strings.Contains(defaultResponse.Body.String(), `"dataflow"`) {
		t.Fatalf("default symbol response = %d %s, dataflow should be opt-in", defaultResponse.Code, defaultResponse.Body.String())
	}

	dataflowResponse := httpfixture.Serve(handler, http.MethodGet, "/api/codegraph/symbol/n1?depth=4&include_dataflow=true", "")
	if dataflowResponse.Code != http.StatusOK {
		t.Fatalf("symbol dataflow response = %d %s", dataflowResponse.Code, dataflowResponse.Body.String())
	}
	var body struct {
		Dataflow    []*graphview.Relation `json:"dataflow"`
		CallerEdges []*graphview.Relation `json:"caller_edges"`
		CalleeEdges []*graphview.Relation `json:"callee_edges"`
	}
	if err := json.Unmarshal(dataflowResponse.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode symbol dataflow response: %v", err)
	}
	if len(body.Dataflow) != 1 || body.Dataflow[0].Kind != "value_flow" {
		t.Fatalf("symbol dataflow = %+v, want one value_flow edge", body.Dataflow)
	}
	if len(body.CalleeEdges) != 1 || body.CalleeEdges[0].Kind != "calls" || body.CalleeEdges[0].FilePath != "main.go" {
		t.Fatalf("symbol callee edges = %+v, want relation metadata", body.CalleeEdges)
	}
}

func TestSymbolDetailQueryOptions(t *testing.T) {
	for _, test := range []struct {
		query string
		depth int
	}{
		{query: "", depth: 1},
		{query: "?depth=4", depth: 4},
		{query: "?depth=99", depth: 4},
	} {
		r := httptest.NewRequest(http.MethodGet, "/api/codegraph/symbol/n1"+test.query, nil)
		if got := symbolDepth(r); got != test.depth {
			t.Errorf("symbolDepth(%q) = %d, want %d", test.query, got, test.depth)
		}
	}
	for _, test := range []struct {
		query string
		want  bool
	}{
		{query: "", want: false},
		{query: "?include_dataflow=true", want: true},
		{query: "?include_dataflow=false", want: false},
	} {
		r := httptest.NewRequest(http.MethodGet, "/api/codegraph/symbol/n1"+test.query, nil)
		if got := httpapi.QueryBool(r, "include_dataflow"); got != test.want {
			t.Errorf("queryBool(%q) = %v, want %v", test.query, got, test.want)
		}
	}
}

func TestSymbolDetailDepthTraversesAdditionalCallees(t *testing.T) {
	handler := testHandler(t, &httpfixture.DepthRouteProvider{})
	for _, test := range []struct {
		depth int
		want  int
	}{
		{depth: 1, want: 1},
		{depth: 2, want: 2},
	} {
		response := httpfixture.Serve(handler, http.MethodGet, fmt.Sprintf("/api/codegraph/symbol/n1?depth=%d", test.depth), "")
		if response.Code != http.StatusOK {
			t.Fatalf("depth %d response = %d %s", test.depth, response.Code, response.Body.String())
		}
		var body struct {
			Callees []*graphview.Node `json:"callees"`
		}
		if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
			t.Fatalf("decode depth %d response: %v", test.depth, err)
		}
		if len(body.Callees) != test.want {
			t.Errorf("depth %d callees = %d, want %d", test.depth, len(body.Callees), test.want)
		}
	}
}
