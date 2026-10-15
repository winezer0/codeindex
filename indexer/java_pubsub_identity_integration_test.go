package indexer_test

import (
	"testing"

	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/parser/basetypes"
)

// TestIndexJavaPubSubSameLineIdentity checks separate persisted topic contracts.
func TestIndexJavaPubSubSameLineIdentity(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "java-pubsub-identity", DefaultConfig())
	want := map[string]bool{"kafka": false, "redis": false}
	ids := map[string]bool{}
	for _, node := range graph_testutil.AllNodes(t, t.Context(), graph) {
		if node == nil || node.Kind != basetypes.KindEvent || node.Name != "orders" {
			continue
		}
		transport, _ := node.Meta[basetypes.MetaTransport].(string)
		if _, ok := want[transport]; !ok {
			t.Errorf("unexpected topic transport %q", transport)
			continue
		}
		want[transport] = true
		ids[node.ID] = true
	}
	for transport, found := range want {
		if !found {
			t.Errorf("missing %s topic event", transport)
		}
	}
	if len(ids) != 2 {
		t.Errorf("persisted topic identities=%d, want two", len(ids))
	}
}
