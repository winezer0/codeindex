package queryserv

import (
	"github.com/winezer0/codeindex/tools/toolscontract"
	"testing"
)

// TestCallTargetsFiltersOccurrences verifies same-line calls and incomplete results.
func TestCallTargetsFiltersOccurrences(t *testing.T) {
	nodes := []toolscontract.NodeInfo{
		{ID: "first", FilePath: "other.go", StartLine: 2},
		{ID: "second", FilePath: "another.go", StartLine: 5},
	}
	edges := []toolscontract.EdgeInfo{
		{To: "first", SourceFile: "main.go", Line: 9, SourceCol: 3},
		{To: "second", SourceFile: "main.go", Line: 9, SourceCol: 15},
		{To: "missing", SourceFile: "main.go", Line: 14, SourceCol: 1},
	}
	for _, tc := range []struct {
		name         string
		line, column int
		truncated    bool
		state        string
		targets      int
	}{
		{"same line", 9, 0, false, callTargetAmbiguous, 2},
		{"exact column", 9, 15, false, callTargetUnique, 1},
		{"missing declaration", 14, 0, false, callTargetUnresolved, 0},
		{"truncated lookup", 9, 3, true, callTargetIncomplete, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := describeCallTargets(callEdgesAt(edges, toolscontract.CallLocation{File: "main.go", Line: tc.line, Column: tc.column}), nodes, tc.truncated)
			if got.State != tc.state || len(got.Targets) != tc.targets {
				t.Fatalf("got %+v, want %s with %d targets", got, tc.state, tc.targets)
			}
			if tc.column == 15 && got.Targets[0].Definition.File != "another.go" {
				t.Fatalf("unexpected target at column 15: %+v", got.Targets[0])
			}
		})
	}
}
