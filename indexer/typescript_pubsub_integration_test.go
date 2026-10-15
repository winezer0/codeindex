package indexer_test

import (
	"strings"
	"testing"

	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/parser/basetypes"
)

// TestTypeScriptPubSubCallSitesPersist checks distinct callable owners and transports.
func TestTypeScriptPubSubCallSitesPersist(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "typescript-render-flow", DefaultConfig())
	owners := map[string]string{}
	var closureID string
	for _, node := range graph_testutil.AllNodes(t, t.Context(), graph) {
		if node != nil && strings.HasSuffix(node.FilePath, "PubSub.ts") && node.Kind == basetypes.KindFunction {
			owners[node.Name] = node.ID
		}
		if node != nil && strings.HasSuffix(node.FilePath, "PubSub.ts") && node.Kind == basetypes.KindClosure && node.StartLine == 3 {
			closureID = node.ID
		}
	}
	want := map[string]string{owners["first"] + ":orders": "kafka", owners["second"] + ":orders": "kafka", owners["other"] + ":orders": "redis"}
	targets := map[string]string{}
	for _, edge := range graph_testutil.AllEdges(t, t.Context(), graph) {
		if edge == nil || edge.Kind != basetypes.EdgeEmits || !strings.HasSuffix(edge.SourceFile, "PubSub.ts") {
			continue
		}
		key := edge.From + ":" + basetypes.ToNodeFromID(edge.To).Name
		if transport, ok := want[key]; ok {
			if edge.Meta[basetypes.MetaTransport] != transport {
				t.Fatalf("%s transport=%v, want %s", key, edge.Meta[basetypes.MetaTransport], transport)
			}
			delete(want, key)
			targets[transport] = edge.To
		}
	}
	if len(want) != 0 {
		t.Fatalf("missing persisted pubsub edges: %v", want)
	}
	if targets["kafka"] == "" || targets["redis"] == "" || targets["kafka"] == targets["redis"] {
		t.Fatalf("persisted transport topic identities merged: %v", targets)
	}
	if closureID == "" {
		t.Fatal("missing delayed subscriber closure")
	}
	var subscribed bool
	for _, edge := range graph_testutil.AllEdges(t, t.Context(), graph) {
		if edge != nil && edge.Kind == basetypes.EdgeListensOn && edge.From == closureID && edge.Line == 3 && edge.Meta[basetypes.MetaTransport] == "kafka" {
			subscribed = true
		}
	}
	if !subscribed {
		t.Fatal("missing persisted closure subscription")
	}
}
