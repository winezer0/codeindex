package graph_store

import (
	"testing"

	"github.com/winezer0/parser/basetypes"
)

// TestEdgeMatchesQuery covers exact endpoints, literal text, scope and missing target semantics.
func TestEdgeMatchesQuery(t *testing.T) {
	edge := &basetypes.Edge{From: "source", To: "target", Kind: basetypes.EdgeCalls, SourceFile: "literal_%file.go"}
	nodes := map[string]*basetypes.Node{
		"source": {ID: "source", PkgName: "sample", ProjectID: "project"},
		"target": {ID: "target", PkgName: "sample", ProjectID: "project"},
	}
	for _, test := range []struct {
		name  string
		query EdgeQuery
		want  bool
	}{
		{"unfiltered", EdgeQuery{}, true},
		{"exact source", EdgeQuery{FromIDs: []string{"source"}}, true},
		{"case-sensitive source", EdgeQuery{FromIDs: []string{"SOURCE"}}, false},
		{"missing source", EdgeQuery{FromIDs: []string{"missing"}}, false},
		{"exact target", EdgeQuery{ToIDs: []string{"target"}}, true},
		{"missing target", EdgeQuery{ToIDs: []string{"missing"}}, false},
		{"kind", EdgeQuery{Kinds: []basetypes.EdgeKind{basetypes.EdgeCalls}}, true},
		{"other kind", EdgeQuery{Kinds: []basetypes.EdgeKind{basetypes.EdgeReads}}, false},
		{"literal text", EdgeQuery{Text: "  LITERAL_%  "}, true},
		{"no wildcard", EdgeQuery{Text: "literal%file"}, false},
		{"package", EdgeQuery{Packages: []string{"AMP"}}, true},
		{"other package", EdgeQuery{Packages: []string{"other"}}, false},
		{"scope", EdgeQuery{ProjectIDs: []string{"project"}}, true},
		{"other scope", EdgeQuery{ProjectIDs: []string{"other"}}, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			if got := EdgeMatchesQuery(edge, nodes, test.query); got != test.want {
				t.Fatalf("match=%v want=%v", got, test.want)
			}
		})
	}
	if EdgeMatchesQuery(nil, nodes, EdgeQuery{}) || EdgeMatchesQuery(edge, nil, EdgeQuery{}) {
		t.Fatal("nil edge or missing source was admitted")
	}
	nodes["target"].ProjectID = "other"
	if EdgeMatchesQuery(edge, nodes, EdgeQuery{ProjectIDs: []string{"project"}}) {
		t.Fatal("cross-scope target was admitted")
	}
	delete(nodes, "target")
	if !EdgeMatchesQuery(edge, nodes, EdgeQuery{ProjectIDs: []string{"project"}}) {
		t.Fatal("unresolved target changed stored edge scope semantics")
	}
}
