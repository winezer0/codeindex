package indexer_test

import (
	"path/filepath"
	"testing"

	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/parser/basetypes"
)

// TestRustParameterFieldWriteSurvivesIndexing checks the typed field target.
func TestRustParameterFieldWriteSurvivesIndexing(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "rust-flow", DefaultConfig())
	owner, field := "", ""
	for _, node := range graph_testutil.AllNodes(t, t.Context(), graph) {
		if filepath.Base(node.FilePath) == "SameLine.rs" && node.Kind == basetypes.KindFunction && node.Name == "write_box" {
			owner = node.ID
		}
		if filepath.Base(node.FilePath) == "SameLine.rs" && node.Kind == basetypes.KindField && node.TypeName == "Pair" && node.Name == "left" {
			field = node.ID
		}
	}
	if owner == "" || field == "" {
		t.Fatalf("owner=%q field=%q", owner, field)
	}
	targets := []string{}
	for _, edge := range graph_testutil.AllEdges(t, t.Context(), graph) {
		if edge.Kind == basetypes.EdgeWrites && edge.From == owner && edge.Line == 14 {
			targets = append(targets, edge.To)
		}
	}
	if len(targets) != 1 || targets[0] != field {
		t.Fatalf("indexed writes=%v want [%q]", targets, field)
	}
}

// TestRustAssignmentFieldReadSurvivesIndexing checks right-side reads after Phase 1–3.
func TestRustAssignmentFieldReadSurvivesIndexing(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "rust-flow", DefaultConfig())
	owner := ""
	fields := map[string]string{}
	for _, node := range graph_testutil.AllNodes(t, t.Context(), graph) {
		if filepath.Base(node.FilePath) != "SameLine.rs" {
			continue
		}
		if node.Kind == basetypes.KindFunction && node.Name == "copy_pair" {
			owner = node.ID
		}
		if node.Kind == basetypes.KindField && node.TypeName == "Pair" {
			fields[node.Name] = node.ID
		}
	}
	if owner == "" || fields["left"] == "" || fields["right"] == "" {
		t.Fatalf("owner=%q fields=%v", owner, fields)
	}
	reads, writes := 0, 0
	for _, edge := range graph_testutil.AllEdges(t, t.Context(), graph) {
		if edge.From != owner || edge.Line != 17 {
			continue
		}
		if edge.Kind == basetypes.EdgeReads {
			if edge.To != fields["right"] {
				t.Fatalf("unexpected read target %q", edge.To)
			}
			reads++
		}
		if edge.Kind == basetypes.EdgeWrites {
			if edge.To != fields["left"] {
				t.Fatalf("unexpected write target %q", edge.To)
			}
			writes++
		}
	}
	if reads != 1 || writes != 1 {
		t.Fatalf("indexed reads=%d writes=%d", reads, writes)
	}
}
