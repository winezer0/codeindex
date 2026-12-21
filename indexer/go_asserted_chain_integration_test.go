package indexer_test

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/parser/basetypes"
)

// TestGoAssertedCallChainSurvivesIndexing checks the final receiver after Phase 1–3.
func TestGoAssertedCallChainSurvivesIndexing(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "go-flow", DefaultConfig())
	count := 0
	for _, edge := range testutil.AllEdges(t, t.Context(), graph) {
		if edge == nil || filepath.Base(edge.SourceFile) != "AssertedChain.go" || edge.Kind != basetypes.EdgeCalls || !strings.Contains(edge.To, "Run") {
			continue
		}
		target := basetypes.ToNodeFromID(edge.To)
		receiver, _ := edge.Meta[basetypes.MetaReceiverType].(string)
		if edge.Line != 8 || target.Name != "Run" || target.TypeName != "AssertedChild" ||
			strings.TrimPrefix(receiver, target.PkgName+".") != target.TypeName {
			t.Fatalf("Run call line=%d receiver=%v target=%s.%s", edge.Line, receiver, target.TypeName, target.Name)
		}
		count++
	}
	if count != 1 {
		t.Fatalf("Run call count=%d", count)
	}
}
