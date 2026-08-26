package passes

import (
	"context"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

func TestResolveSpeculativeDispatchPersistsEvidenceWithoutCandidateEdges(t *testing.T) {
	ctx := context.Background()
	graph := graph_memory.New()
	callerID := basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "caller", Language: basetypes.LanguageGo, IsResolved: true}.ToNodeID()
	runID := basetypes.ToNode{NodeKind: basetypes.KindMethod, Name: "Run", TypeName: "Runner", Language: basetypes.LanguageGo, IsResolved: true}.ToNodeID()
	unknown := basetypes.ToNode{NodeKind: basetypes.KindMethod, Name: "Run", IsResolved: false}.ToNodeID()
	edge := &basetypes.Edge{From: callerID, To: unknown, Kind: basetypes.EdgeCalls, Origin: basetypes.OriginSpeculative,
		Meta: map[string]any{},
	}
	basetypes.StampDynamicCallFact(edge, basetypes.DynamicCallFact{Mechanism: basetypes.DynamicMechanismReflection, Expression: `v.MethodByName("Run")`, Key: "Run", KeyKind: basetypes.DynamicKeyLiteral})
	if err := graph.AddBatchContext(ctx, []*basetypes.Node{
		{ID: callerID, Kind: basetypes.KindFunction, Name: "caller", Language: basetypes.LanguageGo},
		{ID: runID, Kind: basetypes.KindMethod, Name: "Run", TypeName: "Runner", Language: basetypes.LanguageGo},
		{ID: basetypes.ToNode{NodeKind: basetypes.KindMethod, Name: "Run", TypeName: "Other", Language: basetypes.LanguageGo, IsResolved: true}.ToNodeID(), Kind: basetypes.KindMethod, Name: "Run", TypeName: "Other", Language: basetypes.LanguageGo},
	}, []*basetypes.Edge{edge}); err != nil {
		t.Fatal(err)
	}
	changed, err := ResolveSpeculativeDispatch(ctx, graph)
	if err != nil {
		t.Fatal(err)
	}
	if changed != 1 {
		stored, readErr := graph_store.ReadAllEdgesStrict(ctx, graph)
		if readErr != nil {
			t.Fatal(readErr)
		}
		candidates, candidateErr := findByName(ctx, graph, "Run")
		if candidateErr != nil {
			t.Fatal(candidateErr)
		}
		t.Fatalf("changed = %d, edges = %+v, candidates = %+v, fact = %+v", changed, stored, candidates, basetypes.DynamicCallFactFromEdge(edge))
	}
	edges, err := graph_store.ReadAllEdgesStrict(ctx, graph)
	if err != nil {
		t.Fatal(err)
	}
	if len(edges) != 1 {
		t.Fatalf("edge count = %d, want one persisted call edge", len(edges))
	}
	got := edges[0].Meta[basetypes.MetaCandidateIDs]
	ids, ok := got.([]string)
	if !ok || len(ids) != 2 {
		t.Fatalf("candidate ids = %#v", got)
	}
	if edges[0].Meta[basetypes.MetaResolverReason] != basetypes.ResolverReasonSpeculativeDispatch {
		t.Fatalf("resolver reason = %#v", edges[0].Meta[basetypes.MetaResolverReason])
	}
	changed, err = ResolveSpeculativeDispatch(ctx, graph)
	if err != nil {
		t.Fatal(err)
	}
	if changed != 0 {
		t.Fatalf("second run changed = %d, want idempotent zero", changed)
	}
}
