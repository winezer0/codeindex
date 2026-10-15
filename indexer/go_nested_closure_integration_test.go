package indexer_test

import (
	"path/filepath"
	"sort"
	"testing"

	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/parser/basetypes"
)

// TestGoNestedClosureSurvivesIndexing checks nested closure ownership and captures persist through Phase 3.
func TestGoNestedClosureSurvivesIndexing(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "go-flow", DefaultConfig())
	closureIDs := []string{}
	for _, node := range graph_testutil.AllNodes(t, t.Context(), graph) {
		if filepath.Base(node.FilePath) == "NestedClosure.go" && node.Kind == basetypes.KindClosure {
			closureIDs = append(closureIDs, node.ID)
		}
	}
	if len(closureIDs) != 2 {
		t.Fatalf("indexed closure nodes = %d, want 2", len(closureIDs))
	}
	sort.Strings(closureIDs)
	memberOfInner, captureShared := false, false
	for _, edge := range graph_testutil.AllEdges(t, t.Context(), graph) {
		if filepath.Base(edge.SourceFile) != "NestedClosure.go" {
			continue
		}
		memberOfInner = memberOfInner || edge.Kind == basetypes.EdgeMemberOf && edge.From == closureIDs[1] && edge.To == closureIDs[0]
		captureShared = captureShared || edge.Kind == basetypes.EdgeCaptures && edge.From == closureIDs[1] && edge.Meta[basetypes.MetaName] == "shared"
	}
	if !memberOfInner || !captureShared {
		t.Fatalf("indexed nested closure facts: member_of=%t capture_shared=%t", memberOfInner, captureShared)
	}
}
