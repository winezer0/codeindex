package indexer_test

import (
	"sort"
	"testing"

	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/parser/basetypes"
)

func TestCSharpSQLCallsitesKeepSameLineMethodOwnersAfterIndexing(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "csharp-sql-same-line", DefaultConfig())
	first := requireTruthNode(t, graph, truthNode{fileSuffix: "Repo.cs", name: "First", kind: basetypes.KindMethod})
	second := requireTruthNode(t, graph, truthNode{fileSuffix: "Repo.cs", name: "Second", kind: basetypes.KindMethod})
	type callsite struct {
		col   int
		owner string
		name  string
	}
	var got []callsite
	for _, edge := range graph_testutil.AllEdges(t, t.Context(), graph) {
		if edge == nil || edge.Kind != basetypes.EdgeCalls || edge.SourceFile == "" || edge.Line != 1 {
			continue
		}
		name, _ := edge.Meta[basetypes.MetaSQLFunction].(string)
		if name != "FromSqlRaw" {
			continue
		}
		got = append(got, callsite{col: edge.SourceCol, owner: edge.From, name: name})
	}
	sort.Slice(got, func(i, j int) bool { return got[i].col < got[j].col })
	if len(got) != 2 {
		t.Fatalf("indexed SQL callsites=%v, want two", got)
	}
	if got[0].owner != first.ID || got[1].owner != second.ID {
		t.Fatalf("indexed SQL callsite owners=%v, want First then Second", got)
	}
}
