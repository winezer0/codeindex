package indexer

import (
	"context"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_sqlite"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/graph/graphquery"
	querycompose "github.com/winezer0/codeindex/graph/graphquery/compose"
	querypolicy "github.com/winezer0/codeindex/graph/graphquery/policy"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/tsmgr"
)

type apiCommandExecFixture struct {
	name        string
	path        string
	source      string
	handlerName string
	targetNames []string
	language    string
}
type frameworkRouteCommandFixture struct {
	name           string
	path           string
	source         string
	language       string
	handlerName    string
	routePath      string
	routeFramework string
	targetNames    []string
}

// TestAPIHandlerCommandExecCallPersistsAcrossGraphBackends verifies the full
// parser -> resolver -> graph-store path for command execution calls. The
// Provides edge models the API route-to-handler fact consumed by graph queries.
func TestAPIHandlerCommandExecCallPersistsAcrossGraphBackends(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping command-execution integration fixture in short mode")
	}
	fixtures := []apiCommandExecFixture{
		{
			name: "c", path: "handler.c", handlerName: "api_handler", language: basetypes.LanguageC,
			source: `#include <stdlib.h>
void api_handler(const char *cmd) { system(cmd); }
`, targetNames: []string{"system"},
		},
		{
			name: "cpp", path: "handler.cpp", handlerName: "api_handler", language: basetypes.LanguageCpp,
			source: `#include <cstdlib>
void api_handler(const char *cmd) { system(cmd); }
`, targetNames: []string{"system"},
		},
		{
			name: "csharp", path: "Handler.cs", handlerName: "Handle", language: basetypes.LanguageCSharp,
			source: `using System.Diagnostics;
class ApiController { public void Handle(string cmd) { Process.Start("cmd.exe", "/c " + cmd); } }
`, targetNames: []string{"Process.Start", "Start"},
		},
		{
			name: "php", path: "handler.php", handlerName: "api_handler", language: basetypes.LanguagePHP,
			source: `<?php
function api_handler($cmd) { system($cmd); }
`, targetNames: []string{"system"},
		},
		{
			name: "rust", path: "handler.rs", handlerName: "api_handler", language: basetypes.LanguageRust,
			source: `use std::process::Command;
fn api_handler(cmd: &str) { Command::new("sh").arg("-c").arg(cmd).spawn(); }
`, targetNames: []string{"Command::new", "new", "spawn"},
		},
	}
	backends := []struct {
		name  string
		store func(t *testing.T) graph_store.Store
	}{
		{name: "memory", store: func(*testing.T) graph_store.Store { return graph_memory.New() }},
		{name: "sqlite", store: func(t *testing.T) graph_store.Store {
			store, err := graph_sqlite.Open(":memory:")
			require.NoError(t, err)
			t.Cleanup(func() { require.NoError(t, store.Close()) })
			return store
		}},
	}
	for _, fixture := range fixtures {
		fixture := fixture
		for _, backend := range backends {
			backend := backend
			t.Run(fixture.name+"/"+backend.name, func(t *testing.T) {
				ctx := context.Background()
				store := backend.store(t)
				root := t.TempDir()
				writeFileT(t, root, fixture.path, fixture.source)
				cfg := DefaultConfig()
				cfg.SemanticEnrichmentEnabled = false
				registry := tsmgr.NewRegistry()
				registry.RegisterAll()
				idx, err := New(store, registry, cfg, nil)
				require.NoError(t, err)
				defer idx.Close()
				idx.Phase0PreScan(root)
				require.NotNil(t, idx.prectx)
				_, err = idx.indexPrecontext(ctx, idx.prectx, true)
				require.NoError(t, err)
				handler := findFunctionByName(t, store, fixture.handlerName)
				require.NotNil(t, handler)
				calls, err := store.GetOutEdgesContext(ctx, handler.ID)
				require.NoError(t, err)
				target := findCommandTarget(calls, fixture.language, fixture.targetNames)
				require.NotNil(t, target, "handler calls did not contain a command execution target: %#v", calls)
				routeID := "api-route-" + fixture.name
				route := &basetypes.Node{
					ID: routeID, Kind: basetypes.KindContract, Name: "POST /command/" + fixture.name,
					WorkspaceID: handler.WorkspaceID, ProjectID: handler.ProjectID,
					RepoPrefix: handler.RepoPrefix, ScopeID: handler.ScopeID,
					Meta: map[string]any{basetypes.MetaContractType: basetypes.ContractHTTP},
				}
				route.InitNodeID()
				routeID = route.ID
				require.NoError(t, store.AddNodeContext(ctx, route))
				require.NoError(t, store.AddEdgeContext(ctx, &basetypes.Edge{From: handler.ID, To: routeID, Kind: basetypes.EdgeProvides, SourceFile: fixture.path, Line: 1}))
				persistedCalls, err := store.GetOutEdgesContext(ctx, handler.ID)
				require.NoError(t, err)
				require.NotNil(t, findCommandTarget(persistedCalls, fixture.language, fixture.targetNames))
				persistedRoute, err := store.GetInEdgesContext(ctx, routeID)
				require.NoError(t, err)
				require.Len(t, persistedRoute, 1)
				require.Equal(t, handler.ID, persistedRoute[0].From)
				engine, err := querycompose.NewEngine(ctx, store)
				require.NoError(t, err)
				pathResult, err := engine.Traverse.QueryContext(ctx, graphquery.QueryRequest{
					Starts: []string{routeID}, Targets: []string{target.ID}, Direction: querypolicy.DirectionForward,
					Policy: querypolicy.Policy{Budget: querypolicy.Budget{MaxDepth: 3}, AllowedKinds: []basetypes.EdgeKind{basetypes.EdgeRouteToHandler, basetypes.EdgeCalls},
						IncludeRouteHandlers: true,
					},
				})
				require.NoError(t, err)
				require.Len(t, pathResult.Paths, 1)
				require.Equal(t, []string{routeID, handler.ID, target.ID}, pathResult.Paths[0].Nodes)
			})
		}
	}
}
func TestCommandExecutionCallSurvivesLowValueFiltering(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping command-execution integration fixture in short mode")
	}
	store := graph_memory.New()
	root := t.TempDir()
	writeFileT(t, root, "handler.c", `#include <stdio.h>
#include <stdlib.h>
void api_handler(const char *cmd) { printf("noise"); system(cmd); }
`)
	cfg := DefaultConfig()
	cfg.SemanticEnrichmentEnabled = false
	registry := tsmgr.NewRegistry()
	registry.RegisterAll()
	idx, err := New(store, registry, cfg, nil)
	require.NoError(t, err)
	defer idx.Close()
	idx.Phase0PreScan(root)
	require.NotNil(t, idx.prectx)
	_, err = idx.indexPrecontext(context.Background(), idx.prectx, true)
	require.NoError(t, err)
	handler := findFunctionByName(t, store, "api_handler")
	require.NotNil(t, handler)
	edges, err := store.GetOutEdgesContext(context.Background(), handler.ID)
	require.NoError(t, err)
	command := findCommandTarget(edges, basetypes.LanguageC, []string{"system"})
	require.NotNil(t, command, "command execution edge was removed by low-value filtering")
	for _, edge := range edges {
		if edge == nil || edge.Kind != basetypes.EdgeCalls {
			continue
		}
		target := basetypes.ToNodeFromID(edge.To)
		if target.Name == "printf" || target.Method == "printf" {
			t.Fatal("console output edge survived low-value filtering")
		}
	}
}
func frameworkRouteCommandFixtures() []frameworkRouteCommandFixture {
	return []frameworkRouteCommandFixture{
		{
			name: "go-gin", path: "handler.go", language: basetypes.LanguageGo,
			handlerName: "handler", routePath: "/exec", routeFramework: basetypes.FrameworkGin,
			source: `package api
import (
    "github.com/gin-gonic/gin"
    "os/exec"
)
func register() { r := gin.Default(); r.POST("/exec", handler) }
func handler(*gin.Context) { exec.Command("sh", "-c", "cmd").Run() }
`, targetNames: []string{"Command", "Run"},
		},
		{
			name: "java-spring", path: "ApiController.java", language: basetypes.LanguageJava,
			handlerName: "handler", routePath: "/exec", routeFramework: basetypes.FrameworkSpring,
			source: `import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.RestController;
@RestController
public class ApiController {
    @GetMapping("/exec")
    public String handler(String cmd) throws Exception { return Runtime.getRuntime().exec(cmd).toString(); }
}
`, targetNames: []string{"exec"},
		},
		{
			name: "kotlin-ktor", path: "Application.kt", language: basetypes.LanguageKotlin,
			handlerName: "handler", routePath: "/exec", routeFramework: basetypes.FrameworkKtor,
			source: `import io.ktor.routing.*
fun Application.module() { get("/exec", ::handler) }
fun handler(cmd: String): String { return Runtime.getRuntime().exec(cmd).toString() }
`, targetNames: []string{"exec"},
		},
		{
			name: "javascript-hono", path: "app.js", language: basetypes.LanguageJavaScript,
			handlerName: "handler", routePath: "/exec", routeFramework: basetypes.FrameworkHono,
			source: `const { Hono } = require('hono');
const { execSync } = require('child_process');
const app = new Hono();
function handler(req, res) { execSync(req.query.cmd); res.send('ok'); }
app.get('/exec', handler);
`, targetNames: []string{"execSync"},
		},
		{
			name: "typescript-express", path: "app.ts", language: basetypes.LanguageTypeScript,
			handlerName: "handler", routePath: "/exec", routeFramework: basetypes.FrameworkExpress,
			source: `import express from 'express';
import { execSync } from 'child_process';
const app = express();
function handler(req: any, res: any) { execSync(req.query.cmd); res.send('ok'); }
app.get('/exec', handler);
`, targetNames: []string{"execSync"},
		},
		{
			name: "python-flask", path: "app.py", language: basetypes.LanguagePython,
			handlerName: "handler", routePath: "/exec", routeFramework: basetypes.FrameworkFlask,
			source: `from flask import Flask, request
import os
app = Flask(__name__)
@app.route('/exec', methods=['POST'])
def handler():
    os.system(request.args.get('cmd', ''))
    return 'ok'
	`, targetNames: []string{"system"},
		},
	}
}

// TestFrameworkRouteHandlerCommandExecGo verifies the smallest route fixture for Go.
func TestFrameworkRouteHandlerCommandExecGo(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping framework route integration fixture in short mode")
	}
	runFrameworkRouteCommandFixtureByName(t, "go-gin")
}

// TestFrameworkRouteHandlerCommandExecJava verifies the smallest route fixture for Java.
func TestFrameworkRouteHandlerCommandExecJava(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping framework route integration fixture in short mode")
	}
	runFrameworkRouteCommandFixtureByName(t, "java-spring")
}

// TestFrameworkRouteHandlerCommandExecKotlin verifies the smallest route fixture for Kotlin.
func TestFrameworkRouteHandlerCommandExecKotlin(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping framework route integration fixture in short mode")
	}
	runFrameworkRouteCommandFixtureByName(t, "kotlin-ktor")
}

// TestFrameworkRouteHandlerCommandExecJavaScript verifies the smallest route fixture for JavaScript.
func TestFrameworkRouteHandlerCommandExecJavaScript(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping framework route integration fixture in short mode")
	}
	runFrameworkRouteCommandFixtureByName(t, "javascript-hono")
}

// TestFrameworkRouteHandlerCommandExecTypeScript verifies the smallest route fixture for TypeScript.
func TestFrameworkRouteHandlerCommandExecTypeScript(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping framework route integration fixture in short mode")
	}
	runFrameworkRouteCommandFixtureByName(t, "typescript-express")
}

// TestFrameworkRouteHandlerCommandExecPython verifies the smallest route fixture for Python.
func TestFrameworkRouteHandlerCommandExecPython(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping framework route integration fixture in short mode")
	}
	runFrameworkRouteCommandFixtureByName(t, "python-flask")
}
func runFrameworkRouteCommandFixtureByName(t *testing.T, name string) {
	t.Helper()
	for _, fixture := range frameworkRouteCommandFixtures() {
		if fixture.name == name {
			runFrameworkRouteCommandFixture(t, fixture, graph_memory.New())
			return
		}
	}
	t.Fatalf("route command fixture %q is missing", name)
}

// TestFrameworkRouteHandlerCommandExecPersistsAcrossGraphBackends verifies persistence using one representative fixture.
func TestFrameworkRouteHandlerCommandExecPersistsAcrossGraphBackends(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping framework route integration fixture in short mode")
	}
	fixture := frameworkRouteCommandFixtures()[0]
	backends := []struct {
		name  string
		store func(t *testing.T) graph_store.Store
	}{
		{name: "memory", store: func(*testing.T) graph_store.Store { return graph_memory.New() }},
		{name: "sqlite", store: func(t *testing.T) graph_store.Store {
			store, err := graph_sqlite.Open(":memory:")
			require.NoError(t, err)
			t.Cleanup(func() { require.NoError(t, store.Close()) })
			return store
		}},
	}
	for _, backend := range backends {
		backend := backend
		t.Run(backend.name, func(t *testing.T) {
			runFrameworkRouteCommandFixture(t, fixture, backend.store(t))
		})
	}
}
func runFrameworkRouteCommandFixture(t *testing.T, fixture frameworkRouteCommandFixture, store graph_store.Store) {
	t.Helper()
	ctx := context.Background()
	root := t.TempDir()
	writeFileT(t, root, fixture.path, fixture.source)
	registry := tsmgr.NewRegistry()
	registry.RegisterAll()
	cfg := DefaultConfig()
	cfg.SemanticEnrichmentEnabled = false
	idx, err := New(store, registry, cfg, nil)
	require.NoError(t, err)
	t.Cleanup(func() { _ = idx.Close() })
	idx.Phase0PreScan(root)
	require.NotNil(t, idx.prectx)
	_, err = idx.indexPrecontext(ctx, idx.prectx, true)
	require.NoError(t, err)
	handler := findFunctionByName(t, store, fixture.handlerName)
	require.NotNil(t, handler)
	route := findProvidedRouteByMeta(t, store, handler.ID, fixture.routePath, fixture.routeFramework)
	require.NotNil(t, route)
	edges, err := store.GetOutEdgesContext(ctx, handler.ID)
	require.NoError(t, err)
	target := findCommandTarget(edges, fixture.language, fixture.targetNames)
	require.NotNil(t, target, "handler calls did not contain a command execution target: %#v", edges)
	engine, err := querycompose.NewEngine(ctx, store)
	require.NoError(t, err)
	flow, err := engine.Traverse.QueryContext(ctx, graphquery.QueryRequest{
		Starts: []string{route.ID}, Targets: []string{target.ID}, Direction: querypolicy.DirectionForward,
		Policy: querypolicy.Policy{Budget: querypolicy.Budget{MaxDepth: 3}, AllowedKinds: []basetypes.EdgeKind{basetypes.EdgeRouteToHandler, basetypes.EdgeCalls},
			IncludeRouteHandlers: true,
		},
	})
	require.NoError(t, err)
	require.Len(t, flow.Paths, 1)
	require.Equal(t, []string{route.ID, handler.ID, target.ID}, flow.Paths[0].Nodes)
}

// findProvidedRouteByMeta finds a route event provided by a concrete handler.
func findProvidedRouteByMeta(t *testing.T, store graph_store.ContextReader, handlerID, path, framework string) *basetypes.Node {
	t.Helper()
	edges, err := store.GetOutEdgesContext(context.Background(), handlerID)
	require.NoError(t, err)
	for _, edge := range edges {
		if edge == nil || edge.Kind != basetypes.EdgeProvides {
			continue
		}
		route, err := store.GetNodeContext(context.Background(), edge.To)
		require.NoError(t, err)
		if route == nil || route.Kind != basetypes.KindEvent {
			continue
		}
		if route.Meta[basetypes.MetaPath] == path && route.Meta[basetypes.MetaFramework] == framework {
			return route
		}
	}
	return nil
}
func findFunctionByName(t *testing.T, store graph_store.ContextReader, name string) *basetypes.Node {
	t.Helper()
	nodes, err := store.FindNodesByNameContext(context.Background(), name)
	require.NoError(t, err)
	for _, node := range nodes {
		if node != nil && (node.Kind == basetypes.KindFunction || node.Kind == basetypes.KindMethod) {
			return node
		}
	}
	return nil
}
func findCommandTarget(edges []*basetypes.Edge, language string, names []string) *basetypes.ToNode {
	for _, edge := range edges {
		if edge == nil || edge.Kind != basetypes.EdgeCalls {
			continue
		}
		target := basetypes.ToNodeFromID(edge.To)
		if target.Language != language {
			continue
		}
		candidate := target.Name
		if target.Method != "" {
			candidate = target.Method
		}
		for _, name := range names {
			if candidate == name || target.Name == name || strings.HasSuffix(target.Name, "::"+name) {
				copy := target
				return &copy
			}
		}
	}
	return nil
}
