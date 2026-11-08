package graph_memory

import (
	"context"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

func TestQueryNodesByText(t *testing.T) {
	graph := New()
	node := &basetypes.Node{ID: "pkg::exec.go::Command", Kind: basetypes.KindFunction, Name: "Command"}
	if err := graph.AddNodeContext(context.Background(), node); err != nil {
		t.Fatalf("add node: %v", err)
	}
	nameOnly := &basetypes.Node{ID: "pkg::other.go::symbol", Kind: basetypes.KindFunction, Name: "NameOnly"}
	if err := graph.AddNodeContext(context.Background(), nameOnly); err != nil {
		t.Fatalf("add name-only node: %v", err)
	}

	nodes, err := graph.QueryNodesContext(context.Background(), graph_store.NodeQuery{Text: "exec.go"})
	if err != nil {
		t.Fatalf("query nodes: %v", err)
	}
	if len(nodes) != 1 || nodes[0].ID != node.ID {
		t.Fatalf("expected node matched by ID, got %+v", nodes)
	}
	nodes, err = graph.QueryNodesContext(context.Background(), graph_store.NodeQuery{Text: "NameOnly"})
	if err != nil {
		t.Fatalf("query name-only text: %v", err)
	}
	if len(nodes) != 1 || nodes[0].ID != nameOnly.ID || nodes[0].Name != nameOnly.Name {
		t.Fatalf("expected the exact name-only match under the shared catalog contract, got %+v", nodes)
	}
}

func TestQueryNodesPackageFilterUsesPkgNameOnly(t *testing.T) {
	graph := New()
	packageNode := &basetypes.Node{ID: "package", Kind: basetypes.KindFunction, PkgName: "App/Network", QualName: "unrelated.Run"}
	qualNameOnly := &basetypes.Node{ID: "qual-name", Kind: basetypes.KindFunction, PkgName: "vendor/other", QualName: "app/http.Run"}
	if err := graph.AddBatchContext(context.Background(), []*basetypes.Node{packageNode, qualNameOnly}, nil); err != nil {
		t.Fatalf("add nodes: %v", err)
	}

	for _, test := range []struct {
		name     string
		packages []string
		want     []string
	}{
		{name: "case insensitive and trims whitespace", packages: []string{"  APP/  "}, want: []string{"package"}},
		{name: "qual name is not a package fallback", packages: []string{"app/http"}},
		{name: "blank package filter is ignored", packages: []string{"  "}, want: []string{"package", "qual-name"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			nodes, err := graph.QueryNodesContext(context.Background(), graph_store.NodeQuery{Packages: test.packages})
			if err != nil {
				t.Fatalf("query nodes: %v", err)
			}
			got := make([]string, len(nodes))
			for index, node := range nodes {
				got[index] = node.ID
			}
			if len(got) != len(test.want) {
				t.Fatalf("node IDs = %v, want %v", got, test.want)
			}
			for index := range got {
				if got[index] != test.want[index] {
					t.Fatalf("node IDs = %v, want %v", got, test.want)
				}
			}
		})
	}
}

func TestQueryEdgesPackageFilterUsesPkgNameAndAllowsMissingTarget(t *testing.T) {
	graph := New()
	from := &basetypes.Node{ID: "from", Kind: basetypes.KindFunction, PkgName: "APP/http", QualName: "unrelated.Source"}
	matchingTo := &basetypes.Node{ID: "matching-to", Kind: basetypes.KindFunction, PkgName: "app/exec"}
	qualNameTo := &basetypes.Node{ID: "qual-to", Kind: basetypes.KindFunction, PkgName: "vendor/other", QualName: "app/exec.Sink"}
	edges := []*basetypes.Edge{
		{From: from.ID, To: matchingTo.ID, Kind: basetypes.EdgeValueFlow},
		{From: from.ID, To: qualNameTo.ID, Kind: basetypes.EdgeValueFlow},
		{From: from.ID, To: "missing-target", Kind: basetypes.EdgeValueFlow},
	}
	if err := graph.AddBatchContext(context.Background(), []*basetypes.Node{from, matchingTo, qualNameTo}, edges); err != nil {
		t.Fatalf("add graph data: %v", err)
	}

	got, err := graph.QueryEdgesContext(context.Background(), graph_store.EdgeQuery{Packages: []string{" app/ "}})
	if err != nil {
		t.Fatalf("query edges: %v", err)
	}
	if len(got) != 2 || got[0].To != "matching-to" || got[1].To != "missing-target" {
		t.Fatalf("edge targets = %v, want matching and missing targets", []string{got[0].To, got[1].To})
	}
}
