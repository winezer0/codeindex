package indexer_test

import (
	"path/filepath"
	"testing"

	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/parser/basetypes"
)

// TestGoTemporalGenericRegistrationSurvivesIndexing checks generic worker registrations retain Temporal facts through Phase 3.
func TestGoTemporalGenericRegistrationSurvivesIndexing(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "go-flow", DefaultConfig())
	for _, edge := range graph_testutil.AllEdges(t, t.Context(), graph) {
		if filepath.Base(edge.SourceFile) != "TemporalGeneric.go" || edge.Kind != basetypes.EdgeCalls {
			continue
		}
		if edge.Meta[basetypes.MetaTemporalKind] != "activity" || edge.Meta[basetypes.MetaTemporalName] != "GenericWorker" || edge.Meta[basetypes.MetaTemporalRegisterPlural] != true {
			continue
		}
		if len(edge.Vias) != 1 || edge.Vias[0] != basetypes.ViaTemporalRegister {
			t.Fatalf("indexed Temporal generic registration=%v, vias=%v", edge.Meta, edge.Vias)
		}
		return
	}
	t.Fatal("missing indexed Temporal generic registration")
}
