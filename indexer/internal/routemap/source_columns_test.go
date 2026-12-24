package routemap

import (
	"testing"

	externalroutemap "github.com/emm5317/routemap"
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/parser/basetypes"
)

// TestRouteMapReusesOnlyUniqueParserPositions verifies line-only supplementation without fabricated columns.
func TestRouteMapReusesOnlyUniqueParserPositions(t *testing.T) {
	root := t.TempDir()
	scopeID, err := scope.BuildScopeID("workspace", "repo", ".")
	if err != nil {
		t.Fatal(err)
	}
	options := Options{RepositoryRoot: root, RepoPrefix: "repo", WorkspaceID: "workspace",
		ProjectIDForRelPath: func(string, string) string { return "." },
		ScopeIDForProject:   func(string) (string, error) { return scopeID, nil }}
	route := externalroutemap.Route{Method: "GET", Path: "/users", Handler: "handle", File: "routes.go", Line: 10, Framework: "gin", Confidence: externalroutemap.ConfidenceExact}
	handler := &basetypes.Node{ID: "handler", Kind: basetypes.KindFunction, Name: "handle", ProjectID: ".", FilePath: "routes.go", StartLine: 20, EndLine: 23}
	for _, mode := range []string{"unknown", "unique", "ambiguous"} {
		t.Run(mode, func(t *testing.T) {
			initial, _, ok := routeMapFact(options, root, newRouteMapSnapshot([]*basetypes.Node{handler}), route)
			if !ok {
				t.Fatal("initial route rejected")
			}
			var known []*basetypes.Node
			if mode != "unknown" {
				for _, node := range initial {
					node.StartCol = 17
					node.EndLine = 10
					node.EndCol = 45
					known = append(known, node)
				}
			}
			if mode == "ambiguous" {
				for _, node := range initial {
					copy := *node
					copy.ID += "-second"
					copy.StartCol = 51
					known = append(known, &copy)
				}
			}
			known = append(known, handler)
			nodes, edges, ok := routeMapFact(options, root, newRouteMapSnapshot(known), route)
			if !ok {
				t.Fatal("supplemental route rejected")
			}
			want := 0
			if mode == "unique" {
				want = 17
			}
			for _, node := range nodes {
				if node.StartCol != want {
					t.Fatalf("node column = %d, want %d", node.StartCol, want)
				}
			}
			if len(edges) != 2 {
				t.Fatalf("missing provider bindings: %+v", edges)
			}
			for _, edge := range edges {
				if edge.SourceFile != "routes.go" || edge.Line != 10 || edge.SourceCol != want {
					t.Fatalf("edge source = %s:%d:%d, want routes.go:10:%d", edge.SourceFile, edge.Line, edge.SourceCol, want)
				}
			}
			if mode != "unknown" && initial[0].StartCol != 17 {
				t.Fatal("input parser fact was mutated")
			}
		})
	}
}
