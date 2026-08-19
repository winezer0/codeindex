package contracts

import (
	"context"
	"fmt"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/separser/contractmodel"
	"github.com/winezer0/codeindex/separser/synthesis"
	"github.com/winezer0/parser/basetypes"
	parsergo "github.com/winezer0/parser/languages/golang"
)

// TestResolveRouterContextsJoinsScopedGroups verifies nested scoped prefixes.
func TestResolveRouterContextsJoinsScopedGroups(t *testing.T) {
	graph := graph_memory.New()
	nodes := []*basetypes.Node{
		routerFactNode("api", "root", "/api"),
		routerFactNode("users", "api", "/users"),
	}
	require.NoError(t, graph.AddBatchContext(context.Background(), nodes, nil))
	registry := contractmodel.NewRegistry()
	registry.Add(contractmodel.Contract{
		ID: "http::GET::/{p1}", Type: contractmodel.ContractHTTP, Role: contractmodel.RoleProvider,
		FilePath: "routes.go", Meta: map[string]any{
			basetypes.MetaPath: "/{p1}", basetypes.MetaMethod: "GET",
			basetypes.MetaRouterSymbol: "users", basetypes.MetaRouterScopeID: "setup",
		},
	})
	require.NoError(t, resolveRouterContexts(context.Background(), graph, registry, ""))
	contracts := registry.All()
	require.Len(t, contracts, 1)
	require.Equal(t, "/api/users/{p1}", contracts[0].Meta[basetypes.MetaPath])
}

// TestResolveRouterContextsReportsCycle verifies bounded cycle diagnostics.
func TestResolveRouterContextsReportsCycle(t *testing.T) {
	relations := map[routerContextKey][]routerRelation{
		{file: "routes.go", scope: "setup", symbol: "a"}: {{parent: routerContextKey{file: "routes.go", scope: "setup", symbol: "b"}, prefix: "/a"}},
		{file: "routes.go", scope: "setup", symbol: "b"}: {{parent: routerContextKey{file: "routes.go", scope: "setup", symbol: "a"}, prefix: "/b"}},
	}
	_, diagnostics := resolveRouterPrefix(routerContextKey{file: "routes.go", scope: "setup", symbol: "a"}, relations)
	require.Equal(t, []string{basetypes.RouterDiagnosticContextCycle}, diagnostics)
}

// TestResolveRouterContextsReportsTruncation verifies the traversal depth bound.
func TestResolveRouterContextsReportsTruncation(t *testing.T) {
	relations := map[routerContextKey][]routerRelation{}
	for index := 0; index <= maxRouterContextDepth; index++ {
		child := routerContextKey{file: "routes.go", scope: "setup", symbol: fmt.Sprintf("r%d", index)}
		parent := routerContextKey{file: "routes.go", scope: "setup", symbol: fmt.Sprintf("r%d", index+1)}
		relations[child] = []routerRelation{{parent: parent, prefix: fmt.Sprintf("/%d", index)}}
	}
	_, diagnostics := resolveRouterPrefix(routerContextKey{file: "routes.go", scope: "setup", symbol: "r0"}, relations)
	require.Equal(t, []string{basetypes.RouterDiagnosticContextTruncated}, diagnostics)
}

// TestResolveRouterContextsReportsAmbiguousRouter verifies non-guessing diagnostics.
func TestResolveRouterContextsReportsAmbiguousRouter(t *testing.T) {
	start := routerContextKey{file: "routes.go", scope: "setup", symbol: "api"}
	relations := map[routerContextKey][]routerRelation{start: {
		{parent: routerContextKey{symbol: "one"}, prefix: "/one"},
		{parent: routerContextKey{symbol: "two"}, prefix: "/two"},
	}}
	_, diagnostics := resolveRouterPrefix(start, relations)
	require.Equal(t, []string{basetypes.RouterDiagnosticUnresolvedRouter}, diagnostics)
}

// TestResolveRouterContextsRejectsDynamicPrefix verifies expressions are not joined as paths.
func TestResolveRouterContextsRejectsDynamicPrefix(t *testing.T) {
	start := routerContextKey{file: "routes.go", scope: "setup", symbol: "api"}
	relations := map[routerContextKey][]routerRelation{start: {{
		parent: routerContextKey{symbol: "root"}, prefix: "prefix()", state: basetypes.RouterResolutionDynamic,
	}}}
	prefix, diagnostics := resolveRouterPrefix(start, relations)
	require.Empty(t, prefix)
	require.Equal(t, []string{basetypes.RouterDiagnosticDynamicPath}, diagnostics)
}

// TestResolveRouterContextsPropagatesCrossFileMount verifies exported router mounts.
func TestResolveRouterContextsPropagatesCrossFileMount(t *testing.T) {
	graph := graph_memory.New()
	export := basetypes.RouterFact{RouterSymbol: "Router", ParentRouter: "router", ScopeID: "admin.Router", Operation: basetypes.RouterOperationExport}
	mount := basetypes.RouterFact{RouterSymbol: "admin.Router", ParentRouter: "app", ScopeID: "setup", Operation: basetypes.RouterOperationMount, NormalizedPath: "/admin"}
	nodes := []*basetypes.Node{
		{ID: "export", Kind: basetypes.KindEvent, FilePath: "admin/routes.go", Meta: export.Meta()},
		{ID: "mount", Kind: basetypes.KindEvent, FilePath: "main.go", Meta: mount.Meta()},
	}
	require.NoError(t, graph.AddBatchContext(context.Background(), nodes, nil))
	registry := contractmodel.NewRegistry()
	registry.Add(contractmodel.Contract{ID: "http::GET::/users", Type: contractmodel.ContractHTTP, Role: contractmodel.RoleProvider, FilePath: "admin/routes.go", Meta: map[string]any{
		basetypes.MetaPath: "/users", basetypes.MetaMethod: "GET", basetypes.MetaRouterSymbol: "router", basetypes.MetaRouterScopeID: "admin.Router",
	}})
	require.NoError(t, resolveRouterContexts(context.Background(), graph, registry, ""))
	require.Equal(t, "/admin/users", registry.All()[0].Meta[basetypes.MetaPath])
}

// TestParserToCodeindexPropagatesChiMount verifies the real cross-package event pipeline.
func TestParserToCodeindexPropagatesChiMount(t *testing.T) {
	ctx := context.Background()
	files := map[string]string{
		"admin/routes.go": `package admin
import "github.com/go-chi/chi/v5"
func handler() {}
func Router() chi.Router { router := chi.NewRouter(); router.Get("/users", handler); return router }`,
		"main.go": `package main
import (
  "github.com/go-chi/chi/v5"
  "example.com/app/admin"
)
func setup(root chi.Router) { root.Mount("/admin", admin.Router()) }`,
	}
	graph := graph_memory.New()
	registry := contractmodel.NewRegistry()
	for filePath, source := range files {
		result, err := parsergo.NewGoExtractor().Extract(filePath, []byte(source), nil)
		require.NoError(t, err)
		require.NoError(t, graph.AddBatchContext(ctx, result.Nodes, result.Edges))
		contracts := synthesis.ExtractFile(ctx, synthesis.Input{
			FilePath: filePath, Source: []byte(source), Language: basetypes.LanguageGo,
			Nodes: result.Nodes, Edges: result.Edges,
		}, nil)
		for _, contract := range contracts {
			registry.Add(contract)
		}
	}
	require.NoError(t, resolveRouterContexts(ctx, graph, registry, ""))
	for _, contract := range registry.All() {
		if contract.Role == contractmodel.RoleProvider && contract.Meta[basetypes.MetaPath] == "/admin/users" {
			return
		}
	}
	t.Fatalf("missing propagated contract: %#v", registry.All())
}

// routerFactNode builds a compact group fact fixture.
func routerFactNode(child, parent, prefix string) *basetypes.Node {
	fact := basetypes.RouterFact{
		Framework: basetypes.FrameworkGin, RouterSymbol: child, ParentRouter: parent,
		ScopeID: "setup", Operation: basetypes.RouterOperationGroup, NormalizedPath: prefix,
	}
	return &basetypes.Node{ID: child + "-fact", Kind: basetypes.KindEvent, FilePath: "routes.go", Meta: fact.Meta()}
}
