package storetest_test

import (
	"testing"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/graph/storetest"
)

// TestMemoryStoreConformance proves the in-memory *graph_store.Graph (the
// only Store impl that exists today) satisfies the conformance suite.
// This is the canonical baseline; new backends must pass the same
// battery.
func TestMemoryStoreConformance(t *testing.T) {
	storetest.RunConformance(t, func(t *testing.T) graph_store.Store {
		return graph_memory.New()
	})
}
