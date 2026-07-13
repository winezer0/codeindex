package storetest_test

import (
	"testing"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/graph/storetest"
)

// TestMemoryStoreConformance 证明内存 graph_store.Graph（目前唯一的 Store 实现）满足一致性测试套件。
// 这是标准基线；新后端必须通过相同的测试集。
func TestMemoryStoreConformance(t *testing.T) {
	storetest.RunConformance(t, func(t *testing.T) graph_store.Store {
		return graph_memory.New()
	})
}
