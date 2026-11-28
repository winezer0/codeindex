package main

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/winezer0/codeindex/ruleengine/valueendpoint"
	"github.com/winezer0/codeindex/tools/queryserv"
	"github.com/winezer0/parser/basetypes"

	"github.com/winezer0/codeindex/cmd/codeindexui/internal/flowhttp"
	"github.com/winezer0/codeindex/cmd/codeindexui/internal/graphhttp"
	"github.com/winezer0/codeindex/cmd/codeindexui/internal/graphview"
	"github.com/winezer0/codeindex/cmd/codeindexui/internal/webtest"
	"github.com/winezer0/codeindex/cmd/codeindexui/internal/workspace"
	"github.com/winezer0/codeindex/projectindex/indexpath"
)

const httpE2EEnvironment = "CODEINDEXUI_HTTP_E2E"

// TestHTTPGoSecCodeE2E verifies the real HTTP API against the go-sec-code fixture and index.
func TestHTTPGoSecCodeE2E(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping HTTP end-to-end test in short mode")
	}
	if os.Getenv(httpE2EEnvironment) != "1" {
		t.Skip("set CODEINDEXUI_HTTP_E2E=1 to run the HTTP end-to-end test")
	}
	projectRoot := e2eGoSecCodeRoot(t)
	state := newTestWorkspaceState(t)
	t.Cleanup(func() {
		if err := state.CloseProject(); err != nil {
			t.Error(err)
		}
	})
	app := &Server{state: state}
	mux := http.NewServeMux()
	app.registerRoutes(mux)
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	client := &http.Client{Timeout: 5 * time.Minute}

	opened := e2eOpenProject(t, client, server.URL, projectRoot)
	status := e2eGet[e2eStatus](t, client, server.URL+"/api/codegraph/status")
	if !status.Ready || status.DatabaseSize == 0 || status.Stats.TotalNodes == 0 || status.Stats.TotalEdges == 0 {
		t.Fatalf("invalid project status: %+v", status)
	}
	if opened.Stats != status.Stats {
		t.Fatalf("project and status responses differ: opened=%+v status=%+v", opened, status)
	}
	scopes := e2eGet[[]struct {
		WorkspaceID string `json:"workspace_id"`
		RepoPrefix  string `json:"repo_prefix"`
		ScopeID     string `json:"scope_id"`
		ProjectID   string `json:"project_id"`
		NodeCount   int    `json:"node_count"`
	}](t, client, server.URL+"/api/codegraph/codeindex/projects")
	if len(scopes) == 0 || scopes[0].ScopeID == "" || scopes[0].NodeCount == 0 || scopes[0].RepoPrefix == "" {
		t.Fatalf("codeindex project scopes = %+v", scopes)
	}

	// Scope filtering must work through the canonical ID as well as the
	// structured dimensions used by older clients and diagnostic tooling.
	projectScope := scopes[0]
	filterCases := []struct {
		name   string
		query  url.Values
		assert func(*testing.T, graphNodeAlias)
	}{
		{
			name:  "scope id",
			query: url.Values{"q": {"main"}, "scope_id": {projectScope.ScopeID}},
			assert: func(t *testing.T, node graphNodeAlias) {
				if node.ScopeID != projectScope.ScopeID {
					t.Fatalf("node scope_id = %q, want %q", node.ScopeID, projectScope.ScopeID)
				}
			},
		},
		{
			name: "structured scope",
			query: url.Values{
				"q": {"main"}, "workspace_id": {projectScope.WorkspaceID},
				"repo_prefix": {projectScope.RepoPrefix}, "project_id": {projectScope.ProjectID},
			},
			assert: func(t *testing.T, node graphNodeAlias) {
				if node.WorkspaceID != projectScope.WorkspaceID || node.RepoPrefix != projectScope.RepoPrefix || node.ProjectID != projectScope.ProjectID {
					t.Fatalf("node scope = %q/%q/%q, want %q/%q/%q", node.WorkspaceID, node.RepoPrefix, node.ProjectID, projectScope.WorkspaceID, projectScope.RepoPrefix, projectScope.ProjectID)
				}
			},
		},
		{
			name:  "repository and language",
			query: url.Values{"q": {"main"}, "repo_prefix": {projectScope.RepoPrefix}, "language": {"go"}},
			assert: func(t *testing.T, node graphNodeAlias) {
				if node.RepoPrefix != projectScope.RepoPrefix || node.Language != "go" {
					t.Fatalf("node repository/language = %q/%q", node.RepoPrefix, node.Language)
				}
			},
		},
		{
			name:  "package",
			query: url.Values{"q": {"Ping"}, "scope_id": {projectScope.ScopeID}, "package": {"handler"}},
			assert: func(t *testing.T, node graphNodeAlias) {
				if !strings.Contains(strings.ToLower(node.Package), "handler") {
					t.Fatalf("node package = %q, want a matching handler package", node.Package)
				}
			},
		},
	}
	for _, filterCase := range filterCases {
		t.Run("scope filter/"+filterCase.name, func(t *testing.T) {
			search := e2eGet[[]graphNodeAlias](t, client, server.URL+"/api/codegraph/search?"+filterCase.query.Encode())
			if len(search) == 0 {
				t.Fatalf("filter returned no nodes: %s", filterCase.query.Encode())
			}
			for _, node := range search {
				filterCase.assert(t, node)
			}
		})
	}
	asyncTask := e2eStartProjectTask(t, client, server.URL, projectRoot)
	deadline := time.Now().Add(30 * time.Second)
	for asyncTask.State == "queued" || asyncTask.State == "running" || asyncTask.State == "cancelling" {
		if time.Now().After(deadline) {
			t.Fatalf("project task did not finish: %+v", asyncTask)
		}
		time.Sleep(100 * time.Millisecond)
		asyncTask = e2eGet[e2eProjectTask](t, client, server.URL+"/api/codegraph/project/tasks/"+url.PathEscape(asyncTask.ID))
	}
	if asyncTask.State != "succeeded" {
		t.Fatalf("project task = %+v", asyncTask)
	}

	files := e2eGet[struct {
		Files []graphhttp.FileSummary `json:"files"`
	}](t, client, server.URL+"/api/codegraph/files")
	if len(files.Files) == 0 {
		t.Fatal("file API returned no files")
	}

	graph := e2eGet[struct {
		Nodes []*graphNodeAlias `json:"nodes"`
		Edges []graphEdgeAlias  `json:"edges"`
	}](t, client, server.URL+"/api/codegraph/graph/all?limit=50")
	if len(graph.Nodes) == 0 || len(graph.Edges) == 0 {
		t.Fatalf("graph API returned nodes=%d edges=%d", len(graph.Nodes), len(graph.Edges))
	}

	nodeID := graph.Edges[0].From
	symbolURL := server.URL + "/api/codegraph/symbol/" + url.PathEscape(nodeID)
	symbol := e2eGet[struct {
		Node *graphNodeAlias `json:"node"`
	}](t, client, symbolURL)
	if symbol.Node == nil || symbol.Node.ID != nodeID {
		t.Fatalf("symbol API returned %+v, want %q", symbol.Node, nodeID)
	}

	searchURL := server.URL + "/api/codegraph/search?q=" + url.QueryEscape(symbol.Node.Name)
	search := e2eGet[[]graphNodeAlias](t, client, searchURL)
	if len(search) == 0 {
		t.Fatalf("search API returned no results for %q", symbol.Node.Name)
	}

	var flowEdge graphEdgeAlias
	for _, edge := range graph.Edges {
		if edge.Kind == "calls" {
			flowEdge = edge
			break
		}
	}
	if flowEdge.From == "" || flowEdge.To == "" {
		t.Fatal("graph API returned no calls edge for flow search")
	}
	flowSearchBody, err := json.Marshal(map[string]any{
		"from_ids":         []string{flowEdge.From},
		"to_ids":           []string{flowEdge.To},
		"depth":            8,
		"max_paths":        20,
		"include_dataflow": false,
	})
	if err != nil {
		t.Fatalf("encode flow search request: %v", err)
	}
	flowSearch := e2eRequest[struct {
		Paths []struct {
			Confidence       float64 `json:"confidence"`
			ConfidenceSource string  `json:"confidence_source"`
			Edges            []struct {
				Origin string `json:"origin"`
			} `json:"edges"`
		} `json:"paths"`
	}](t, client, http.MethodPost, server.URL+"/api/codegraph/flow/search", flowSearchBody)
	if len(flowSearch.Paths) == 0 {
		t.Fatalf("flow search returned no paths for %s -> %s", flowEdge.From, flowEdge.To)
	}
	if flowSearch.Paths[0].ConfidenceSource == "" || len(flowSearch.Paths[0].Edges) == 0 || flowSearch.Paths[0].Edges[0].Origin == "" {
		t.Fatalf("flow search omitted confidence evidence: %#v", flowSearch.Paths[0])
	}

	// Exercise the complete API-oriented flow matrix: route/contract source,
	// arbitrary function sink, callers, callees, and source retrieval.
	contracts := e2eGet[[]graphNodeAlias](t, client, server.URL+"/api/codegraph/search?node_kinds=contract&limit=1000")
	contract := e2eFindNode(t, contracts, "/unsafe/query_user", "contract")
	if contract.Language != "go" {
		t.Fatalf("contract language = %q, want go", contract.Language)
	}
	handlers := e2eGet[[]graphNodeAlias](t, client, server.URL+"/api/codegraph/search?q=BadQueryUser&node_kinds=function&limit=100")
	handler := e2eFindNode(t, handlers, "BadQueryUser", "function")

	flowSearchInput := func(from, to string) []json.RawMessage {
		t.Helper()
		body, err := json.Marshal(map[string]any{"from_ids": []string{from}, "to_ids": []string{to}, "depth": 8, "max_paths": 20, "include_call_flow": true, "include_data_flow": false})
		if err != nil {
			t.Fatalf("encode API flow matrix request: %v", err)
		}
		result := e2eRequest[struct {
			Paths []json.RawMessage `json:"paths"`
		}](t, client, http.MethodPost, server.URL+"/api/codegraph/flow/search", body)
		if len(result.Paths) == 0 {
			t.Fatalf("API flow matrix returned no paths for %s -> %s", from, to)
		}
		return result.Paths
	}
	flowSearchInput(contract.ID, "")
	flowSearchInput("", handler.ID)
	flowSearchInput(contract.ID, handler.ID)

	// Native value discovery exposes alternative value origins without audit rules.
	// Check both request and formatting origins with their route context.
	digContract := e2eFindNode(t, contracts, "/unsafe/dig", "contract")
	anchorBody, err := json.Marshal(map[string]any{"source_patterns": []string{"/unsafe/dig"}, "node_kinds": []string{"contract", "function", "method"}})
	if err != nil {
		t.Fatalf("encode unsafe/dig anchor request: %v", err)
	}
	anchorResult := e2eRequest[flowhttp.AnchorResolveResponse](t, client, http.MethodPost, server.URL+"/api/codegraph/flow/anchors/resolve", anchorBody)
	var recommendedContract bool
	for _, occurrence := range anchorResult.Occurrences {
		for _, candidate := range occurrence.Candidates {
			recommendedContract = recommendedContract || (candidate.Node != nil && candidate.Node.ID == digContract.ID && candidate.Queryable && candidate.Recommended)
		}
	}
	if !recommendedContract {
		t.Fatalf("unsafe/dig anchor did not recommend the contract: %+v", anchorResult.Occurrences)
	}
	sinkCandidates := e2eGet[[]graphNodeAlias](t, client, server.URL+"/api/codegraph/search?q=os%2Fexec.Command&limit=100")
	var execSink *graphNodeAlias
	for index := range sinkCandidates {
		if sinkCandidates[index].Name == "Command" {
			execSink = &sinkCandidates[index]
			break
		}
	}
	if execSink == nil {
		t.Fatalf("indexed symbols returned no os/exec.Command: %+v", sinkCandidates)
	}
	var argumentIndexes []int
	err = state.WithCodeIndexService(t.Context(), func(service *queryserv.Service) error {
		var queryErr error
		argumentIndexes, queryErr = valueendpoint.DiscoverArgumentIndexes(t.Context(), service, execSink.ID)
		return queryErr
	})
	if err != nil || len(argumentIndexes) == 0 {
		t.Fatalf("discover os/exec.Command argument indexes = %v, error = %v", argumentIndexes, err)
	}
	sinkOnlyBody, err := json.Marshal(map[string]any{
		"to_ids": []string{execSink.ID}, "depth": 12, "max_paths": 20,
		"include_call_flow": false, "include_data_flow": true,
	})
	if err != nil {
		t.Fatalf("encode sink-only dataflow request: %v", err)
	}
	sinkOnlyFlow := e2eRequest[flowhttp.SearchResponse](t, client, http.MethodPost, server.URL+"/api/codegraph/flow/search", sinkOnlyBody)
	if len(sinkOnlyFlow.DataPaths) < 2 {
		t.Fatalf("sink-only dataflow returned no candidates: discoveries=%+v diagnostics=%+v truncation=%+v", sinkOnlyFlow.SinkDiscoveries, sinkOnlyFlow.Diagnostics, sinkOnlyFlow.Truncation)
	}
	var hasSafe, hasUnsafe bool
	var candidateCount int
	var hasExtendedValuePath bool
	var hasUnsafeRequestToCommand, hasUnsafeFormatToCommand bool
	var hasSafeRouteContext, hasUnsafeRouteContext bool
	var sinkOnlySummaries []string
	for _, path := range sinkOnlyFlow.DataPaths {
		if path.Classification == basetypes.ValueProofVerified {
			t.Fatalf("sink-only dataflow must not be verified: %+v", path)
		}
		if path.Classification != basetypes.ValueProofCandidate {
			t.Fatalf("sink-only dataflow returned non-value path: %+v", path)
		}
		candidateCount++
		hasExtendedValuePath = hasExtendedValuePath || len(path.Nodes) > 2
		var hasGetQuery, hasSprintf, hasCommand, hasSafeRoute, hasUnsafeRoute bool
		var names []string
		for _, node := range path.Nodes {
			names = append(names, node.QualName)
			hasSafe = hasSafe || strings.Contains(node.FilePath, "pkg/handler/safe/")
			hasUnsafe = hasUnsafe || strings.Contains(node.FilePath, "pkg/handler/unsafe/")
			hasGetQuery = hasGetQuery || strings.HasSuffix(node.QualName, ".GetQuery")
			hasSprintf = hasSprintf || node.QualName == "fmt.Sprintf"
			hasCommand = hasCommand || node.QualName == "os/exec.Command"
			hasSafeRoute = hasSafeRoute || node.QualName == "http::GET::/safe/dig"
			hasUnsafeRoute = hasUnsafeRoute || node.QualName == "http::GET::/unsafe/dig"
		}
		sinkOnlySummaries = append(sinkOnlySummaries, strings.Join(names, " -> "))
		hasUnsafeRequestToCommand = hasUnsafeRequestToCommand || (hasGetQuery && hasCommand)
		hasUnsafeFormatToCommand = hasUnsafeFormatToCommand || (hasSprintf && hasCommand)
		hasSafeRouteContext = hasSafeRouteContext || (hasSafeRoute && hasGetQuery && hasCommand)
		hasUnsafeRouteContext = hasUnsafeRouteContext || (hasUnsafeRoute && hasGetQuery && hasCommand)
	}
	if candidateCount < 2 || !hasSafe || !hasUnsafe || !hasExtendedValuePath || !hasUnsafeRequestToCommand || !hasUnsafeFormatToCommand || !hasSafeRouteContext || !hasUnsafeRouteContext {
		t.Fatalf("sink-only dataflow paths do not cover safe and unsafe call sites: %v", sinkOnlySummaries)
	}
	digBody, err := json.Marshal(map[string]any{
		"from_ids": []string{digContract.ID}, "to_ids": []string{execSink.ID},
		"depth": 12, "max_paths": 8, "include_dataflow": true,
	})
	if err != nil {
		t.Fatalf("encode unsafe/dig dataflow request: %v", err)
	}
	digFlow := e2eRequest[struct {
		DataPaths []struct {
			Classification string `json:"classification"`
		} `json:"data_paths"`
	}](t, client, http.MethodPost, server.URL+"/api/codegraph/flow/search", digBody)
	if len(digFlow.DataPaths) != 1 || digFlow.DataPaths[0].Classification != "verified" {
		t.Fatalf("unsafe/dig dataflow classification = %+v, want one verified path", digFlow.DataPaths)
	}
	// A normal handler is an entrypoint, not itself a value source. WebUI
	// dataflow search must discover GetQuery below it before applying TF slots.
	unsafeHandlers := e2eGet[[]graphNodeAlias](t, client, server.URL+"/api/codegraph/search?q=unsafe.DigHost&node_kinds=function&limit=100")
	unsafeHandler := e2eFindNode(t, unsafeHandlers, "DigHost", "function")
	handlerBody, err := json.Marshal(map[string]any{
		"from_ids": []string{unsafeHandler.ID}, "to_ids": []string{execSink.ID},
		"depth": 12, "max_paths": 8, "include_dataflow": true,
	})
	if err != nil {
		t.Fatalf("encode handler dataflow request: %v", err)
	}
	handlerFlow := e2eRequest[struct {
		DataPaths []struct {
			Classification string            `json:"classification"`
			Nodes          []*graphview.Node `json:"nodes"`
		} `json:"data_paths"`
		SourceDiscoveries []valueendpoint.SourceDiscovery `json:"source_discoveries"`
	}](t, client, http.MethodPost, server.URL+"/api/codegraph/flow/search", handlerBody)
	hasVerifiedHandlerPath := false
	for _, path := range handlerFlow.DataPaths {
		hasVerifiedHandlerPath = hasVerifiedHandlerPath || path.Classification == basetypes.ValueProofVerified
		for _, node := range path.Nodes {
			if strings.Contains(node.FilePath, "pkg/handler/safe/") {
				t.Fatalf("unsafe handler dataflow crossed into safe handler: %+v", handlerFlow.DataPaths)
			}
		}
	}
	if !hasVerifiedHandlerPath {
		t.Fatalf("handler dataflow = %+v, want verified path", handlerFlow)
	}

	callers := e2eGet[struct {
		Paths []struct {
			Edges []struct {
				Origin string `json:"origin"`
			} `json:"edges"`
		} `json:"paths"`
	}](t, client, server.URL+"/api/codegraph/flow/callers?root_ids="+url.QueryEscape(handler.ID)+"&depth=8")
	if len(callers.Paths) == 0 {
		t.Fatalf("caller search returned no paths for custom sink %s", handler.ID)
	}
	if len(callers.Paths[0].Edges) > 0 && callers.Paths[0].Edges[0].Origin != "" {
		filteredCallers := e2eGet[struct {
			Paths []json.RawMessage `json:"paths"`
		}](t, client, server.URL+"/api/codegraph/flow/callers?root_ids="+url.QueryEscape(handler.ID)+"&depth=8&origins="+url.QueryEscape(callers.Paths[0].Edges[0].Origin))
		if len(filteredCallers.Paths) == 0 {
			t.Fatalf("caller origin filter removed the observed origin %q", callers.Paths[0].Edges[0].Origin)
		}
	}
	callees := e2eGet[struct {
		Paths []json.RawMessage `json:"paths"`
	}](t, client, server.URL+"/api/codegraph/flow/callees?root_ids="+url.QueryEscape(handler.ID)+"&depth=8")
	if len(callees.Paths) == 0 {
		t.Fatalf("callee search returned no paths for custom sink %s", handler.ID)
	}
	handlerSymbol := e2eGet[struct {
		Code string `json:"code"`
	}](t, client, server.URL+"/api/codegraph/symbol/"+url.PathEscape(handler.ID))
	if strings.TrimSpace(handlerSymbol.Code) == "" {
		t.Fatalf("symbol API returned no source code for %s", handler.ID)
	}

}

func e2eGoSecCodeRoot(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("resolve HTTP E2E test path")
	}
	for current := filepath.Dir(file); ; current = filepath.Dir(current) {
		candidate := filepath.Join(current, "vulndemo", "others", "go-sec-code")
		if info, err := os.Stat(candidate); err == nil && info.IsDir() {
			return prepareE2eGoFixture(t, candidate)
		}
		parent := filepath.Dir(current)
		if parent == current {
			t.Fatal("vulndemo/others/go-sec-code fixture directory not found")
		}
	}
}

func TestHTTPProjectTaskCancellationPreservesActiveIndex(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping HTTP project cancellation test in short mode")
	}
	root := t.TempDir()
	webtest.WriteMinimalWorkspaceIndex(t, root)
	var beforeIndexPublish func()
	state := testWorkspaceState(t, workspace.Connection{}, func(d *workspace.Dependencies) {
		d.BeforeIndexPublish = func() {
			if beforeIndexPublish != nil {
				beforeIndexPublish()
			}
		}
	})
	server := &Server{state: state}
	mux := http.NewServeMux()
	server.registerRoutes(mux)
	httpServer := httptest.NewServer(mux)
	t.Cleanup(func() {
		httpServer.Close()
		if testConnection(state).Index != nil {
			_ = testConnection(state).Index.Close(nil)
		}
	})
	client := &http.Client{Timeout: 2 * time.Minute}
	_ = e2eOpenProjectAction(t, client, httpServer.URL, root, "rebuild")
	dbPath := indexpath.Path(root, false)
	before, err := os.ReadFile(dbPath)
	if err != nil {
		t.Fatal(err)
	}

	entered := make(chan struct{})
	release := make(chan struct{})
	beforeIndexPublish = func() {
		close(entered)
		<-release
	}
	startBody, err := json.Marshal(map[string]any{"root": root, "action": "rebuild"})
	if err != nil {
		t.Fatal(err)
	}
	startHTTPResponse, err := client.Post(httpServer.URL+"/api/codegraph/project/tasks", "application/json", bytes.NewReader(startBody))
	if err != nil {
		t.Fatal(err)
	}
	if startHTTPResponse.StatusCode != http.StatusAccepted {
		body, _ := io.ReadAll(startHTTPResponse.Body)
		_ = startHTTPResponse.Body.Close()
		t.Fatalf("start task status = %d; body=%s", startHTTPResponse.StatusCode, body)
	}
	var startResponse e2eProjectTask
	if err := json.NewDecoder(startHTTPResponse.Body).Decode(&startResponse); err != nil {
		_ = startHTTPResponse.Body.Close()
		t.Fatal(err)
	}
	_ = startHTTPResponse.Body.Close()
	select {
	case <-entered:
	case <-time.After(30 * time.Second):
		t.Fatal("HTTP rebuild did not reach the pre-publication barrier")
	}

	conflictResponse, err := client.Post(httpServer.URL+"/api/codegraph/project/tasks", "application/json", bytes.NewReader(startBody))
	if err != nil {
		t.Fatal(err)
	}
	if conflictResponse.StatusCode != http.StatusConflict {
		_ = conflictResponse.Body.Close()
		t.Fatalf("concurrent task status = %d, want %d", conflictResponse.StatusCode, http.StatusConflict)
	}
	_ = conflictResponse.Body.Close()

	cancelResponse, err := client.Post(httpServer.URL+"/api/codegraph/project/tasks/"+url.PathEscape(startResponse.ID)+"/cancel", "application/json", nil)
	if err != nil {
		t.Fatal(err)
	}
	if cancelResponse.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(cancelResponse.Body)
		_ = cancelResponse.Body.Close()
		t.Fatalf("cancel status = %d; body=%s", cancelResponse.StatusCode, body)
	}
	var cancelling e2eProjectTask
	if err := json.NewDecoder(cancelResponse.Body).Decode(&cancelling); err != nil {
		_ = cancelResponse.Body.Close()
		t.Fatal(err)
	}
	_ = cancelResponse.Body.Close()
	if cancelling.State != "cancelling" {
		t.Fatalf("cancel response state = %q, want cancelling", cancelling.State)
	}
	close(release)

	deadline := time.Now().Add(30 * time.Second)
	for {
		status := e2eGet[e2eProjectTask](t, client, httpServer.URL+"/api/codegraph/project/tasks/"+url.PathEscape(startResponse.ID))
		if status.State == "cancelled" {
			break
		}
		if status.State == "failed" || time.Now().After(deadline) {
			t.Fatalf("HTTP cancellation terminal state = %+v", status)
		}
		time.Sleep(20 * time.Millisecond)
	}
	after, err := os.ReadFile(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(after, before) {
		t.Fatal("HTTP cancellation replaced the active code index")
	}
}

type graphNodeAlias struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Kind        string `json:"kind"`
	Language    string `json:"language"`
	TypeName    string `json:"type_name"`
	FilePath    string `json:"file_path"`
	StartLine   int    `json:"start_line"`
	WorkspaceID string `json:"workspace_id"`
	RepoPrefix  string `json:"repo_prefix"`
	ProjectID   string `json:"project_id"`
	ScopeID     string `json:"scope_id"`
	Package     string `json:"package"`
}

type graphEdgeAlias struct {
	From string `json:"from"`
	To   string `json:"to"`
	Kind string `json:"kind"`
}

type e2eStatus struct {
	Ready        bool  `json:"ready"`
	DatabaseSize int64 `json:"database_size"`
	Stats        struct {
		TotalNodes int `json:"total_nodes"`
		TotalEdges int `json:"total_edges"`
	} `json:"stats"`
}

type e2eProjectTask struct {
	ID    string `json:"id"`
	State string `json:"state"`
}

func e2eStartProjectTask(t *testing.T, client *http.Client, baseURL, root string) e2eProjectTask {
	return e2eStartProjectTaskAction(t, client, baseURL, root, "load")
}

// e2eStartProjectTaskAction starts a project task with the requested action.
func e2eStartProjectTaskAction(t *testing.T, client *http.Client, baseURL, root, action string) e2eProjectTask {
	t.Helper()
	body, err := json.Marshal(map[string]any{"root": root, "action": action})
	if err != nil {
		t.Fatalf("encode async project task: %v", err)
	}
	request, err := http.NewRequest(http.MethodPost, baseURL+"/api/codegraph/project/tasks", bytes.NewReader(body))
	if err != nil {
		t.Fatalf("create async project task request: %v", err)
	}
	request.Header.Set("Content-Type", "application/json")
	response, err := client.Do(request)
	if err != nil {
		t.Fatalf("send async project task request: %v", err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusAccepted {
		payload, _ := io.ReadAll(response.Body)
		t.Fatalf("async project task returned %d: %s", response.StatusCode, payload)
	}
	var task e2eProjectTask
	if err := json.NewDecoder(response.Body).Decode(&task); err != nil {
		t.Fatalf("decode async project task: %v", err)
	}
	return task
}

// e2eProjectPath resolves a fixture path and fails when the required data is absent.
func e2eProjectPath(t *testing.T, parts ...string) string {
	t.Helper()
	path, err := filepath.Abs(filepath.Join(parts...))
	if err != nil {
		t.Fatalf("resolve E2E path: %v", err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("inspect E2E path %s: %v", path, err)
	}
	return path
}

// e2eOpenProject loads the fixture index through the asynchronous task API.
func e2eOpenProject(t *testing.T, client *http.Client, baseURL, root string) e2eStatus {
	return e2eOpenProjectAction(t, client, baseURL, root, "load")
}

// e2eOpenProjectAction waits for a project task and returns the resulting status.
func e2eOpenProjectAction(t *testing.T, client *http.Client, baseURL, root, action string) e2eStatus {
	t.Helper()
	task := e2eStartProjectTaskAction(t, client, baseURL, root, action)
	deadline := time.Now().Add(30 * time.Second)
	for task.State == "queued" || task.State == "running" || task.State == "cancelling" {
		if time.Now().After(deadline) {
			t.Fatalf("project task did not finish: %+v", task)
		}
		time.Sleep(100 * time.Millisecond)
		task = e2eGet[e2eProjectTask](t, client, baseURL+"/api/codegraph/project/tasks/"+url.PathEscape(task.ID))
	}
	if task.State != "succeeded" {
		t.Fatalf("project task = %+v", task)
	}
	return e2eGet[e2eStatus](t, client, baseURL+"/api/codegraph/status")
}

// e2eGet sends an HTTP GET request and decodes its JSON response.
func e2eGet[T any](t *testing.T, client *http.Client, requestURL string) T {
	t.Helper()
	return e2eRequest[T](t, client, http.MethodGet, requestURL, nil)
}

// e2eFindNode selects a named node from a real API response.
func e2eFindNode(t *testing.T, nodes []graphNodeAlias, text, wantKind string) graphNodeAlias {
	t.Helper()
	for _, node := range nodes {
		if node.Kind == wantKind && strings.Contains(strings.ToLower(node.Name), strings.ToLower(text)) {
			return node
		}
	}
	t.Fatalf("could not find %s node containing %q in %+v", wantKind, text, nodes)
	return graphNodeAlias{}
}

// e2eRequest sends an HTTP request and requires a successful JSON response.
func e2eRequest[T any](t *testing.T, client *http.Client, method, requestURL string, body []byte) T {
	t.Helper()
	request, err := http.NewRequest(method, requestURL, bytes.NewReader(body))
	if err != nil {
		t.Fatalf("create %s request: %v", method, err)
	}
	if body != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	response, err := client.Do(request)
	if err != nil {
		t.Fatalf("send %s %s: %v", method, requestURL, err)
	}
	defer response.Body.Close()
	payload, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatalf("read %s %s response: %v", method, requestURL, err)
	}
	if response.StatusCode != http.StatusOK {
		t.Fatalf("%s %s returned %d: %s", method, requestURL, response.StatusCode, payload)
	}
	var result T
	if err := json.Unmarshal(payload, &result); err != nil {
		t.Fatalf("decode %s %s response: %v; body=%s", method, requestURL, err, payload)
	}
	return result
}
