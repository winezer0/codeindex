package indexer_test

import (
	"path/filepath"
	"testing"

	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/parser/basetypes"
)

// TestGoGRPCRegistrationMetadataSurvivesIndexing checks registration facts through Phase 3.
func TestGoGRPCRegistrationMetadataSurvivesIndexing(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "go-flow", DefaultConfig())
	for _, edge := range graph_testutil.AllEdges(t, t.Context(), graph) {
		if filepath.Base(edge.SourceFile) != "GRPCRegistration.go" || edge.Kind != basetypes.EdgeCalls {
			continue
		}
		if edge.Meta[basetypes.MetaGRPCRegisterService] != "User" {
			continue
		}
		if edge.Meta[basetypes.MetaGRPCRegisterImpl] != "implementation" || edge.Line != 6 {
			t.Fatalf("indexed gRPC registration metadata=%v, line=%d", edge.Meta, edge.Line)
		}
		return
	}
	t.Fatal("missing indexed gRPC registration call")
}
