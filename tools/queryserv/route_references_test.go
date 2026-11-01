package queryserv

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/languages/golang"
	"github.com/winezer0/parser/languages/javascript"
	"github.com/winezer0/parser/modelutils/lexical"
)

// TestRouteReferenceUsesLexicalIdentity exercises real parser declarations and shadowing.
func TestRouteReferenceUsesLexicalIdentity(t *testing.T) {
	const source = `const express = require('express');
const app = express();
function auth(req, res, next) { next(); }
app.get('/first', auth);
function other(auth) { app.get('/shadowed', auth); }
`
	result, err := javascript.NewJavaScriptExtractor().Extract("app.js", []byte(source), nil)
	require.NoError(t, err)
	fileIndex, err := lexical.New(result.LexicalSnapshot)
	require.NoError(t, err)
	index := routeReferenceIndex{files: map[routeReferenceFile]*lexical.Index{{path: "app.js"}: fileIndex}, paths: map[string]struct{}{"app.js": {}}, nodes: result.Nodes}
	for _, line := range []int{4, 5} {
		column := 19
		if line == 5 {
			column = 43
		}
		participant := basetypes.RouteParticipant{Expression: "auth", Line: line, Column: column, Kind: basetypes.RouteParticipantArgument}
		target := index.referenceTarget(routeReferenceFile{path: "app.js"}, participant)
		if line == 4 {
			require.NotNil(t, target)
			require.Equal(t, "auth", target.Name)
			require.Equal(t, 3, target.StartLine)
		} else {
			require.Nil(t, target)
		}
	}
}

// TestRouteImportReferenceRequiresExactBinding exercises scope, alias and frozen-file failures.
func TestRouteImportReferenceRequiresExactBinding(t *testing.T) {
	key := routeReferenceFile{path: "app.js"}
	for _, test := range []struct {
		name     string
		parts    []string
		mutate   func(*routeReferenceIndex)
		resolved bool
	}{
		{"namespace", []string{"hooks", "auth"}, nil, true},
		{"named alias", []string{"hooks"}, func(index *routeReferenceIndex) {
			index.imports[key][0].BindingKind = basetypes.ImportBindingKindNamed
			index.imports[key][0].ImportedName = "auth"
		}, true},
		{"unknown import", []string{"missing", "auth"}, nil, false},
		{"unresolved unit", []string{"hooks", "auth"}, func(index *routeReferenceIndex) {
			index.imports[key][0].ResolutionState = basetypes.ResolutionUnresolved
		}, false},
		{"missing target unit", []string{"hooks", "auth"}, func(index *routeReferenceIndex) { index.imports[key][0].TargetUnitID = "" }, false},
		{"different import site", []string{"hooks", "auth"}, func(index *routeReferenceIndex) { index.imports[key][0].StartLine = 2 }, false},
		{"duplicate import", []string{"hooks", "auth"}, func(index *routeReferenceIndex) {
			index.imports[key] = append(index.imports[key], index.imports[key][0])
		}, false},
		{"frozen target excluded", []string{"hooks", "auth"}, func(index *routeReferenceIndex) { delete(index.paths, "hooks.js") }, false},
		{"other unit", []string{"hooks", "auth"}, func(index *routeReferenceIndex) { index.nodes[0].UnitID = "other" }, false},
		{"private target", []string{"hooks", "auth"}, func(index *routeReferenceIndex) { index.nodes[0].Meta[basetypes.MetaIsExported] = false }, false},
		{"other scope", []string{"hooks", "auth"}, func(index *routeReferenceIndex) { index.nodes[0].ScopeID = "other" }, false},
		{"ambiguous target", []string{"hooks", "auth"}, func(index *routeReferenceIndex) {
			copy := *index.nodes[0]
			copy.ID = "other"
			index.nodes = append(index.nodes, &copy)
		}, false},
		{"named member is not a namespace", []string{"hooks", "auth"}, func(index *routeReferenceIndex) { index.imports[key][0].BindingKind = basetypes.ImportBindingKindNamed }, false},
		{"missing imported name", []string{"hooks"}, nil, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			index := routeReferenceIndex{imports: map[routeReferenceFile][]graph_store.ImportBinding{key: {{LocalName: "hooks", StartLine: 1, BindingKind: basetypes.ImportBindingKindNamespace, TargetUnitID: "unit", ResolutionState: basetypes.ResolutionResolved}}}, nodes: []*basetypes.Node{{ID: "auth", Kind: basetypes.KindFunction, Name: "auth", FilePath: "hooks.js", UnitID: "unit"}}, paths: map[string]struct{}{"hooks.js": {}}}
			index.nodes[0].Meta = map[string]any{basetypes.MetaIsExported: true}
			if test.mutate != nil {
				test.mutate(&index)
			}
			target := index.importTarget(key, test.parts, basetypes.LexicalBindingFact{Declaration: basetypes.LexicalPosition{Line: 1, Column: 1}})
			if test.resolved {
				require.NotNil(t, target)
				require.Equal(t, "auth", target.ID)
			} else {
				require.Nil(t, target)
			}
		})
	}
}

// TestGoRouteReferenceUsesPackageDeclaration checks parser-proven callable registration identity.
func TestGoRouteReferenceUsesPackageDeclaration(t *testing.T) {
	const source = "package main\nimport \"github.com/gin-gonic/gin\"\nfunc auth(c *gin.Context) {}\nfunc setup() { r := gin.New(); r.Use(auth) }\n"
	result, err := golang.NewGoExtractor().Extract("routes.go", []byte(source), nil)
	require.NoError(t, err)
	fileIndex, err := lexical.New(result.LexicalSnapshot)
	require.NoError(t, err)
	index := routeReferenceIndex{files: map[routeReferenceFile]*lexical.Index{{path: "routes.go"}: fileIndex}, paths: map[string]struct{}{"routes.go": {}}, nodes: result.Nodes}
	participant := basetypes.RouteParticipant{Expression: "auth", Line: 4, Column: 36, Kind: basetypes.RouteParticipantArgument}
	require.NotNil(t, index.referenceTarget(routeReferenceFile{path: "routes.go"}, participant))
}

// TestRouteReferenceCallableBoundaries keeps dynamic and ambiguous local references unresolved.
func TestRouteReferenceCallableBoundaries(t *testing.T) {
	const source = `function auth() {}
const stable = () => {};
const object = { auth };
function setup(parameter) {
  register(auth, stable, object.auth, parameter, later, missing);
  let later = auth;
}

`
	result, err := javascript.NewJavaScriptExtractor().Extract("app.js", []byte(source), nil)
	require.NoError(t, err)
	fileIndex, err := lexical.New(result.LexicalSnapshot)
	require.NoError(t, err)
	key := routeReferenceFile{path: "app.js"}
	for _, test := range []struct {
		name       string
		expression string
		column     int
		resolved   bool
		mutate     func(*routeReferenceIndex)
	}{
		{name: "function", expression: "auth", column: 12, resolved: true},
		{name: "deferred callable remains uncertain", expression: "stable", column: 18},
		{name: "object property", expression: "object.auth", column: 26},
		{name: "parameter", expression: "parameter", column: 39},
		{name: "temporal dead zone", expression: "later", column: 50},
		{name: "missing name", expression: "missing", column: 57},
		{name: "missing snapshot", expression: "auth", column: 12, mutate: func(index *routeReferenceIndex) { delete(index.files, key) }},
		{name: "ambiguous declaration", expression: "auth", column: 12, mutate: func(index *routeReferenceIndex) {
			for _, node := range index.nodes {
				if node.Kind == basetypes.KindFunction && node.Name == "auth" {
					copy := *node
					copy.ID += "-duplicate"
					index.nodes = append(index.nodes, &copy)
					return
				}
			}
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			index := routeReferenceIndex{files: map[routeReferenceFile]*lexical.Index{key: fileIndex}, nodes: append([]*basetypes.Node(nil), result.Nodes...)}
			if test.mutate != nil {
				test.mutate(&index)
			}
			target := index.referenceTarget(key, basetypes.RouteParticipant{Expression: test.expression, Line: 5, Column: test.column})
			if test.resolved {
				require.NotNil(t, target)
				require.Equal(t, "app.js", target.FilePath)
			} else {
				require.Nil(t, target)
			}
		})
	}
}

// TestRouteQueryLexicalFailureBoundary rejects corrupt in-snapshot facts without reading excluded files.
func TestRouteQueryLexicalFailureBoundary(t *testing.T) {
	for _, test := range []struct {
		name    string
		path    string
		project string
		wantErr bool
	}{
		{name: "selected corrupt snapshot", path: "app.js", project: "selected", wantErr: true},
		{name: "outside frozen files", path: "outside.js", project: "selected"},
		{name: "other project", path: "app.js", project: "other"},
	} {
		t.Run(test.name, func(t *testing.T) {
			graph := graph_memory.New()
			route := &basetypes.Node{ID: "route", Kind: basetypes.KindEvent, FilePath: "app.js", ProjectID: "selected", Meta: map[string]any{basetypes.MetaEventKind: basetypes.EventKindRoute, basetypes.MetaPath: "/items"}}
			file := &basetypes.Node{ID: "file", Kind: basetypes.KindFile, FilePath: test.path, ProjectID: test.project, Meta: map[string]any{basetypes.MetaLexicalSnapshot: 1}}
			require.NoError(t, graph.AddBatchContext(t.Context(), []*basetypes.Node{file, route}, nil))
			service, err := NewService(graph)
			require.NoError(t, err)
			result, err := service.QueryRoutes(t.Context(), toolscontract.RouteQueryRequest{Paths: []string{"app.js"}})
			if test.wantErr {
				require.ErrorContains(t, err, "invalid lexical snapshot in app.js")
				require.Empty(t, result.Routes)
			} else {
				require.NoError(t, err)
				require.Equal(t, "route", result.Routes[0].Route.ID)
			}
		})
	}
}

// TestRouteConflictReferencesPreserveAlternatives binds candidates without selecting a control sequence.
func TestRouteConflictReferencesPreserveAlternatives(t *testing.T) {
	const source = "function first() {}\nfunction second() {}\nregister(first, second);\n"
	result, err := javascript.NewJavaScriptExtractor().Extract("app.js", []byte(source), nil)
	require.NoError(t, err)
	file := &basetypes.Node{ID: "file", Kind: basetypes.KindFile, FilePath: "app.js"}
	require.NoError(t, lexical.Persist(result, file))
	route := &basetypes.Node{ID: "route", Kind: basetypes.KindEvent, FilePath: "app.js"}
	nodes := append(append([]*basetypes.Node(nil), result.Nodes...), file, route)
	routes := []toolscontract.RouteInfo{{Route: nodeInfo(route), ParticipantState: basetypes.RouteParticipantStateConflict, ParticipantAlternatives: [][]basetypes.RouteParticipant{
		{{Expression: "first", Role: basetypes.RouteParticipantRoleMiddleware, Line: 3, Column: 10}},
		{{Expression: "second", Role: basetypes.RouteParticipantRoleMiddleware, Line: 3, Column: 17}},
	}}}
	service, err := NewService(graph_memory.New())
	require.NoError(t, err)
	require.NoError(t, service.bindRouteReferences(t.Context(), nodes, map[string]struct{}{"app.js": {}}, routes))
	require.Equal(t, basetypes.RouteParticipantStateConflict, routes[0].ParticipantState)
	require.Empty(t, routes[0].Participants)
	for position, name := range []string{"first", "second"} {
		participant := routes[0].ParticipantAlternatives[position][0]
		require.Equal(t, name, participant.Expression)
		require.Equal(t, "app.js", participant.SourceFile)
		require.Equal(t, basetypes.RouteReferenceResolved, participant.BindingState)
		require.NotEmpty(t, participant.TargetID)
	}
	var names []string
	for _, node := range routes[0].Middleware {
		names = append(names, node.Name)
	}
	require.Equal(t, []string{"first", "second"}, names)
}
