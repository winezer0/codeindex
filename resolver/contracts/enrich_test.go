package contracts

import (
	"context"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

func TestEnrichFromDataflowUsesOwnershipEdge(t *testing.T) {
	ctx := context.Background()
	graph := graph_memory.New()
	ownerID := basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "Handle", FilePath: "main.go", StartLine: 1, IsResolved: true}.ToNodeID()
	localID := basetypes.ToNode{NodeKind: basetypes.KindLocal, Name: "id", FilePath: "main.go", StartLine: 2, IsResolved: true}.ToNodeID()
	contractID := basetypes.ToNode{NodeKind: basetypes.KindContract, Name: "GET /items", FilePath: "main.go", StartLine: 1, IsResolved: true}.ToNodeID()
	if err := graph.AddBatchContext(ctx, []*basetypes.Node{
		{ID: ownerID, Kind: basetypes.KindFunction, Name: "Handle"},
		{ID: localID, Kind: basetypes.KindLocal, Name: "id"},
		{ID: contractID, Kind: basetypes.KindContract, Name: "GET /items", Meta: map[string]any{basetypes.MetaSymbolID: ownerID}},
	}, []*basetypes.Edge{
		{From: localID, To: ownerID, Kind: basetypes.EdgeMemberOf},
		{From: localID, To: ownerID, Kind: basetypes.EdgeArgOf, Meta: map[string]any{basetypes.MetaSemanticCategory: SemanticCategoryQueryGet, basetypes.MetaQueryKey: "id"}},
	}); err != nil {
		t.Fatal(err)
	}
	count, err := EnrichFromDataflow(ctx, graph)
	if err != nil || count != 1 {
		t.Fatalf("EnrichFromDataflow() = %d, %v", count, err)
	}
	contract, err := graph_store.ReadNodeStrict(ctx, graph, contractID)
	if err != nil {
		t.Fatal(err)
	}
	meta, _ := contract.Meta[basetypes.MetaContractMeta].(map[string]any)
	queries, _ := meta["query_params"].([]string)
	if len(queries) != 1 || queries[0] != "id" {
		t.Fatalf("query_params = %#v", meta["query_params"])
	}
}
