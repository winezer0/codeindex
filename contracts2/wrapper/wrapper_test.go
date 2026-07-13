package wrapper_test

import (
	"testing"

	"github.com/winezer0/codeindex/contracts2"
	"github.com/winezer0/codeindex/contracts2/wrapper"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/parser/basetypes"
)

// TestInlineWrappersFromStore 验证基于 graph_store.Store 的 Wrapper 展开。
func TestInlineWrappersFromStore(t *testing.T) {
	wrapperNode := &basetypes.Node{
		ID:        "func::api.GetResource::main.go::10::5",
		Kind:      basetypes.KindFunction,
		Name:      "GetResource",
		FilePath:  "/nonexistent/tmp_main.go",
		StartLine: 10,
		EndLine:   20,
		Language:  "go",
	}
	callerNode := &basetypes.Node{
		ID:        "func::handler.Serve::main.go::25::5",
		Kind:      basetypes.KindFunction,
		Name:      "Serve",
		FilePath:  "/nonexistent/tmp_main.go",
		StartLine: 25,
		EndLine:   40,
		Language:  "go",
	}
	edge := &basetypes.Edge{
		From: callerNode.ID,
		To:   wrapperNode.ID,
		Kind: basetypes.EdgeCalls,
		Line: 30,
	}

	store := graph_memory.New()
	store.AddBatch([]*basetypes.Node{wrapperNode, callerNode}, []*basetypes.Edge{edge})

	contracts := []contracts2.Contract{
		{
			ID:        "contract::http::GET /{resource}",
			Type:      contracts2.ContractHTTP,
			Role:      contracts2.RoleConsumer,
			SymbolID:  wrapperNode.ID,
			FilePath:  "/nonexistent/tmp_main.go",
			Line:      10,
			Meta:      map[string]any{"path": "/{resource}"},
			Confidence: 0.9,
		},
	}

	// 当源文件不存在时，readSource 返回 false，不应 panic
	got := wrapper.InlineWrappersFromStore(contracts, store)
	if got != nil {
		t.Errorf("expected nil (source file not readable), got: %+v", got)
	}
}

// TestInlineWrappersFromStore_NoWrappers 验证无 Wrapper 时返回 nil。
func TestInlineWrappersFromStore_NoWrappers(t *testing.T) {
	store := graph_memory.New()
	contracts := []contracts2.Contract{
		{
			ID:       "contract::http::GET /users",
			Type:     contracts2.ContractHTTP,
			Role:     contracts2.RoleConsumer,
			SymbolID: "func::handler.Users::main.go::10::5",
			Meta:     map[string]any{"path": "/users"},
		},
	}
	got := wrapper.InlineWrappersFromStore(contracts, store)
	if got != nil {
		t.Errorf("expected nil, got: %+v", got)
	}
}
