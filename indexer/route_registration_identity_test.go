package indexer_test

import (
	"fmt"
	"slices"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_store"
	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/codeindex/indexer"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/tsmgr"
)

// TestJavaScriptRouteRegistrationBackendParity checks real registration identities after storage.
func TestJavaScriptRouteRegistrationBackendParity(t *testing.T) {
	facts := map[string][]string{}
	for _, backend := range []string{"memory", "sqlite"} {
		t.Run(backend, func(t *testing.T) {
			store := routeRegistrationStore(t, backend)
			registry := tsmgr.NewRegistry()
			registry.RegisterAll()
			idx, err := indexer.New(store, registry, DefaultConfig(), nil)
			require.NoError(t, err)
			t.Cleanup(func() { require.NoError(t, idx.Close()) })
			_, err = idx.IndexCtx(t.Context(), otherFixturePath("route-registration"))
			require.NoError(t, err)
			facts[backend] = javascriptRegistrationFacts(t, store)
		})
	}
	require.Equal(t, facts["memory"], facts["sqlite"])
}

// javascriptRegistrationFacts verifies each contract has exactly its own handler.
func javascriptRegistrationFacts(t *testing.T, store graph_store.Store) []string {
	t.Helper()
	nodes := map[string]*basetypes.Node{}
	for _, node := range graph_testutil.AllNodes(t, t.Context(), store) {
		nodes[node.ID] = node
	}
	want := map[string]string{"first": basetypes.FrameworkExpress, "second": basetypes.FrameworkExpress, "expressHandler": basetypes.FrameworkExpress, "fastifyHandler": basetypes.FrameworkFastify, "honoHandler": basetypes.FrameworkHono}
	seen := map[string]int{}
	var facts []string
	for _, edge := range graph_testutil.AllEdges(t, t.Context(), store) {
		target := nodes[edge.To]
		if edge.Kind != basetypes.EdgeProvides || target == nil || target.Kind != basetypes.KindContract {
			continue
		}
		owner := nodes[edge.From]
		require.NotNil(t, owner)
		meta, _ := target.Meta[basetypes.MetaContractMeta].(map[string]any)
		require.Equal(t, want[owner.Name], meta[basetypes.MetaFramework], "%s", owner.Name)
		seen[owner.Name]++
		facts = append(facts, fmt.Sprintf("%s|%s|%s", owner.Name, edge.To, meta[basetypes.MetaFramework]))
	}
	for name := range want {
		require.Equal(t, 1, seen[name], "%s", name)
	}
	require.Len(t, seen, len(want))
	slices.Sort(facts)
	return facts
}
