package indexer_test

import (
	"path/filepath"
	"testing"

	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/parser/basetypes"
)

// TestGoSameLineReferencesKeepOwnersAfterIndexing checks persisted reference owners.
func TestGoSameLineReferencesKeepOwnersAfterIndexing(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "go-flow", DefaultConfig())
	owners := map[string]string{}
	for _, node := range graph_testutil.AllNodes(t, t.Context(), graph) {
		if filepath.Base(node.FilePath) == "SameLineReferences.go" && node.Kind == basetypes.KindFunction && (node.Name == "first" || node.Name == "second") {
			owners[node.Name] = node.ID
		}
	}
	if len(owners) != 2 {
		t.Fatalf("indexed function owners=%v", owners)
	}
	instantiations := map[string]bool{}
	reads := map[string]bool{}
	for _, edge := range graph_testutil.AllEdges(t, t.Context(), graph) {
		if edge == nil || filepath.Base(edge.SourceFile) != "SameLineReferences.go" {
			continue
		}
		if edge.Kind == basetypes.EdgeInstantiates {
			name := basetypes.ToNodeFromID(edge.To).Name
			if wantOwner := map[string]string{"Alpha": owners["first"], "Beta": owners["second"]}[name]; wantOwner != "" {
				if edge.From != wantOwner {
					t.Errorf("instantiates %s owner=%q, want %q", name, edge.From, wantOwner)
				}
				instantiations[name] = true
			}
		}
		if edge.Kind == basetypes.EdgeReads {
			name := basetypes.ToNodeFromID(edge.To).Name
			if wantOwner := map[string]string{"a": owners["first"], "b": owners["second"]}[name]; wantOwner != "" {
				if edge.From != wantOwner {
					t.Errorf("reads %s owner=%q, want %q", name, edge.From, wantOwner)
				}
				reads[name] = true
			}
		}
	}
	if len(instantiations) != 2 || len(reads) != 2 {
		t.Fatalf("missing indexed references: instantiations=%v reads=%v", instantiations, reads)
	}
}
