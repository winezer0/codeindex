package indexer

import (
	"context"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/indexer/internal/incremental"
	"github.com/winezer0/parser/basetypes"
)

func TestIncrementalCandidateDependentsIncludesEdgesReferencingChangedTarget(t *testing.T) {
	ctx := context.Background()
	graph := graph_memory.New()
	target := &basetypes.Node{ID: "target", Name: "Run", Kind: basetypes.KindFunction, FilePath: "target.go"}
	caller := &basetypes.Node{ID: "caller", Name: "Main", Kind: basetypes.KindFunction, FilePath: "caller.go"}
	unresolved := basetypes.ToNode{
		NodeKind: basetypes.KindFunction, Name: "Run", Language: basetypes.LanguageGo,
		IsResolved: false,
	}
	edge := &basetypes.Edge{
		From: caller.ID, To: unresolved.ToNodeID(), Kind: basetypes.EdgeCalls, SourceFile: caller.FilePath,
		Meta: map[string]any{basetypes.MetaCandidateEvidence: []basetypes.CandidateEvidence{{
			CandidateID: target.ID, Supports: []basetypes.CandidateSupport{{MatchType: basetypes.CandidateMatchName, Reason: "test"}},
		}}},
	}
	if err := graph.AddBatchContext(ctx, []*basetypes.Node{target, caller}, []*basetypes.Edge{edge}); err != nil {
		t.Fatal(err)
	}
	got, err := incremental.CandidateDependents(ctx, graph, []string{"target.go"})
	if err != nil {
		t.Fatal(err)
	}
	if len(got["target.go"]) != 1 || got["target.go"][0] != "caller.go" {
		t.Fatalf("candidate dependents = %#v, want target.go -> caller.go", got)
	}
}
