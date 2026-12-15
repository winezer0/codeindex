package graph_store

import (
	"sort"
	"testing"

	"github.com/winezer0/parser/basetypes"
)

// TestNodeMatchesQuery covers the shared reference filters and exact identity boundaries.
func TestNodeMatchesQuery(t *testing.T) {
	node := &basetypes.Node{ID: "Example", Name: "Value", QualName: "pkg.Value", Kind: basetypes.KindFunction, Language: basetypes.LanguageGo, PkgName: "net/http",
		WorkspaceID: "ws", RepoPrefix: "repo", ProjectID: "project", ScopeID: "scope", UnitID: "Unit", FilePath: "Dir/file.go"}
	for _, tc := range []struct {
		name  string
		query NodeQuery
		want  bool
	}{
		{name: "empty", want: true},
		{name: "exact name", query: NodeQuery{Names: []string{"other", "Value"}}, want: true},
		{name: "exact name case", query: NodeQuery{Names: []string{"value"}}},
		{name: "exact qualified name", query: NodeQuery{QualNames: []string{"pkg.Value"}}, want: true},
		{name: "exact qualified name case", query: NodeQuery{QualNames: []string{"PKG.Value"}}},
		{name: "combined names", query: NodeQuery{Names: []string{"Value"}, QualNames: []string{"pkg.Other"}}},
		{name: "text", query: NodeQuery{Text: "EXAMPLE"}, want: true},
		{name: "name text", query: NodeQuery{Text: "VALUE"}, want: true},
		{name: "qualified text", query: NodeQuery{Text: "pkg.Value"}, want: true},
		{name: "file text", query: NodeQuery{Text: "DIR/FILE"}, want: true},
		{name: "literal wildcard", query: NodeQuery{Text: "%"}},
		{name: "missing text", query: NodeQuery{Text: "absent"}},
		{name: "scope", query: NodeQuery{WorkspaceIDs: []string{"WS"}, RepoPrefixes: []string{"REPO"}, ProjectIDs: []string{"PROJECT"}, ScopeIDs: []string{"SCOPE"}}, want: true},
		{name: "foreign scope", query: NodeQuery{ScopeIDs: []string{"foreign"}}},
		{name: "kind", query: NodeQuery{Kinds: []string{"FUNCTION"}}, want: true},
		{name: "other kind", query: NodeQuery{Kinds: []string{"method"}}},
		{name: "language", query: NodeQuery{Languages: []string{"GO"}}, want: true},
		{name: "package alternatives", query: NodeQuery{Packages: []string{"", "other", " HTTP "}}, want: true},
		{name: "empty package filters", query: NodeQuery{Packages: []string{" ", ""}}, want: true},
		{name: "other package", query: NodeQuery{Packages: []string{"other"}}},
		{name: "unit", query: NodeQuery{UnitIDs: []string{"Unit"}}, want: true},
		{name: "unit case", query: NodeQuery{UnitIDs: []string{"unit"}}},
		{name: "path separators", query: NodeQuery{FilePaths: []string{`Dir\file.go`}}, want: true},
		{name: "path case", query: NodeQuery{FilePaths: []string{"dir/file.go"}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := NodeMatchesQuery(node, tc.query); got != tc.want {
				t.Fatalf("match=%v want=%v", got, tc.want)
			}
		})
	}
	if NodeMatchesQuery(nil, NodeQuery{}) {
		t.Fatal("nil node matched")
	}
	if NodeMatchesQuery(&basetypes.Node{}, NodeQuery{UnitIDs: []string{""}}) {
		t.Fatal("an unknown unit cannot satisfy an exact unit filter")
	}
}

// TestNodeQueryTextOrder checks every relevance rank independently from canonical ID order.
func TestNodeQueryTextOrder(t *testing.T) {
	nodes := []*basetypes.Node{
		{ID: "a", Name: "other"},
		{ID: "b", FilePath: "folder/needle.go"},
		{ID: "c", QualName: "needle.member"},
		{ID: "d", Name: "needleSuffix"},
		{ID: "e", QualName: "needle"},
		{ID: "f", Name: "NEEDLE"},
	}
	for _, text := range []string{"needle", " NEEDLE "} {
		query := NodeQuery{Text: text}
		sort.SliceStable(nodes, func(i, j int) bool { return NodeQueryLessFor(query, nodes[i], nodes[j]) })
		if got := nodes[0].ID + nodes[1].ID + nodes[2].ID + nodes[3].ID + nodes[4].ID + nodes[5].ID; got != "fedcba" {
			t.Fatalf("text=%q order=%s", text, got)
		}
		if NodeQueryLessFor(query, nodes[0], nodes[0]) {
			t.Fatal("equal ranks and identities must not compare less")
		}
	}
	if !NodeQueryLessFor(NodeQuery{}, nodes[5], nodes[0]) {
		t.Fatal("empty text must retain canonical order")
	}
}

// TestNodeQueryLess fixes all ordered dimensions and rejects equal keys.
func TestNodeQueryLess(t *testing.T) {
	for _, pair := range [][2]basetypes.Node{
		{{WorkspaceID: "a"}, {WorkspaceID: "b"}},
		{{RepoPrefix: "a"}, {RepoPrefix: "b"}},
		{{ProjectID: "a"}, {ProjectID: "b"}},
		{{Language: "a"}, {Language: "b"}},
		{{ID: "a"}, {ID: "b"}},
	} {
		if !NodeQueryLess(&pair[0], &pair[1]) || NodeQueryLess(&pair[1], &pair[0]) || NodeQueryLess(&pair[0], &pair[0]) {
			t.Fatalf("invalid node order: %+v", pair)
		}
	}
}
