package queryprojection

import (
	"reflect"
	"testing"

	"github.com/winezer0/codeindex/graph/graphquery"
	"github.com/winezer0/codeindex/tools/toolscontract"
)

// TestTruncationFromNativePreservesAllWorkBoundaries checks transport fidelity and ownership.
func TestTruncationFromNativePreservesAllWorkBoundaries(t *testing.T) {
	native := graphquery.Truncation{Truncated: true, Reasons: []string{graphquery.TruncationMaxEdges, graphquery.TruncationMaxNodes}, ScannedNodes: 3, ScannedEdges: 4, Depth: 2}
	want := toolscontract.QueryTruncation{Truncated: true, Reasons: []string{graphquery.TruncationMaxEdges, graphquery.TruncationMaxNodes}, ScannedNodes: 3, ScannedEdges: 4, Depth: 2}
	got := TruncationFromNative(native)
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("truncation=%+v want=%+v", got, want)
	}
	got.Reasons[0] = "mutated"
	if native.Reasons[0] != graphquery.TruncationMaxEdges {
		t.Fatal("projection aliased native diagnostics")
	}
	if got := TruncationFromNative(graphquery.Truncation{}); !reflect.DeepEqual(got, toolscontract.QueryTruncation{}) {
		t.Fatalf("empty truncation=%+v", got)
	}
}
