package pipeline

import (
	"context"
	"sync"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/parser/basetypes"
)

// TestResolveContractsSerializesNestedMetadataMutation verifies that contract
// resolution can safely run concurrently against the shared graph used by
// MultiIndexer. The graph shard lock does not protect Node.Meta maps; the
// pipeline lock must provide that serialization boundary.
func TestResolveContractsSerializesNestedMetadataMutation(t *testing.T) {
	g := graph_memory.New()
	contract := &basetypes.Node{
		ID:   "contract",
		Kind: basetypes.KindContract,
		Name: "GET /users",
		Meta: map[string]any{
			basetypes.MetaContractID: "http::GET::/users",
			basetypes.MetaType:       "http",
			basetypes.MetaRole:       "provider",
			basetypes.MetaSymbolID:   "handler",
			basetypes.MetaContractMeta: map[string]any{
				basetypes.MetaPath:   "/users",
				basetypes.MetaMethod: "GET",
			},
		},
	}
	handler := &basetypes.Node{ID: "handler", Kind: basetypes.KindFunction, Name: "handler", FilePath: "handler.go"}
	arg := &basetypes.Edge{
		From: "handler#param:body", To: "handler#param:body", Kind: basetypes.EdgeArgOf,
		Meta: map[string]any{
			basetypes.MetaSemanticCategory: "response_encode",
			basetypes.MetaHelper:           "UserResponse",
		},
	}
	g.AddBatchContext(context.Background(), []*basetypes.Node{contract, handler}, []*basetypes.Edge{arg})

	const workers = 8
	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := ResolveContracts(ContractInput{Context: context.Background(), Graph: g})
			if err != nil {
				t.Errorf("resolve contracts: %v", err)
			}
		}()
	}
	wg.Wait()

	meta := contract.Meta[basetypes.MetaContractMeta].(map[string]any)
	if meta["response_type"] != "UserResponse" {
		t.Fatalf("response_type = %#v, want UserResponse", meta["response_type"])
	}
}
