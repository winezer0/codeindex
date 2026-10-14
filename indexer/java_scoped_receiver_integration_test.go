package indexer_test

import (
	"strings"
	"testing"

	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/parser/basetypes"
)

// TestIndexJavaScopedCallReceivers checks persisted receiver evidence per method.
func TestIndexJavaScopedCallReceivers(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "java-scoped-receiver", DefaultConfig())
	want := map[int]string{4: "Alpha", 5: "Beta"}
	for _, edge := range graph_testutil.AllEdges(t, t.Context(), graph) {
		if edge == nil || edge.Kind != basetypes.EdgeCalls || basetypes.ToNodeFromID(edge.To).Name != "ping" {
			continue
		}
		if expected, ok := want[edge.Line]; ok {
			if edge.Meta[basetypes.MetaReceiverType] != expected {
				t.Errorf("line %d receiver=%v, want %s", edge.Line, edge.Meta[basetypes.MetaReceiverType], expected)
			}
			if target := basetypes.ToNodeFromID(edge.To); target.TypeName != expected {
				t.Errorf("line %d call target receiver=%q, want %q", edge.Line, target.TypeName, expected)
			}
			delete(want, edge.Line)
		}
	}
	if len(want) != 0 {
		t.Errorf("missing persisted calls %v", want)
	}
}

// TestIndexJavaNestedFieldOwners checks persisted fields in same-name inner classes.
func TestIndexJavaNestedFieldOwners(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "java-scoped-receiver", DefaultConfig())
	want := map[int]string{12: "A", 18: "B"}
	for _, edge := range graph_testutil.AllEdges(t, t.Context(), graph) {
		if edge == nil || edge.Kind != basetypes.EdgeReads || !strings.HasSuffix(edge.SourceFile, "Use.java") {
			continue
		}
		if basetypes.ToNodeFromID(edge.To).Name != "x" {
			continue
		}
		if expected, ok := want[edge.Line]; ok {
			if target := basetypes.ToNodeFromID(edge.To); target.TypeName != expected {
				t.Errorf("line %d target=%q, want %q", edge.Line, target.TypeName, expected)
			}
			delete(want, edge.Line)
		}
	}
	if len(want) != 0 {
		t.Errorf("missing persisted field reads: %v", want)
	}
}
