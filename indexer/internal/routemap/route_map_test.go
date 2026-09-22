package routemap

import (
	"testing"

	externalroutemap "github.com/emm5317/routemap"
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/parser/basetypes"
)

func TestRouteMapFactBuildsScopedRouteAndContract(t *testing.T) {
	root := t.TempDir()
	handler := &basetypes.Node{ID: "handler", Kind: basetypes.KindFunction, Name: "getUser",
		FilePath: "routes.go", StartLine: 2, EndLine: 4, ProjectID: "."}
	owner := &basetypes.Node{ID: "owner", Kind: basetypes.KindFunction, Name: "register",
		FilePath: "routes.go", StartLine: 1, EndLine: 8, ProjectID: "."}
	snapshot := newRouteMapSnapshot([]*basetypes.Node{handler, owner})
	scopeID, err := scope.BuildScopeID("workspace", "repo", ".")
	if err != nil {
		t.Fatal(err)
	}
	nodes, edges, ok := routeMapFact(Options{
		RepositoryRoot: root, RepoPrefix: "repo", WorkspaceID: "workspace",
		ProjectIDForRelPath: func(string, string) string { return "." },
		ScopeIDForProject:   func(string) (string, error) { return scopeID, nil },
	}, root, snapshot, externalroutemap.Route{
		Method: "GET", Path: "/users/:id", Handler: "getUser", Framework: "gin", File: "routes.go", Line: 3,
		Middleware: []externalroutemap.MiddlewareRef{{Name: "Auth"}}, Confidence: externalroutemap.ConfidenceExact,
	})
	if !ok {
		t.Fatal("route map fact was rejected")
	}
	if len(nodes) != 2 || len(edges) != 3 {
		t.Fatalf("nodes/edges = %d/%d, want 2/3", len(nodes), len(edges))
	}
	route := nodes[0]
	if route.Meta[basetypes.MetaPath] != "/users/{p1}" || route.Meta[basetypes.MetaHTTPMethod] != "GET" {
		t.Fatalf("route metadata = %#v", route.Meta)
	}
	if route.Meta[basetypes.MetaRouteMiddlewares].([]string)[0] != "Auth" {
		t.Fatalf("middleware metadata = %#v", route.Meta[basetypes.MetaRouteMiddlewares])
	}
	if route.ScopeID == "" || route.ProjectID != "." {
		t.Fatalf("route scope = %q/%q", route.ScopeID, route.ProjectID)
	}
	var routeBindings int
	for _, edge := range edges {
		if edge.From != handler.ID || edge.Kind != basetypes.EdgeProvides {
			continue
		}
		if edge.Origin != basetypes.OriginASTInferred {
			t.Fatalf("handler edge origin = %q", edge.Origin)
		}
		binding, exists := basetypes.FrameworkBindingFromMeta(edge.Meta)
		if !exists || !binding.Valid() || binding.RegistrationID == "" || binding.DispatchID == "" {
			t.Fatalf("route binding = %+v", binding)
		}
		routeBindings++
	}
	if routeBindings != 2 {
		t.Fatalf("route bindings = %d, want event and contract bindings", routeBindings)
	}
}

func TestMergeRouteMapMetaPreservesParserFacts(t *testing.T) {
	merged := mergeRouteMapMeta(
		map[string]any{basetypes.MetaRouteHandlers: []string{"parserHandler"}, "parser_fact": true},
		map[string]any{basetypes.MetaRouteMiddlewares: []string{"Auth"}, basetypes.MetaRouterFrameworkProof: "routemap"},
	)
	if merged["parser_fact"] != true || merged[basetypes.MetaRouterFrameworkProof] != "routemap" {
		t.Fatalf("merged metadata = %#v", merged)
	}
}

func TestRouteMapShouldRunModes(t *testing.T) {
	tests := []struct {
		name      string
		eventKind string
		operation string
		state     string
		wantAuto  bool
	}{
		{name: "route event candidate", eventKind: basetypes.EventKindRoute, operation: basetypes.RouterOperationRoute, state: basetypes.RouterResolutionCandidate, wantAuto: true},
		{name: "router fact dynamic route", eventKind: basetypes.EventKindRouterFact, operation: basetypes.RouterOperationRoute, state: basetypes.RouterResolutionDynamic, wantAuto: true},
		{name: "router fact group candidate", eventKind: basetypes.EventKindRouterFact, operation: basetypes.RouterOperationGroup, state: basetypes.RouterResolutionCandidate},
		{name: "route event without route operation", eventKind: basetypes.EventKindRoute, state: basetypes.RouterResolutionCandidate},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			snapshot := newRouteMapSnapshot([]*basetypes.Node{{Language: basetypes.LanguageGo, Kind: basetypes.KindEvent,
				Meta: map[string]any{basetypes.MetaEventKind: test.eventKind, basetypes.MetaRouterOperation: test.operation, basetypes.MetaRouterResolutionState: test.state}}})
			if got := routeMapShouldRun("auto", snapshot); got != test.wantAuto {
				t.Fatalf("auto decision = %v, want %v", got, test.wantAuto)
			}
		})
	}
	snapshot := newRouteMapSnapshot([]*basetypes.Node{{Language: basetypes.LanguageGo, Kind: basetypes.KindEvent,
		Meta: map[string]any{basetypes.MetaEventKind: basetypes.EventKindRoute, basetypes.MetaRouterOperation: basetypes.RouterOperationRoute, basetypes.MetaRouterResolutionState: basetypes.RouterResolutionCandidate}}})
	if routeMapShouldRun("off", snapshot) || !routeMapShouldRun("force", snapshot) {
		t.Fatal("unexpected routemap mode decision")
	}
}
