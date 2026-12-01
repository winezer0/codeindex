package contracts

import (
	"context"
	"fmt"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_memory"
	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/codeindex/separser/contractmodel"
	"github.com/winezer0/codeindex/separser/synthesis"
	"github.com/winezer0/parser/basetypes"
	parsergo "github.com/winezer0/parser/languages/golang"
	parserjs "github.com/winezer0/parser/languages/javascript"
	parserpy "github.com/winezer0/parser/languages/python"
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
			basetypes.MetaFramework:    basetypes.FrameworkGin,
			basetypes.MetaRouterSymbol: "users", basetypes.MetaRouterScopeID: "setup",
		},
	})
	_, contextErr := resolveRouterContexts(context.Background(), graph, registry, Options{})
	require.NoError(t, contextErr)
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
	_, contextErr := resolveRouterContexts(context.Background(), graph, registry, Options{})
	require.NoError(t, contextErr)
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
		graph_testutil.MaterializeParserNodes(result.Nodes)
		require.NoError(t, graph.AddBatchContext(ctx, result.Nodes, result.Edges))
		contracts := synthesis.ExtractFile(ctx, synthesis.Input{
			FilePath: filePath, Source: []byte(source), Language: basetypes.LanguageGo,
			Nodes: result.Nodes, Edges: result.Edges,
		}, nil)
		for _, contract := range contracts {
			registry.Add(contract)
		}
	}
	_, contextErr := resolveRouterContexts(ctx, graph, registry, Options{})
	require.NoError(t, contextErr)
	for _, contract := range registry.All() {
		if contract.Role == contractmodel.RoleProvider && contract.Meta[basetypes.MetaPath] == "/admin/users" {
			return
		}
	}
	t.Fatalf("missing propagated contract: %#v", registry.All())
}

// TestParserToCodeindexPropagatesFastifyAutoload verifies JS plugin prefix propagation.
func TestParserToCodeindexPropagatesFastifyAutoload(t *testing.T) {
	ctx := context.Background()
	files := map[string]string{
		"routes.js": `module.exports = async function routes(fastify) {
  fastify.get('/users', listUsers);
}`,
		"main.js": `import fastify from 'fastify';
const app = fastify();
const routes = require('./routes');
app.register(routes, { prefix: '/api' });`,
	}
	graph := graph_memory.New()
	registry := contractmodel.NewRegistry()
	for filePath, source := range files {
		result, err := parserjs.NewJavaScriptExtractor().Extract(filePath, []byte(source), nil)
		require.NoError(t, err)
		graph_testutil.MaterializeParserNodes(result.Nodes)
		require.NoError(t, graph.AddBatchContext(ctx, result.Nodes, result.Edges))
		contracts := synthesis.ExtractFile(ctx, synthesis.Input{
			FilePath: filePath, Source: []byte(source), Language: basetypes.LanguageJavaScript,
			Nodes: result.Nodes, Edges: result.Edges,
		}, nil)
		for _, contract := range contracts {
			registry.Add(contract)
		}
	}
	_, contextErr := resolveRouterContexts(ctx, graph, registry, Options{})
	require.NoError(t, contextErr)
	for _, contract := range registry.All() {
		if contract.Role == contractmodel.RoleProvider && contract.Meta[basetypes.MetaPath] == "/api/users" {
			return
		}
	}
	t.Fatalf("missing propagated Fastify contract: %#v", registry.All())
}

// TestParserToCodeindexPropagatesExpressMount verifies JS router mount propagation.
func TestParserToCodeindexPropagatesExpressMount(t *testing.T) {
	ctx := context.Background()
	files := map[string]string{
		"routes.js": `const express = require('express');
const router = express.Router();
router.get('/users', listUsers);
module.exports = router;`,
		"main.js": `const express = require('express');
const app = express();
const routes = require('./routes');
app.use('/api', routes);`,
	}
	graph := graph_memory.New()
	registry := contractmodel.NewRegistry()
	for filePath, source := range files {
		result, err := parserjs.NewJavaScriptExtractor().Extract(filePath, []byte(source), nil)
		require.NoError(t, err)
		graph_testutil.MaterializeParserNodes(result.Nodes)
		require.NoError(t, graph.AddBatchContext(ctx, result.Nodes, result.Edges))
		contracts := synthesis.ExtractFile(ctx, synthesis.Input{
			FilePath: filePath, Source: []byte(source), Language: basetypes.LanguageJavaScript,
			Nodes: result.Nodes, Edges: result.Edges,
		}, nil)
		for _, contract := range contracts {
			registry.Add(contract)
		}
	}
	_, contextErr := resolveRouterContexts(ctx, graph, registry, Options{})
	require.NoError(t, contextErr)
	for _, contract := range registry.All() {
		if contract.Role == contractmodel.RoleProvider && contract.Meta[basetypes.MetaPath] == "/api/users" {
			return
		}
	}
	t.Fatalf("missing propagated Express contract: %#v", registry.All())
}

// TestParserToCodeindexPropagatesFastAPIRouter verifies Python router mount propagation.
func TestParserToCodeindexPropagatesFastAPIRouter(t *testing.T) {
	ctx := context.Background()
	files := map[string]string{
		"routes.py": `from fastapi import APIRouter
router = APIRouter()
@router.get('/users')
def list_users():
    return []
`,
		"main.py": `from fastapi import FastAPI
from routes import router
app = FastAPI()
app.include_router(router, prefix='/api')
`,
	}
	graph := graph_memory.New()
	registry := contractmodel.NewRegistry()
	for filePath, source := range files {
		result, err := parserpy.NewPythonExtractor().Extract(filePath, []byte(source), nil)
		require.NoError(t, err)
		graph_testutil.MaterializeParserNodes(result.Nodes)
		require.NoError(t, graph.AddBatchContext(ctx, result.Nodes, result.Edges))
		contracts := synthesis.ExtractFile(ctx, synthesis.Input{
			FilePath: filePath, Source: []byte(source), Language: basetypes.LanguagePython,
			Nodes: result.Nodes, Edges: result.Edges,
		}, nil)
		for _, contract := range contracts {
			registry.Add(contract)
		}
	}
	_, contextErr := resolveRouterContexts(ctx, graph, registry, Options{})
	require.NoError(t, contextErr)
	for _, contract := range registry.All() {
		if contract.Role == contractmodel.RoleProvider && contract.Meta[basetypes.MetaPath] == "/api/users" {
			return
		}
	}
	t.Fatalf("missing propagated FastAPI contract: %#v", registry.All())
}

// TestParserToCodeindexPropagatesFlaskBlueprint verifies Python blueprint mount propagation.
func TestParserToCodeindexPropagatesFlaskBlueprint(t *testing.T) {
	ctx := context.Background()
	files := map[string]string{
		"routes.py": `from flask import Blueprint
bp = Blueprint('api', __name__)
@bp.route('/users')
def list_users():
    return 'ok'
`,
		"main.py": `from flask import Flask
from routes import bp
app = Flask(__name__)
app.register_blueprint(bp, url_prefix='/api')
`,
	}
	graph := graph_memory.New()
	registry := contractmodel.NewRegistry()
	for filePath, source := range files {
		result, err := parserpy.NewPythonExtractor().Extract(filePath, []byte(source), nil)
		require.NoError(t, err)
		graph_testutil.MaterializeParserNodes(result.Nodes)
		require.NoError(t, graph.AddBatchContext(ctx, result.Nodes, result.Edges))
		contracts := synthesis.ExtractFile(ctx, synthesis.Input{
			FilePath: filePath, Source: []byte(source), Language: basetypes.LanguagePython,
			Nodes: result.Nodes, Edges: result.Edges,
		}, nil)
		for _, contract := range contracts {
			registry.Add(contract)
		}
	}
	_, contextErr := resolveRouterContexts(ctx, graph, registry, Options{})
	require.NoError(t, contextErr)
	for _, contract := range registry.All() {
		if contract.Role == contractmodel.RoleProvider && contract.Meta[basetypes.MetaPath] == "/api/users" {
			return
		}
	}
	t.Fatalf("missing propagated Flask contract: %#v", registry.All())
}

// routerFactNode builds a compact group fact fixture.
func routerFactNode(child, parent, prefix string) *basetypes.Node {
	fact := basetypes.RouterFact{
		Framework: basetypes.FrameworkGin, RouterSymbol: child, ParentRouter: parent,
		ScopeID: "setup", Operation: basetypes.RouterOperationGroup, NormalizedPath: prefix,
	}
	return &basetypes.Node{ID: child + "-fact", Kind: basetypes.KindEvent, FilePath: "routes.go", Meta: fact.Meta()}
}
