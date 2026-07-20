package pipeline

import (
	"testing"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/parser/basetypes"
)

func TestRunResolvesUnresolvedCall(t *testing.T) {
	g := graph_memory.New()
	g.AddNode(&basetypes.Node{ID: "caller", Kind: basetypes.KindFunction, Name: "Caller", FilePath: "a.go"})
	g.AddNode(&basetypes.Node{ID: "target", Kind: basetypes.KindFunction, Name: "doStuff", FilePath: "b.go"})
	g.AddEdge(&basetypes.Edge{From: "caller", To: "UNRS::doStuff", Kind: basetypes.EdgeCalls})

	result := Run(Input{Graph: g})
	if result.Resolver == nil {
		t.Fatal("resolver was not returned")
	}
	edges := g.GetOutEdges("caller")
	if len(edges) == 0 || edges[0].To != "target" {
		t.Fatalf("call edge = %+v, want target", edges)
	}
}

func TestRunCrossRepoFinalizeResolvesCrossRepoCall(t *testing.T) {
	g := graph_memory.New()
	g.AddNode(&basetypes.Node{ID: "repo_a/pkg.Process", Kind: basetypes.KindFunction, Name: "Process", PkgName: "repo_a", WorkspaceID: "ws"})
	g.AddNode(&basetypes.Node{ID: "repo_b/pkg.Caller", Kind: basetypes.KindFunction, Name: "Caller", PkgName: "repo_b", WorkspaceID: "ws"})
	edge := &basetypes.Edge{
		From: "repo_b/pkg.Caller",
		To:   basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "Process", IsResolved: false}.ToNodeID(),
		Kind: basetypes.EdgeCalls,
	}
	g.AddEdge(edge)

	result := RunCrossRepoFinalize(Input{Graph: g})
	if result.Resolver != nil {
		t.Fatal("global finalize must not create local resolver")
	}
	if edge.To != "repo_a/pkg.Process" {
		t.Fatalf("cross-repo edge target = %q, want repo_a/pkg.Process", edge.To)
	}
	if !edge.CrossRepo {
		t.Fatal("cross-repo edge was not marked")
	}
}

func TestRunCrossRepoFinalizeDoesNotRunLocalResolverPasses(t *testing.T) {
	g := graph_memory.New()
	g.AddNode(&basetypes.Node{ID: "caller", Kind: basetypes.KindFunction, Name: "Caller", FilePath: "a.go"})
	g.AddEdge(&basetypes.Edge{From: "caller", To: "UNRS::Missing", Kind: basetypes.EdgeCalls})

	result := RunCrossRepoFinalize(Input{Graph: g})
	if result.Resolver != nil {
		t.Fatal("global finalize must not create local resolver")
	}
	if len(g.AllNodes()) != 1 {
		t.Fatalf("node count = %d, want 1", len(g.AllNodes()))
	}
}
