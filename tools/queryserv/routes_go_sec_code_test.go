package queryserv_test

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/indexer"
	"github.com/winezer0/codeindex/tools/queryserv"
	contract "github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

// TestQueryRoutesGoSecCodeCoalescesParserAndContractProjections verifies the real Go fixture route contract.
func TestQueryRoutesGoSecCodeCoalescesParserAndContractProjections(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping full go-sec-code indexing integration")
	}
	root, err := filepath.Abs(filepath.Join("..", "..", "..", "vulndemo", "others", "go-sec-code"))
	if err != nil {
		t.Fatalf("resolve fixture: %v", err)
	}
	store := graph_memory.New()
	cfg := indexer.DefaultConfig()
	cfg.MaxWorkers = 1
	cfg.CrashIsolation = false
	cfg.EnableLSP = false
	cfg.EnableSCIP = false
	cfg.EnableSemanticPhase = false
	registry := indexer.NewRegistry()
	t.Cleanup(func() {
		if err := registry.Close(); err != nil {
			t.Error(err)
		}
	})
	idx, err := indexer.New(store, registry, cfg, nil)
	if err != nil {
		t.Fatalf("new indexer: %v", err)
	}
	t.Cleanup(func() {
		if err := idx.Close(); err != nil {
			t.Error(err)
		}
	})
	if _, err := idx.IndexCtx(t.Context(), root); err != nil {
		t.Fatalf("index fixture: %v", err)
	}
	service, err := queryserv.NewService(store)
	if err != nil {
		t.Fatalf("new query service: %v", err)
	}
	t.Cleanup(func() {
		if err := service.CloseSourceOperations(); err != nil {
			t.Error(err)
		}
	})
	nodes, err := graph_store.ReadAllNodesStrict(t.Context(), store)
	if err != nil {
		t.Fatalf("read nodes: %v", err)
	}
	paths := make([]string, 0)
	for _, node := range nodes {
		if node != nil && node.FilePath != "" {
			paths = append(paths, node.FilePath)
		}
	}
	result, err := service.QueryRoutes(t.Context(), contract.RouteQueryRequest{Paths: paths, Languages: []string{"go"}})
	if err != nil {
		t.Fatalf("query routes: %v", err)
	}
	if len(result.Routes) != 23 || len(result.Gaps) != 0 {
		for _, route := range result.Routes {
			t.Logf("route id=%s name=%q path=%q methods=%v file=%s line=%d handlers=%d", route.Route.ID, route.Route.Name, route.Path, route.Methods, route.Route.FilePath, route.Route.StartLine, len(route.Handlers))
		}
		t.Fatalf("routes=%d gaps=%d, want 23 fully bound routes", len(result.Routes), len(result.Gaps))
	}
	for _, route := range result.Routes {
		if route.Route.StartLine <= 0 {
			t.Errorf("route %q has no registration line: %#v", route.Path, route.Route)
		}
		for _, handler := range route.Handlers {
			if handler.StartLine <= 0 {
				t.Errorf("route %q handler %q has no line: %#v", route.Path, handler.Name, handler)
			}
		}
	}
	edges, err := graph_store.ReadAllEdgesStrict(t.Context(), store)
	if err != nil {
		t.Fatalf("read edges: %v", err)
	}
	assertUnsafeDigTaintPath(t, service, nodes, edges, result.Routes)
	assertGetQueryTaintPath(t, service, nodes)
	assertQueryTaintPreparation(t, root, cfg, service, nodes)
}

func assertUnsafeDigTaintPath(t *testing.T, service *queryserv.Service, nodes []*basetypes.Node, graphEdges []*basetypes.Edge, routes []contract.RouteInfo) {
	t.Helper()
	var sourceID, sinkID string
	for _, route := range routes {
		if route.Path == "/unsafe/dig" {
			sourceID = route.Route.ID
			break
		}
	}
	nodesByID := make(map[string]*basetypes.Node, len(nodes))
	for _, node := range nodes {
		if node == nil {
			continue
		}
		nodesByID[node.ID] = node
		if node.QualName == "os/exec.Command" {
			sinkID = node.ID
		}
	}
	if sourceID == "" || sinkID == "" {
		t.Fatalf("unsafe/dig source=%q sink=%q", sourceID, sinkID)
	}
	foundBinding := false
	for _, edge := range graphEdges {
		if edge == nil || edge.Kind != basetypes.EdgeProvides || edge.To != sourceID {
			continue
		}
		binding, _ := basetypes.FrameworkBindingFromMeta(edge.Meta)
		if binding.Valid() {
			foundBinding = true
			break
		}
		t.Logf("unbound provides edge: from=%s to=%s file=%s line=%d origin=%s vias=%v meta=%#v", edge.From, edge.To, edge.SourceFile, edge.Line, edge.Origin, edge.Vias, edge.Meta)
	}
	if !foundBinding {
		t.Fatal("unsafe/dig has no authoritative persisted framework binding")
	}
	result, err := service.QueryFlowPaths(context.Background(), contract.FlowPathRequest{
		SourceIDs: []string{sourceID},
		TargetIDs: []string{sinkID},
		FlowQueryOptions: contract.FlowQueryOptions{Profile: basetypes.FlowTaint,
			MaxDepth:   10,
			Limit:      8,
			ScanBudget: 1000,
		},
	})
	if err != nil {
		t.Fatalf("query unsafe/dig taint path: %v", err)
	}
	if len(result.Paths) != 1 || len(result.Gaps) == 0 {
		t.Fatalf("unsafe/dig paths=%d gaps=%+v, want one path and branch gaps", len(result.Paths), result.Gaps)
	}
	pathNodeIDs := make(map[string]struct{}, len(result.Paths[0].NodeIDs))
	for _, nodeID := range result.Paths[0].NodeIDs {
		pathNodeIDs[nodeID] = struct{}{}
	}
	for _, gap := range result.Gaps {
		if gap.From == sourceID && gap.To == "" && gap.BreakpointNodeID != "" {
			continue
		}
		boundary := gap.BoundaryEdge
		if gap.Code != basetypes.GapOpaqueValueFlow || boundary == nil || boundary.Kind != basetypes.EdgeArgOf ||
			gap.From != boundary.From || gap.To == "" || gap.BreakpointNodeID != boundary.To || gap.Diagnostic == nil {
			t.Fatalf("unsafe/dig gap is not rooted at the source or a concrete unknown call on its path: %+v", gap)
		}
		for _, nodeID := range []string{gap.From, gap.To, gap.BreakpointNodeID} {
			if _, onPath := pathNodeIDs[nodeID]; !onPath {
				t.Fatalf("unsafe/dig gap references a node outside its candidate path: gap=%+v path=%v", gap, result.Paths[0].NodeIDs)
			}
		}
		breakpoint := nodesByID[gap.BreakpointNodeID]
		if breakpoint == nil || breakpoint.QualName != "fmt.Sprintf" || gap.Diagnostic.Message != "call argument-to-return propagation has no semantic evidence" {
			t.Fatalf("unsafe/dig unknown call gap lost its concrete operation identity: gap=%+v breakpoint=%+v", gap, breakpoint)
		}
	}
	if result.Paths[0].Classification != contract.FlowPathCandidate {
		t.Fatalf("unsafe/dig classification=%q, want candidate without explicit endpoint slots", result.Paths[0].Classification)
	}
	forbidden := map[string]struct{}{
		"pkg.InitRouter": {}, "safe.DigHost": {}, "unsafe.BadTemplate1": {}, "unsafe.BadTemplate2": {},
		"unsafe.BadFileRead1": {}, "unsafe.BadFileRead2": {}, "handler.Ping": {},
	}
	for _, nodeID := range result.Paths[0].NodeIDs {
		if node := nodesByID[nodeID]; node != nil {
			if _, found := forbidden[node.QualName]; found {
				t.Fatalf("unsafe/dig taint path contains forbidden node %q: %+v", node.QualName, result.Paths[0].NodeIDs)
			}
		}
	}
	edges := result.Paths[0].Edges
	if len(edges) == 0 || edges[len(edges)-1].Kind != basetypes.EdgeArgOf || !edges[len(edges)-1].HasArgIndex || edges[len(edges)-1].ArgIndex != 3 {
		t.Fatalf("unsafe/dig final edge = %+v, want arg_of sink binding at slot 3", edges)
	}
}

func assertGetQueryTaintPath(t *testing.T, service *queryserv.Service, nodes []*basetypes.Node) {
	t.Helper()
	var sourceID, sinkID string
	nodesByID := make(map[string]*basetypes.Node, len(nodes))
	for _, node := range nodes {
		if node == nil {
			continue
		}
		nodesByID[node.ID] = node
		switch node.QualName {
		case "github.com/gin-gonic/gin.Context.GetQuery":
			sourceID = node.ID
		case "os/exec.Command":
			sinkID = node.ID
		}
	}
	if sourceID == "" || sinkID == "" {
		t.Fatalf("GetQuery source=%q sink=%q", sourceID, sinkID)
	}
	result, err := service.QueryFlowPaths(context.Background(), contract.FlowPathRequest{
		SourceIDs: []string{sourceID},
		TargetIDs: []string{sinkID},
		FlowQueryOptions: contract.FlowQueryOptions{Profile: basetypes.FlowTaint,
			SourceReturnIndexes: map[string][]int{sourceID: {0}},
			TargetArgIndexes:    map[string][]int{sinkID: {3}},
			MaxDepth:            8,
			Limit:               8,
			ScanBudget:          1000,
		},
	})
	if err != nil {
		t.Fatalf("query GetQuery taint path: %v", err)
	}
	if len(result.Paths) != 1 {
		t.Fatalf("GetQuery paths=%d gaps=%+v, want one slot-bound path", len(result.Paths), result.Gaps)
	}
	pathNodeIDs := make(map[string]struct{}, len(result.Paths[0].NodeIDs))
	for _, nodeID := range result.Paths[0].NodeIDs {
		pathNodeIDs[nodeID] = struct{}{}
	}
	for _, gap := range result.Gaps {
		if gap.From == sourceID && gap.To == "" && gap.BreakpointNodeID != "" {
			continue
		}
		boundary := gap.BoundaryEdge
		if gap.Code != basetypes.GapOpaqueValueFlow || boundary == nil || boundary.Kind != basetypes.EdgeArgOf ||
			gap.From != boundary.From || gap.To == "" || gap.BreakpointNodeID != boundary.To || gap.Diagnostic == nil {
			t.Fatalf("GetQuery gap is not rooted at the source or a concrete unknown call on its path: %+v", gap)
		}
		for _, nodeID := range []string{gap.From, gap.To, gap.BreakpointNodeID} {
			if _, onPath := pathNodeIDs[nodeID]; !onPath {
				t.Fatalf("GetQuery gap references a node outside its candidate path: gap=%+v path=%v", gap, result.Paths[0].NodeIDs)
			}
		}
		breakpoint := nodesByID[gap.BreakpointNodeID]
		if breakpoint == nil || breakpoint.QualName != "fmt.Sprintf" || gap.Diagnostic.Message != "call argument-to-return propagation has no semantic evidence" {
			t.Fatalf("GetQuery unknown call gap lost its concrete operation identity: gap=%+v breakpoint=%+v", gap, breakpoint)
		}
	}
	if result.Paths[0].Classification != contract.FlowPathVerified {
		t.Fatalf("GetQuery classification=%q, want verified", result.Paths[0].Classification)
	}
	edges := result.Paths[0].Edges
	if len(edges) == 0 || edges[0].Kind != basetypes.EdgeReturnsTo || !edges[len(edges)-1].HasArgIndex || edges[len(edges)-1].ArgIndex != 3 {
		t.Fatalf("GetQuery path edges = %+v, want returns_to source and sink slot 3", edges)
	}
	if edges[0].CallSiteID == "" || edges[0].OccurrenceID == "" {
		t.Fatalf("GetQuery source binding lacks canonical occurrence identity: %+v", edges[0])
	}
	for index := 0; index+1 < len(edges); index++ {
		if edges[index].Kind == basetypes.EdgeArgOf && edges[index+1].Kind == basetypes.EdgeReturnsTo && edges[index].CallSiteID != edges[index+1].CallSiteID {
			t.Fatalf("cross-process binding callsites differ: arg=%q return=%q", edges[index].CallSiteID, edges[index+1].CallSiteID)
		}
	}
}

// querySQLFlowRequest binds exact source and sink slots in each independently indexed snapshot.
func querySQLFlowRequest(t *testing.T, nodes []*basetypes.Node) contract.FlowPathRequest {
	t.Helper()
	var sourceID, sinkID string
	for _, node := range nodes {
		if node == nil {
			continue
		}
		switch node.QualName {
		case "github.com/gin-gonic/gin.Context.Query":
			sourceID = node.ID
		case "database/sql.DB.QueryContext":
			sinkID = node.ID
		}
	}
	if sourceID == "" || sinkID == "" {
		t.Fatalf("Query source=%q sink=%q", sourceID, sinkID)
	}
	return contract.FlowPathRequest{
		SourceIDs: []string{sourceID},
		TargetIDs: []string{sinkID},
		FlowQueryOptions: contract.FlowQueryOptions{Profile: basetypes.FlowTaint,
			SourceReturnIndexes: map[string][]int{sourceID: {0}},
			TargetArgIndexes:    map[string][]int{sinkID: {2}},
			MaxDepth:            8,
			Limit:               8,
			ScanBudget:          1000,
		},
	}
}

// assertQueryTaintPreparation verifies explicit candidate discovery and scoped full-flow preparation.
func assertQueryTaintPreparation(t *testing.T, root string, cfg indexer.IndexConfig, base *queryserv.Service, nodes []*basetypes.Node) {
	t.Helper()
	request := querySQLFlowRequest(t, nodes)
	before, err := base.QueryFlowPaths(t.Context(), request)
	if err != nil || len(before.Paths) != 0 || len(before.Gaps) == 0 {
		t.Fatalf("base complex expression must retain its gap: result=%+v error=%v", before, err)
	}
	endpoints := append(append([]string(nil), request.SourceIDs...), request.TargetIDs...)
	discovered, err := base.DiscoverValueFlowCandidates(t.Context(), contract.ValueFlowDiscoveryRequest{EndpointIDs: endpoints})
	if err != nil || len(discovered.MissingEndpointIDs) != 0 || discovered.Truncation.Truncated {
		t.Fatalf("discover preparation owners: result=%+v error=%v", discovered, err)
	}
	ids := make([]string, 0, len(discovered.Candidates))
	for _, candidate := range discovered.Candidates {
		ids = append(ids, candidate.Node.ID)
	}
	if len(ids) == 0 {
		t.Fatal("sink has no preparation owners")
	}
	cfg = indexer.ApplyFullValueFlowCandidates(cfg, ids)
	registry := indexer.NewRegistryWithOptions(cfg.ParserOptions)
	t.Cleanup(func() {
		if err := registry.Close(); err != nil {
			t.Error(err)
		}
	})
	store := graph_memory.New()
	idx, err := indexer.New(store, registry, cfg, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := idx.Close(); err != nil {
			t.Error(err)
		}
	})
	indexed, err := idx.IndexCtx(t.Context(), root)
	if err != nil || len(indexed.FailedFiles) != 0 {
		t.Fatalf("prepare discovered owners: result=%+v error=%v", indexed, err)
	}
	service, err := queryserv.NewService(store)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := service.CloseSourceOperations(); err != nil {
			t.Error(err)
		}
	})
	preparedNodes, err := graph_store.ReadAllNodesStrict(t.Context(), store)
	if err != nil {
		t.Fatal(err)
	}
	edges, err := graph_store.ReadAllEdgesStrict(t.Context(), store)
	if err != nil {
		t.Fatal(err)
	}
	assertGetQueryTaintPath(t, service, preparedNodes)
	assertQueryTaintPath(t, service, preparedNodes, edges)
}

// assertQueryTaintPath requires actual source-return and sink-argument bindings after preparation.
func assertQueryTaintPath(t *testing.T, service *queryserv.Service, nodes []*basetypes.Node, graphEdges []*basetypes.Edge) {
	t.Helper()
	request := querySQLFlowRequest(t, nodes)
	sourceID, sinkID := request.SourceIDs[0], request.TargetIDs[0]
	result, err := service.QueryFlowPaths(t.Context(), request)
	if err != nil {
		t.Fatalf("query Query taint path: %v", err)
	}
	if len(result.Paths) == 0 {
		gapCodes := make(map[string]int)
		for _, gap := range result.Gaps {
			gapCodes[gap.Code]++
		}
		var sqlEdges []map[string]any
		for _, edge := range graphEdges {
			if edge == nil || edge.SourceFile != "pkg/handler/unsafe/sqli.go" ||
				!(edge.Kind == basetypes.EdgeReturnsTo && edge.Line == 20 ||
					edge.Kind == basetypes.EdgeValueFlow && edge.Line == 20 ||
					edge.Kind == basetypes.EdgeCalls && edge.To == sourceID ||
					edge.Kind == basetypes.EdgeArgOf && edge.To == sinkID) {
				continue
			}
			sqlEdges = append(sqlEdges, map[string]any{
				"kind": edge.Kind, "from": edge.From, "to": edge.To, "line": edge.Line, "state": edge.ResolutionState,
				"arg_index": edge.Meta[basetypes.MetaArgIndex], "callsite": edge.Meta[basetypes.MetaCallSiteID], "occurrence": edge.Meta[basetypes.MetaOccurrenceID],
				"callee": edge.Meta[basetypes.MetaCalleeTarget], "return_index": edge.Meta[basetypes.MetaReturnPosition],
			})
		}
		t.Fatalf("Query to QueryContext path missing: gap_codes=%v truncated=%t scanned_nodes=%d scanned_edges=%d sql_edges=%+v", gapCodes, result.Truncated, result.ScannedNodes, result.ScannedEdges, sqlEdges)
	}
}
