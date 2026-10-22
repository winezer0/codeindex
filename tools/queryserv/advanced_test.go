package queryserv

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_memory"
	toolscontract "github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

// TestHotspotExternalCandidates keeps unknown and local symbols while filtering before pagination.
func TestHotspotExternalCandidates(t *testing.T) {
	ctx := context.Background()
	g := graph_memory.New()
	nodes := []*basetypes.Node{
		node("a-local", basetypes.KindFunction, "Println", "local.go", 1),
		node("b-unknown", basetypes.KindFunction, "Unknown", "", 0),
		node("c-standard", basetypes.KindFunction, "Println", "std.go", 1),
		node("d-dependency", basetypes.KindFunction, "JSON", "dependency.go", 1),
		node("e-system", basetypes.KindFunction, "panic", "", 0),
		node("f-external", basetypes.KindFunction, "Write", "", 0),
		node("g-boundary", basetypes.KindFunction, "Send", "", 0),
	}
	nodes[0].ModuleClass = basetypes.ModuleLocalProject
	nodes[2].ModuleClass = basetypes.ModuleStandardLibrary
	nodes[3].ModuleClass = basetypes.ModuleDependency
	nodes[4].ModuleClass = basetypes.ModuleSystem
	nodes[5].ResolutionState = basetypes.ResolutionExternal
	nodes[6].CallBoundaryKind = basetypes.CallBoundaryHTTP
	if err := g.AddBatchContext(ctx, nodes, []*basetypes.Edge{edge("a-local", "c-standard", basetypes.EdgeCalls, 1)}); err != nil {
		t.Fatal(err)
	}
	svc, err := NewService(g)
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name    string
		include bool
		want    []string
	}{
		{"default", false, []string{"a-local", "b-unknown"}},
		{"include external", true, []string{"c-standard", "a-local", "b-unknown", "d-dependency", "e-system", "f-external", "g-boundary"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			result, err := svc.RiskHotspots(ctx, toolscontract.RiskHotspotsRequest{IncludeExternal: test.include, PageSize: 100})
			if err != nil {
				t.Fatal(err)
			}
			var ids []string
			for _, item := range result.Hotspots {
				ids = append(ids, item.Node.ID)
				if item.Node.ModuleClass != nodesIndex(nodes, item.Node.ID).ModuleClass {
					t.Fatalf("module class lost: %+v", item.Node)
				}
				if item.External != basetypes.IsExternalNode(nodesIndex(nodes, item.Node.ID)) {
					t.Fatalf("incorrect external flag: %+v", item)
				}
				if item.Score != float64(2*item.FanIn+item.FanOut) {
					t.Fatalf("score changed: %+v", item)
				}
			}
			if !reflect.DeepEqual(ids, test.want) || result.Total != len(test.want) {
				t.Fatalf("got %v total=%d; want %v", ids, result.Total, test.want)
			}
		})
	}
	page, err := svc.RiskHotspots(ctx, toolscontract.RiskHotspotsRequest{Page: 2, PageSize: 1})
	if err != nil {
		t.Fatal(err)
	}
	if page.Total != 2 || page.TotalPages != 2 || len(page.Hotspots) != 1 || page.Hotspots[0].Node.ID != "b-unknown" {
		t.Fatalf("wrong filtered page: %+v", page)
	}
}

// nodesIndex returns the matching test node for classification assertions.
func nodesIndex(nodes []*basetypes.Node, id string) *basetypes.Node {
	for _, node := range nodes {
		if node.ID == id {
			return node
		}
	}
	return nil
}

func TestAdvancedTools(t *testing.T) {
	svc := newTestService(t)
	tests := []struct {
		name string
		run  func() error
	}{
		{name: "hotspots", run: func() error {
			result, err := svc.RiskHotspots(context.Background(), toolscontract.RiskHotspotsRequest{})
			if err == nil && result.Formula != "score = 2*fan_in + project_fan_out + unknown_fan_out + min(log2(1+external_fan_out),3) + 5*entrypoint_reachable" {
				t.Fatalf("formula = %q", result.Formula)
			}
			return err
		}},
		{name: "impact budget", run: func() error {
			result, err := svc.DependencyImpact(context.Background(), toolscontract.DependencyImpactRequest{Target: "std::os/exec::Command", ScanBudget: 1})
			if err == nil && !result.Truncated {
				t.Fatalf("expected truncation")
			}
			return err
		}},
		{name: "edge explanation", run: func() error {
			result, err := svc.ExplainNodeEdges(context.Background(), toolscontract.ExplainNodeEdgesRequest{ID: "main.go::Handle"})
			if err == nil && len(result.Edges) == 0 {
				t.Fatalf("explanations empty")
			}
			return err
		}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if err := tc.run(); err != nil {
				t.Fatalf("tool: %v", err)
			}
		})
	}
}
func TestRiskHotspotsContractMetadataAndFilters(t *testing.T) {
	svc := newTestService(t)
	result, err := svc.RiskHotspots(context.Background(), toolscontract.RiskHotspotsRequest{NodeKind: string(basetypes.KindFunction), Limit: 1})
	if err != nil {
		t.Fatalf("RiskHotspots: %v", err)
	}
	if result.ScoreVersion != "v2" || result.Limit != 1 || result.GeneratedAt.IsZero() {
		t.Fatalf("metadata = %+v", result)
	}
	if result.ReachabilityBudget != 5000 || result.ScannedEdges < 0 {
		t.Fatalf("reachability metrics = %d/%d", result.ScannedEdges, result.ReachabilityBudget)
	}
	if len(result.Hotspots) != 1 {
		t.Fatalf("hotspots = %d, want one limited result", len(result.Hotspots))
	}
	if result.Hotspots[0].Node.Kind != basetypes.KindFunction {
		t.Fatalf("node kind = %q, want function", result.Hotspots[0].Node.Kind)
	}
	if len(result.Hotspots[0].FactorDetails) != 5 {
		t.Fatalf("factor details = %+v, want five score contributions", result.Hotspots[0].FactorDetails)
	}
	if !result.Truncated || result.TruncationReason != toolscontract.TruncationReasonLimit {
		t.Fatalf("truncation = %v/%q, want limit truncation", result.Truncated, result.TruncationReason)
	}
	pageTwo, err := svc.RiskHotspots(context.Background(), toolscontract.RiskHotspotsRequest{NodeKind: string(basetypes.KindFunction), Page: 2, PageSize: 1})
	if err != nil {
		t.Fatalf("RiskHotspots page 2: %v", err)
	}
	if pageTwo.Page != 2 || pageTwo.PageSize != 1 || pageTwo.TotalPages < 2 || len(pageTwo.Hotspots) != 1 || pageTwo.Hotspots[0].Node.ID == result.Hotspots[0].Node.ID {
		t.Fatalf("page two = %+v, want a distinct second result", pageTwo)
	}
}
func TestRiskHotspotsRejectsUnsupportedNodeKind(t *testing.T) {
	svc := newTestService(t)
	_, err := svc.RiskHotspots(context.Background(), toolscontract.RiskHotspotsRequest{NodeKind: string(basetypes.KindFile)})
	if !errors.Is(err, toolscontract.ErrInvalidHotspotNodeKind) {
		t.Fatalf("error = %v, want invalid hotspot node kind", err)
	}
}

func TestRiskHotspotsSupportsMultipleNodeKinds(t *testing.T) {
	svc := newTestService(t)
	result, err := svc.RiskHotspots(context.Background(), toolscontract.RiskHotspotsRequest{NodeKind: "function,method"})
	if err != nil {
		t.Fatalf("RiskHotspots: %v", err)
	}
	if len(result.Hotspots) < 2 {
		t.Fatalf("hotspots = %d, want function and method results", len(result.Hotspots))
	}
	for _, hotspot := range result.Hotspots {
		if hotspot.Node.Kind != basetypes.KindFunction && hotspot.Node.Kind != basetypes.KindMethod {
			t.Fatalf("hotspot node kind = %q, want function or method", hotspot.Node.Kind)
		}
	}
}

func TestRiskHotspotsReachabilityUsesUnfilteredScope(t *testing.T) {
	g := graph_memory.New()
	nodes := []*basetypes.Node{
		node("main.go::main", basetypes.KindFunction, "main", "main.go", 1),
		node("handler.go::Handle", basetypes.KindMethod, "Handle", "handler.go", 10),
	}
	edges := []*basetypes.Edge{
		edge("main.go::main", "handler.go::Handle", basetypes.EdgeCalls, 5),
	}
	if err := g.AddBatchContext(context.Background(), nodes, edges); err != nil {
		t.Fatalf("AddBatchContext: %v", err)
	}
	svc, err := NewService(g)
	if err != nil {
		t.Fatalf("NewService: %v", err)
	}
	result, err := svc.RiskHotspots(context.Background(), toolscontract.RiskHotspotsRequest{
		NodeKind:       string(basetypes.KindMethod),
		EntrypointOnly: true,
	})
	if err != nil {
		t.Fatalf("RiskHotspots: %v", err)
	}
	if len(result.Hotspots) != 1 || result.Hotspots[0].Node.ID != "handler.go::Handle" {
		t.Fatalf("hotspots = %+v, want reachable method", result.Hotspots)
	}
}

func TestEntrypointReachabilityReportsExhaustedBudget(t *testing.T) {
	g := graph_memory.New()
	nodes := []*basetypes.Node{
		node("main.go::main", basetypes.KindFunction, "main", "main.go", 1),
		node("a.go::A", basetypes.KindFunction, "A", "a.go", 1),
		node("b.go::B", basetypes.KindFunction, "B", "b.go", 1),
	}
	edges := []*basetypes.Edge{
		edge("main.go::main", "a.go::A", basetypes.EdgeCalls, 1),
		edge("a.go::A", "b.go::B", basetypes.EdgeCalls, 1),
	}
	if err := g.AddBatchContext(context.Background(), nodes, edges); err != nil {
		t.Fatalf("AddBatchContext: %v", err)
	}
	svc, err := NewService(g)
	if err != nil {
		t.Fatalf("NewService: %v", err)
	}
	reachable, truncated, scannedEdges, err := svc.entrypointReachability(context.Background(), nodes, toolscontract.ScopeFilter{}, 1)
	if err != nil {
		t.Fatalf("entrypointReachability: %v", err)
	}
	if !truncated || scannedEdges != 1 || !reachable["a.go::A"] || reachable["b.go::B"] {
		t.Fatalf("reachable = %v, scanned_edges = %d, truncated = %v; want only first hop and truncation", reachable, scannedEdges, truncated)
	}
}

func TestRiskHotspotsUsesRouteContractForClosureHandlers(t *testing.T) {
	store := graph_memory.New()
	route := node("routes.cs::GET /", basetypes.KindContract, "GET /", "routes.cs", 1)
	route.Meta = map[string]any{basetypes.MetaContractType: basetypes.ContractHTTP, basetypes.MetaRole: string(basetypes.ContractRoleProvider)}
	closure := node("routes.cs::lambda", basetypes.KindClosure, "lambda", "routes.cs", 2)
	worker := node("routes.cs::Worker", basetypes.KindFunction, "Worker", "routes.cs", 5)
	if err := store.AddBatchContext(context.Background(), []*basetypes.Node{route, closure, worker}, []*basetypes.Edge{
		edge(closure.ID, route.ID, basetypes.EdgeProvides, 1),
		edge(closure.ID, worker.ID, basetypes.EdgeCalls, 3),
	}); err != nil {
		t.Fatalf("AddBatchContext: %v", err)
	}
	service, err := NewService(store)
	if err != nil {
		t.Fatalf("NewService: %v", err)
	}
	result, err := service.RiskHotspots(context.Background(), toolscontract.RiskHotspotsRequest{PageSize: 100})
	if err != nil {
		t.Fatalf("RiskHotspots: %v", err)
	}
	if len(result.Hotspots) != 1 || result.Hotspots[0].Node.ID != worker.ID {
		t.Fatalf("hotspots = %+v, want only worker %q", result.Hotspots, worker.ID)
	}
	if !result.Hotspots[0].EntrypointReachable {
		t.Fatalf("worker hotspot = %+v, want reachable through route contract and closure", result.Hotspots[0])
	}
}

func TestDependencyImpactScannedNodesAndDepthTruncation(t *testing.T) {
	svc := newTestService(t)
	t.Run("reports scanned nodes on full traversal", func(t *testing.T) {
		result, err := svc.DependencyImpact(context.Background(), toolscontract.DependencyImpactRequest{Target: "std::os/exec::Command", MaxDepth: 5, Limit: 10, ScanBudget: 100})
		if err != nil {
			t.Fatalf("DependencyImpact: %v", err)
		}
		// std::os/exec::Command <- RunCommand <- Handle (2 affected + 1 root = 3 scanned)
		if result.ScannedNodes < 2 {
			t.Fatalf("ScannedNodes = %d, want >= 2", result.ScannedNodes)
		}
		if result.ScannedEdges == 0 {
			t.Fatalf("ScannedEdges = 0, want > 0")
		}
		if len(result.Affected) != 2 {
			t.Fatalf("Affected = %d, want 2", len(result.Affected))
		}
		if result.Truncated {
			t.Fatalf("Truncated = true, want false for full traversal")
		}
	})
	t.Run("reports max_depth truncation", func(t *testing.T) {
		result, err := svc.DependencyImpact(context.Background(), toolscontract.DependencyImpactRequest{Target: "std::os/exec::Command", MaxDepth: 1, Limit: 10, ScanBudget: 100})
		if err != nil {
			t.Fatalf("DependencyImpact: %v", err)
		}
		// depth=1 only reaches RunCommand, but Handle exists beyond
		if len(result.Affected) != 1 {
			t.Fatalf("Affected = %d, want 1 at depth 1", len(result.Affected))
		}
		if !result.Truncated {
			t.Fatalf("Truncated = false, want true for depth-bound evidence")
		}
		if result.TruncationReason != toolscontract.TruncationReasonMaxDepth {
			t.Fatalf("TruncationReason = %q, want %q", result.TruncationReason, toolscontract.TruncationReasonMaxDepth)
		}
	})
	t.Run("reports limit truncation", func(t *testing.T) {
		result, err := svc.DependencyImpact(context.Background(), toolscontract.DependencyImpactRequest{Target: "std::os/exec::Command", MaxDepth: 5, Limit: 1, ScanBudget: 100})
		if err != nil {
			t.Fatalf("DependencyImpact: %v", err)
		}
		if len(result.Affected) != 1 {
			t.Fatalf("Affected = %d, want 1", len(result.Affected))
		}
		if !result.Truncated {
			t.Fatalf("Truncated = false, want true")
		}
		if result.TruncationReason != toolscontract.TruncationReasonLimit {
			t.Fatalf("TruncationReason = %q, want %q", result.TruncationReason, toolscontract.TruncationReasonLimit)
		}
	})
	t.Run("scan_budget truncation reports correctly", func(t *testing.T) {
		// With budget=1, first edge passes (1 > 1 = false), second edge triggers (2 > 1 = true)
		// Target RunCommand has in-edges: Handle->RunCommand (calls) + param:cmd->RunCommand (param_of)
		// Only calls/imports/references are impactKinds, so only 1 impact edge at root.
		// Use full depth to ensure scan_budget fires at deeper level.
		result, err := svc.DependencyImpact(context.Background(), toolscontract.DependencyImpactRequest{Target: "std::os/exec::Command", MaxDepth: 5, Limit: 10, ScanBudget: 1})
		if err != nil {
			t.Fatalf("DependencyImpact: %v", err)
		}
		if !result.Truncated {
			t.Fatalf("Truncated = false, want true")
		}
		if result.TruncationReason != toolscontract.TruncationReasonScanBudget {
			t.Fatalf("TruncationReason = %q, want %q", result.TruncationReason, toolscontract.TruncationReasonScanBudget)
		}
	})
}
func TestEdgeDescriptionCoversAllCoreKinds(t *testing.T) {
	coreKinds := []basetypes.EdgeKind{
		basetypes.EdgeCalls,
		basetypes.EdgeReferences, basetypes.EdgeFrameworkEntry, basetypes.EdgeDefines,
		basetypes.EdgeContains, basetypes.EdgeMemberOf, basetypes.EdgeParamOf,
		basetypes.EdgeArgOf, basetypes.EdgeReturnsTo, basetypes.EdgeValueFlow,
		basetypes.EdgeImplements, basetypes.EdgeExtends,
		basetypes.EdgeInstantiates, basetypes.EdgeProvides, basetypes.EdgeConsumes,
		basetypes.EdgeMatches, basetypes.EdgeAnnotated,
		basetypes.EdgeTests, basetypes.EdgeReads, basetypes.EdgeWrites,
		basetypes.EdgeThrows, basetypes.EdgeReturns, basetypes.EdgeTypedAs,
		basetypes.EdgeCaptures, basetypes.EdgeSpawns, basetypes.EdgeSends,
		basetypes.EdgeRecvs, basetypes.EdgeQueries, basetypes.EdgeReadsCol,
		basetypes.EdgeWritesCol, basetypes.EdgeReadsConfig, basetypes.EdgeWritesConfig,
		basetypes.EdgeReadsEnv, basetypes.EdgeAccessesField,
		basetypes.EdgeTogglesFlag, basetypes.EdgeEmits, basetypes.EdgeListensOn,
		basetypes.EdgeGeneratedBy, basetypes.EdgeDependsOnModule, basetypes.EdgePackageWorkspaceMember,
		basetypes.EdgeRouteToHandler,
		basetypes.EdgeModelsTable, basetypes.EdgeRendersChild, basetypes.EdgeAliases,
		basetypes.EdgeComposes, basetypes.EdgeConfigures, basetypes.EdgeMounts,
		basetypes.EdgeExposes, basetypes.EdgeDependsOn, basetypes.EdgeUsesEnv,
		basetypes.EdgeOwns, basetypes.EdgeAuthored, basetypes.EdgeCoveredBy,
		basetypes.EdgeLicensedAs,
	}
	genericFallback := "graph relationship evidence"
	for _, kind := range coreKinds {
		desc := edgeDescription(kind)
		if desc == genericFallback {
			t.Errorf("edgeDescription(%q) = generic fallback, want specific description", kind)
		}
		if desc == "" {
			t.Errorf("edgeDescription(%q) = empty", kind)
		}
	}
}
