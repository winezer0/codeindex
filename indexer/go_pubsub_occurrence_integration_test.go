package indexer_test

import (
	"path/filepath"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/parser/basetypes"
)

// TestGoPubSubOccurrencesSurviveIndexing checks transport and callable identity.
func TestGoPubSubOccurrencesSurviveIndexing(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "go-flow", DefaultConfig())
	events := map[string]string{}
	owners := map[string]string{}
	for _, node := range testutil.AllNodes(t, t.Context(), graph) {
		if filepath.Base(node.FilePath) != "PubSub.go" {
			continue
		}
		if node.Kind == basetypes.KindEvent {
			transport, _ := node.Meta[basetypes.MetaTransport].(string)
			events[transport+":"+node.Name] = node.ID
		}
		if node.Kind == basetypes.KindFunction {
			owners[node.ID] = node.Name
		}
	}
	if events["nats:TOPIC"] == "" || events["kafka:TOPIC"] == "" || events["nats:TOPIC"] == events["kafka:TOPIC"] {
		t.Fatalf("events=%v", events)
	}
	if len(events) != 2 {
		t.Fatalf("dynamic topic was persisted: %v", events)
	}
	counts := map[string]int{}
	cols := map[int]bool{}
	for _, edge := range testutil.AllEdges(t, t.Context(), graph) {
		if edge.Kind != basetypes.EdgeEmits || filepath.Base(edge.SourceFile) != "PubSub.go" {
			continue
		}
		counts[owners[edge.From]+":"+edge.To]++
		cols[edge.SourceCol] = true
	}
	if counts["first:"+events["nats:TOPIC"]] != 1 || counts["first:"+events["kafka:TOPIC"]] != 1 || counts["second:"+events["nats:TOPIC"]] != 1 || len(cols) != 3 || cols[0] {
		t.Fatalf("counts=%v cols=%v", counts, cols)
	}
}
