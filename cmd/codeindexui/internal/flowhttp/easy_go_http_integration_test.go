package flowhttp

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/winezer0/codeindex/analysiscontract"
	"github.com/winezer0/codeindex/cmd/codeindexui/internal/graphview"
	"github.com/winezer0/codeindex/cmd/codeindexui/internal/webtest/httpfixture"
	"github.com/winezer0/codeindex/graph/graph_sqlite"
	"github.com/winezer0/codeindex/graph/graphquery"
	"github.com/winezer0/codeindex/indexer"
	"github.com/winezer0/codeindex/internal/testfixture"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/tsmgr"
)

func easyGoCommandID(t *testing.T, store *graph_sqlite.Store) string {
	t.Helper()
	nodes, err := store.FindNodesByNameContext(t.Context(), "Command")
	require.NoError(t, err)
	var ids []string
	for _, node := range nodes {
		if node.QualName == "os/exec.Command" && node.ModuleClass == basetypes.ModuleStandardLibrary {
			ids = append(ids, node.ID)
		}
	}
	require.Len(t, ids, 1, "unique standard-library Command")
	_, err = basetypes.ParseNativeID(ids[0])
	require.NoError(t, err)
	return ids[0]
}

// TestHTTPGoSecCodeRejectsSharedFormatterCallers checks real SQLite sink-only paths.
func TestHTTPGoSecCodeRejectsSharedFormatterCallers(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping real go-sec-code indexing and HTTP integration in short mode")
	}
	root, err := testfixture.Path("others/go-sec-code")
	if err != nil {
		t.Fatal(err)
	}
	config := indexer.DefaultConfig()
	config.EnableLSP, config.EnableSCIP = false, false
	config.EnableSemanticPhase = true
	provider := httpfixture.NewIndexedWebProviderWithConfig(t, root, "go-sec-code.sqlite", config)
	endpointHandler := testHandlerWithRoot(t, provider, root)
	nodes, err := provider.FindNodesByNameContext(t.Context(), "Command")
	if err != nil {
		t.Fatal(err)
	}
	var sinkIDs []string
	for _, node := range nodes {
		if node.QualName == "os/exec.Command" {
			sinkIDs = append(sinkIDs, node.ID)
		}
	}
	if len(sinkIDs) == 0 {
		t.Fatal("Command sink missing")
	}
	result := querySinkSearch(t, endpointHandler, "Command", sinkIDs)
	seen := map[string]bool{}
	matchedPaths := map[string]bool{}
	for _, path := range result.DataPaths {
		var chain []string
		for _, node := range path.Nodes {
			if node == nil {
				continue
			}
			if node.QualName == "unsafe.BadTemplate1" || node.QualName == "unsafe.BadTemplate2" {
				t.Fatalf("unrelated formatter caller in Command path: %s", node.QualName)
			}
			seen[node.QualName] = true
			chain = append(chain, node.QualName)
		}
		for _, edge := range path.Edges {
			if edge != nil && edge.Kind == string(basetypes.EdgeReturnsTo) && edge.FilePath == "pkg/handler/safe/exec.go" && edge.Line == 10 {
				if edge.Origin != basetypes.OriginASTResolved {
					t.Fatalf("safe request assignment origin=%s, want ast_resolved", edge.Origin)
				}
			}
			if edge != nil && edge.Kind == string(basetypes.EdgeValueFlow) && edge.FilePath == "pkg/handler/unsafe/exec.go" && edge.Line == 18 {
				if edge.Origin != basetypes.OriginASTResolved {
					t.Fatalf("modeled formatter propagation origin=%s, want ast_resolved", edge.Origin)
				}
			}
			if edge != nil && basetypes.OriginScore(edge.Origin) < basetypes.OriginScore(basetypes.OriginASTResolved) {
				t.Logf("path limiting edge: kind=%s origin=%s", edge.Kind, edge.Origin)
			}
		}
		if slices.Contains(chain, "unsafe.DigHost") && slices.Contains(chain, "unsafe.cmd") {
			if path.Confidence != basetypes.OriginScore(basetypes.OriginASTResolved) {
				t.Fatalf("unsafe formatter path confidence=%v, want 0.9: %v", path.Confidence, chain)
			}
			if slices.Contains(chain, "unsafe.host") {
				matchedPaths["argument propagation"] = true
			} else {
				matchedPaths["formatter return"] = true
			}
		}
		t.Logf("data path: %v", chain)
	}
	if !matchedPaths["argument propagation"] || !matchedPaths["formatter return"] {
		t.Fatalf("formatter paths = %v, want both return and argument propagation", matchedPaths)
	}
	for _, name := range []string{"safe.DigHost", "unsafe.DigHost", "unsafe.cmd", "os/exec.Command"} {
		if !seen[name] {
			t.Errorf("legitimate data path omitted %s", name)
		}
	}
	t.Logf("real go-sec-code query: call paths=%d data paths=%d", len(result.Paths), len(result.DataPaths))
	t.Run("Output preserves discovered sink ownership", func(t *testing.T) {
		owners, err := provider.FindNodesByNameContext(t.Context(), "DigHost")
		if err != nil {
			t.Fatal(err)
		}
		for _, owner := range owners {
			edges, err := provider.GetOutEdgesContext(t.Context(), owner.ID)
			if err != nil {
				t.Fatal(err)
			}
			for _, edge := range edges {
				if edge.Kind == basetypes.EdgeCalls && basetypes.ToNodeFromID(edge.To).Name == "Output" {
					if len(basetypes.CallReceiverValues(edge.Meta)) != 1 {
						t.Fatalf("Output receiver identity missing for %s", owner.QualName)
					}
				}
			}
		}
		nodes, err := provider.FindNodesByNameContext(t.Context(), "Output")
		if err != nil {
			t.Fatal(err)
		}
		var ids []string
		for _, node := range nodes {
			if node.PkgName == "os/exec" {
				ids = append(ids, node.ID)
			}
		}
		if len(ids) == 0 {
			t.Fatal("Output target missing")
		}
		result := querySinkSearch(t, endpointHandler, "Output", ids)
		require.False(t, result.diagnosticsFor(basetypes.FlowTaint).CoverageLimited, "receiver selections must not mark independent Output arguments incomplete")
		filteredFiles := map[string]bool{}
		for _, gap := range result.diagnosticsFor(basetypes.FlowTaint).GapEvidence {
			if gap.Diagnostic != nil && gap.Diagnostic.FilePath != "" {
				file := gap.Diagnostic.FilePath
				if file != "pkg/handler/safe/exec.go" && file != "pkg/handler/unsafe/exec.go" {
					t.Fatalf("unrelated Output operation diagnostic: %+v", gap)
				}
			}
			if gap.BoundaryEdge != nil && gap.BoundaryEdge.FilePath != "" {
				file := gap.BoundaryEdge.FilePath
				if file != "pkg/handler/safe/exec.go" && file != "pkg/handler/unsafe/exec.go" {
					t.Fatalf("unrelated Output diagnostic: %+v", gap)
				}
				if gap.Code == analysiscontract.GapAccessValueFlowUnproven {
					require.Equal(t, analysiscontract.DiagnosticFiltered, gap.Nature)
					filteredFiles[file] = true
				}
			}
		}
		require.Equal(t, map[string]bool{"pkg/handler/safe/exec.go": true, "pkg/handler/unsafe/exec.go": true}, filteredFiles)
		seen := map[string]bool{}
		for _, path := range result.DataPaths {
			matched := false
			for _, node := range path.Nodes {
				if node == nil {
					continue
				}
				if slices.Contains(ids, node.ID) {
					matched = true
				}
				if node.QualName == "safe.DigHost" || node.QualName == "unsafe.DigHost" {
					seen[node.QualName] = true
				}
				if node.Kind == "contract" && node.ID != "" && !slices.ContainsFunc(path.Nodes, func(n *graphview.Node) bool {
					return n != nil && (n.QualName == "safe.DigHost" || n.QualName == "unsafe.DigHost")
				}) {
					t.Fatalf("unrelated route in Output path: %s", node.ID)
				}
			}
			if !matched {
				t.Fatalf("shifted data path lost Output: %+v", path)
			}
		}
		if !seen["safe.DigHost"] || !seen["unsafe.DigHost"] {
			t.Fatalf("missing legitimate Output paths: %v", seen)
		}
		t.Logf("Output call paths=%d data paths=%d discoveries=%d", len(result.Paths), len(result.DataPaths), len(result.SinkDiscoveries))
	})
	t.Run("direct Write retains independent file results", func(t *testing.T) {
		nodes, err := provider.FindNodesByNameContext(t.Context(), "Write")
		require.NoError(t, err)
		var ids []string
		for _, node := range nodes {
			if node.PkgName == "net/http" {
				ids = append(ids, node.ID)
			}
		}
		require.NotEmpty(t, ids)
		result := querySinkSearch(t, endpointHandler, "Write", ids)
		require.NotEmpty(t, result.DataPaths)
		var handlers []string
		for _, path := range result.DataPaths {
			require.NotEmpty(t, path.Nodes)
			require.Contains(t, ids, path.Nodes[len(path.Nodes)-1].ID)
			for _, node := range path.Nodes {
				handlers = append(handlers, node.QualName)
			}
		}
		require.Contains(t, handlers, "research.MistakeCleanPath")
		require.Contains(t, handlers, "safe.DigHost")
		require.Contains(t, handlers, "unsafe.DigHost")
	})
}

// querySinkSearch checks repeatable HTTP evidence and reports query cost without indexing time.
func querySinkSearch(t *testing.T, handler http.Handler, label string, ids []string) SearchResponse {
	t.Helper()
	body, err := json.Marshal(map[string]any{"to_ids": ids, "depth": 48, "max_paths": 100,
		"include_call_flow": true, "include_data_flow": true, "result_dedup": "conservative"})
	require.NoError(t, err)
	var first SearchResponse
	for pass := range 2 {
		started := time.Now()
		response := httpfixture.Serve(handler, http.MethodPost, "/api/codegraph/flow/search", string(body))
		elapsed := time.Since(started)
		require.Equal(t, http.StatusOK, response.Code, response.Body.String())
		var result SearchResponse
		require.NoError(t, json.Unmarshal(response.Body.Bytes(), &result))
		require.False(t, result.Truncation.Truncated)
		t.Logf("sink=%s pass=%d elapsed=%s calls=%d data=%d scanned_nodes=%d scanned_edges=%d truncation=%v",
			label, pass+1, elapsed, len(result.Paths), len(result.DataPaths), result.Truncation.ScannedNodes, result.Truncation.ScannedEdges, result.Truncation.Reasons)
		if pass == 0 {
			first = result
		} else {
			require.Equal(t, first, result, "repeated query changed evidence")
		}
	}
	return first
}

// TestHTTPGraphAllLoadsEasyGoRouteToCommand verifies the real index-to-WebUI path.
func TestHTTPGraphAllLoadsEasyGoRouteToCommand(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping real easy/go indexing and HTTP integration in short mode")
	}
	root, err := testfixture.Path("easy/go")
	if err != nil {
		t.Fatal(err)
	}
	provider := httpfixture.NewIndexedWebProvider(t, root, "easy-go.sqlite")
	commandID := easyGoCommandID(t, provider)

	query := url.Values{
		"limit":            {"400"},
		"node_kinds":       {"function,method,interface,type,contract"},
		"edge_kinds":       {"calls,references,implements,provides,route_to_handler,method_dispatch_to"},
		"include_unrs":     {"false"},
		"include_isolated": {"false"},
	}
	response := httpfixture.Serve(testHandler(t, provider), http.MethodGet, "/api/codegraph/graph/all?"+query.Encode(), "")
	if response.Code != http.StatusOK {
		t.Fatalf("graph response = %d %s", response.Code, response.Body.String())
	}
	var result struct {
		Nodes []*graphview.Node     `json:"nodes"`
		Edges []*graphview.Relation `json:"edges"`
	}
	if err = json.Unmarshal(response.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	assertEasyGoHTTPChain(t, result.Nodes, result.Edges, commandID)
	assertEasyGoPromotedMethodLocation(t, result.Nodes, result.Edges)
	lookup := httpfixture.Serve(testHandlerWithRoot(t, provider, root), http.MethodGet,
		"/api/codegraph/call-targets?file=cmd_exec%2Finterface_impl.go&line=10", "")
	require.Equal(t, http.StatusOK, lookup.Code, lookup.Body.String())
	var targetResult struct {
		State   string `json:"state"`
		Targets []struct {
			Definition struct {
				File string `json:"file"`
				Line int    `json:"line"`
			} `json:"definition"`
		} `json:"targets"`
	}
	require.NoError(t, json.Unmarshal(lookup.Body.Bytes(), &targetResult))
	require.Equal(t, "unique", targetResult.State)
	require.Len(t, targetResult.Targets, 1)
	require.Equal(t, "common/vuln_parent.go", targetResult.Targets[0].Definition.File)
	require.Equal(t, 9, targetResult.Targets[0].Definition.Line)

	flowResponse := httpfixture.Serve(testHandler(t, provider), http.MethodPost, "/api/codegraph/flow/search", `{
		"to_ids":["`+commandID+`"],
		"depth":24,
		"max_paths":100,
		"include_call_flow":false,
		"include_data_flow":true
	}`)
	if flowResponse.Code != http.StatusOK {
		t.Fatalf("sink-only flow response = %d %s", flowResponse.Code, flowResponse.Body.String())
	}
	var flowResult SearchResponse
	if err = json.Unmarshal(flowResponse.Body.Bytes(), &flowResult); err != nil {
		t.Fatal(err)
	}
	assertEasyGoSinkOnlyValuePaths(t, flowResult)
	callResponse := httpfixture.Serve(testHandler(t, provider), http.MethodPost, "/api/codegraph/flow/search", `{
		"to_ids":["`+commandID+`"],
		"depth":24,
		"max_paths":100,
		"include_call_flow":true,
		"include_data_flow":false,
		"result_dedup":"conservative"
	}`)
	if callResponse.Code != http.StatusOK {
		t.Fatalf("sink-only call response = %d %s", callResponse.Code, callResponse.Body.String())
	}
	var callResult SearchResponse
	if err = json.Unmarshal(callResponse.Body.Bytes(), &callResult); err != nil {
		t.Fatal(err)
	}
	assertEasyGoCallEntryDedup(t, callResult)
}

// assertEasyGoPromotedMethodLocation checks source navigation across embedded types.
func assertEasyGoPromotedMethodLocation(t *testing.T, nodes []*graphview.Node, edges []*graphview.Relation) {
	t.Helper()
	byID := make(map[string]*graphview.Node, len(nodes))
	for _, node := range nodes {
		byID[node.ID] = node
	}
	var targets []string
	for _, edge := range edges {
		if edge.Kind != string(basetypes.EdgeCalls) || filepath.ToSlash(edge.FilePath) != "cmd_exec/interface_impl.go" || edge.Line != 10 {
			continue
		}
		target := byID[edge.To]
		require.NotNil(t, target)
		targets = append(targets, fmt.Sprintf("%s:%d", filepath.ToSlash(target.FilePath), target.StartLine))
	}
	require.Equal(t, []string{"common/vuln_parent.go:9"}, targets)
}

func assertEasyGoCallEntryDedup(t *testing.T, result SearchResponse) {
	t.Helper()
	for _, path := range result.Paths {
		if len(path.Edges) == 0 || path.Edges[0] == nil || path.Edges[0].Kind != string(basetypes.EdgeRouteToHandler) {
			continue
		}
		binding, ok := graphview.FrameworkBindingOf(path.Edges[0])
		if !ok || !binding.Valid() || binding.RegistrationID == "" || binding.DispatchID == "" {
			t.Fatalf("route entry binding = %+v, edge = %+v", binding, path.Edges[0])
		}
	}
	if len(result.Paths) != 2 {
		for _, path := range result.Paths {
			var names []string
			for _, node := range path.Nodes {
				names = append(names, node.QualName)
			}
			candidate := flowEntryCandidate(path)
			t.Logf("path %v: binding=%q canonical=%t, edges=%v", names, candidate.BindingKey, candidate.Canonical, candidate.Edges)
		}
		t.Fatalf("call paths = %d, want two contract-backed branches", len(result.Paths))
	}
	for _, path := range result.Paths {
		if len(path.Nodes) == 0 || path.Nodes[0] == nil || path.Nodes[0].Kind != string(basetypes.KindContract) {
			t.Fatalf("call path root = %+v, want contract", path.Nodes)
		}
		if len(path.EntryEvidence) != 1 || path.EntryEvidence[0].Kind != string(basetypes.KindEvent) {
			t.Fatalf("entry evidence = %+v, want one merged event", path.EntryEvidence)
		}
	}
}

func assertEasyGoSinkOnlyValuePaths(t *testing.T, result SearchResponse) {
	t.Helper()
	var childBranch, interfaceBranch, requestOrigin bool
	for _, path := range result.DataPaths {
		seen := make(map[string]bool, len(path.Nodes))
		locations := make(map[string]bool, len(path.Nodes))
		for _, node := range path.Nodes {
			if node != nil {
				seen[node.QualName] = true
				locations[filepath.ToSlash(node.FilePath)] = true
			}
		}
		if seen["main.mode"] {
			t.Fatalf("sink-only flow included unrelated main.mode: %+v", path)
		}
		completeBoundary := seen["http::ANY::/exec"] && seen["main.execHandler"] && seen["net/url.Values.Get"] && seen["os/exec.Command"]
		requestOrigin = requestOrigin || completeBoundary
		childBranch = childBranch || (completeBoundary && locations["func_call.go"] && locations["common/vuln_child.go"] && locations["common/vuln_parent.go"])
		interfaceBranch = interfaceBranch || (completeBoundary && locations["func_call.go"] && locations["cmd_exec/interface_impl.go"] && locations["common/vuln_parent.go"])
	}
	if !requestOrigin || !childBranch || !interfaceBranch {
		t.Fatalf("sink-only flow omitted cross-procedure request paths: paths=%+v gaps=%+v", result.DataPaths, result.diagnosticsFor(basetypes.FlowTaint).Gaps)
	}
	for _, gap := range result.diagnosticsFor(basetypes.FlowTaint).Gaps {
		if gap == graphquery.GapSinkBindingMissing || gap == graphquery.GapNoPath {
			t.Fatalf("sink-only flow reported %q despite complete value paths", gap)
		}
	}
}

// TestHTTPFlowSearchCodeLocationMetadataSQLite verifies code-anchor metadata
// through the real indexer, SQLite provider, graph query, and HTTP route.
func TestHTTPFlowSearchCodeLocationMetadataSQLite(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping SQLite code-anchor integration in short mode")
	}
	root, err := testfixture.Path("easy/go")
	if err != nil {
		t.Fatal(err)
	}
	databasePath := filepath.Join(t.TempDir(), "easy-go-anchor.sqlite")
	writer, err := graph_sqlite.Open(databasePath)
	if err != nil {
		t.Fatal(err)
	}
	registry := tsmgr.NewRegistry()
	registry.RegisterAll()
	config := indexer.DefaultConfig()
	config.MaxWorkers = 1
	config.CrashIsolation = false
	config.EnableLSP = false
	config.EnableSCIP = false
	config.EnableSemanticPhase = false
	idx, err := indexer.New(writer, registry, config, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = idx.IndexCtx(t.Context(), root); err != nil {
		t.Fatal(err)
	}
	if err = writer.Close(); err != nil {
		t.Fatal(err)
	}
	provider, err := graph_sqlite.OpenReadOnlyValidated(databasePath)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = provider.Close() })
	state := webQueryServerWithRoot(t, provider, root).state
	mux := http.NewServeMux()
	(&handler{state: state}).registerTestRoutes(mux)
	body := `{"source_patterns":["Query"],"sink_patterns":["exec\\.Command\\("]}`
	response := httpfixture.Serve(mux, http.MethodPost, "/api/codegraph/flow/anchors/resolve", body)
	if response.Code != http.StatusOK {
		t.Fatalf("code-location flow response = %d %s", response.Code, response.Body.String())
	}
	var result AnchorResolveResponse
	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if len(result.Occurrences) < 2 {
		t.Fatalf("code anchor occurrences = %+v", result.Occurrences)
	}
	var hasSource, hasSink, hasSelectable, hasCommandTarget bool
	for _, occurrence := range result.Occurrences {
		hasSource = hasSource || occurrence.Role == "source"
		hasSink = hasSink || occurrence.Role == "sink"
		for _, candidate := range occurrence.Candidates {
			hasSelectable = hasSelectable || candidate.Queryable
			if occurrence.Role == "sink" && candidate.Kind == anchorKindCallTarget && candidate.Node != nil && candidate.Node.QualName == "os/exec.Command" {
				hasCommandTarget = true
			}
		}
	}
	if !hasSource || !hasSink || !hasSelectable || !hasCommandTarget {
		t.Fatalf("code anchor candidates = %+v", result.Occurrences)
	}
	for _, test := range []struct {
		name, packageName string
		wantCommand       bool
	}{
		{name: "source package includes external target", packageName: "common", wantCommand: true},
		{name: "target package does not include source", packageName: "os/exec", wantCommand: false},
	} {
		t.Run(test.name, func(t *testing.T) {
			body := `{"sink_patterns":["exec\\.Command\\("],"package":"` + test.packageName + `"}`
			filtered := httpfixture.Serve(mux, http.MethodPost, "/api/codegraph/flow/anchors/resolve", body)
			if filtered.Code != http.StatusOK {
				t.Fatalf("filtered response = %d %s", filtered.Code, filtered.Body.String())
			}
			var resolved AnchorResolveResponse
			if err := json.Unmarshal(filtered.Body.Bytes(), &resolved); err != nil {
				t.Fatal(err)
			}
			found := false
			for _, occurrence := range resolved.Occurrences {
				for _, candidate := range occurrence.Candidates {
					found = found || candidate.Kind == anchorKindCallTarget && candidate.Node != nil && candidate.Node.QualName == "os/exec.Command"
				}
			}
			if found != test.wantCommand {
				t.Fatalf("Command target found = %t, want %t; occurrences = %+v", found, test.wantCommand, resolved.Occurrences)
			}
		})
	}
}

func assertEasyGoHTTPChain(t *testing.T, nodes []*graphview.Node, edges []*graphview.Relation, commandID string) {
	t.Helper()
	present := make(map[string]bool, len(nodes))
	var routeID string
	for _, node := range nodes {
		present[node.ID] = true
		if node.Kind == string(basetypes.KindContract) && node.QualName == "http::ANY::/exec" && node.FilePath == "main.go" && node.StartLine == 8 && node.StartCol == 2 {
			if routeID != "" {
				t.Fatal("duplicate /exec registration")
			}
			routeID = node.ID
		}
		if node.QualName == "os/exec.Command" {
			if node.Ecosys != "" || node.ModuleClass != basetypes.ModuleStandardLibrary || node.ResolutionState != basetypes.ResolutionExternal || !node.External {
				t.Fatalf("os/exec.Command metadata = %+v", node)
			}
			if node.ArgCount == nil || !node.ArgCount.Contains(3) {
				t.Fatalf("os/exec.Command arg count = %+v", node.ArgCount)
			}
		}
	}
	if routeID == "" || !present[commandID] {
		t.Fatalf("route=%v command=%v, want exact easy/go nodes", routeID != "", present[commandID])
	}
	adjacency := make(map[string][]*graphview.Relation)
	for _, edge := range edges {
		adjacency[edge.From] = append(adjacency[edge.From], edge)
	}
	type pathState struct {
		node     string
		sawRoute bool
	}
	frontier := []pathState{{node: routeID}}
	visited := map[pathState]bool{frontier[0]: true}
	for len(frontier) > 0 {
		current := frontier[0]
		frontier = frontier[1:]
		for _, edge := range adjacency[current.node] {
			if edge.Kind != string(basetypes.EdgeRouteToHandler) && edge.Kind != string(basetypes.EdgeCalls) {
				continue
			}
			next := pathState{node: edge.To, sawRoute: current.sawRoute || edge.Kind == string(basetypes.EdgeRouteToHandler)}
			if next.node == commandID && next.sawRoute {
				return
			}
			if !visited[next] {
				visited[next] = true
				frontier = append(frontier, next)
			}
		}
	}
	t.Fatalf("no route_to_handler/calls chain from route to os/exec.Command; edges=%d", len(edges))
}
