package storetest_test

import (
	"testing"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/graph/storetest"
)

// TestMemoryStoreConformance proves that the in-memory graph_store.Graph
// (currently the only Store implementation) satisfies the conformance
// test suite. This is the standard baseline; new backends must pass the
// same test set.
func TestMemoryStoreConformance(t *testing.T) {
	storetest.RunConformance(t, func(t *testing.T) graph_store.Store {
		return graph_memory.New()
	})
}
