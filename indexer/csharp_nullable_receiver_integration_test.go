package indexer_test

import (
	"path/filepath"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/parser/basetypes"
)

// TestCSharpNullableReceiverKeepsFieldAfterIndexing checks declared field identity.
func TestCSharpNullableReceiverKeepsFieldAfterIndexing(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "csharp-flow", DefaultConfig())
	owner, field := "", ""
	for _, node := range testutil.AllNodes(t, t.Context(), graph) {
		if filepath.Base(node.FilePath) != "NullableReceiver.cs" {
			continue
		}
		if node.Kind == basetypes.KindMethod && node.Name == "Read" {
			owner = node.ID
		}
		if node.Kind == basetypes.KindField && node.Name == "Name" && node.Meta[basetypes.MetaReceiver] == "NullableProfile" {
			field = node.ID
		}
	}
	if owner == "" || field == "" {
		t.Fatalf("owner=%q field=%q", owner, field)
	}
	for _, edge := range testutil.AllEdges(t, t.Context(), graph) {
		if filepath.Base(edge.SourceFile) == "NullableReceiver.cs" && edge.Kind == basetypes.EdgeReads && edge.From == owner && edge.To == field {
			return
		}
	}
	t.Fatal("nullable field read was not indexed")
}

// TestCSharpNestedFieldTypesSurviveIndexing checks both links of a field chain.
func TestCSharpNestedFieldTypesSurviveIndexing(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "csharp-flow", DefaultConfig())
	owner := ""
	fields := map[string]string{}
	for _, node := range testutil.AllNodes(t, t.Context(), graph) {
		if filepath.Base(node.FilePath) != "NestedField.cs" {
			continue
		}
		if node.Kind == basetypes.KindMethod && node.Name == "Read" {
			owner = node.ID
		}
		if node.Kind == basetypes.KindField && (node.Name == "Next" || node.Name == "Value") {
			fields[node.Name] = node.ID
		}
	}
	if owner == "" || fields["Next"] == "" || fields["Value"] == "" {
		t.Fatalf("owner=%q fields=%v", owner, fields)
	}
	seen := map[string]bool{}
	for _, edge := range testutil.AllEdges(t, t.Context(), graph) {
		if filepath.Base(edge.SourceFile) == "NestedField.cs" && edge.Kind == basetypes.EdgeReads && edge.From == owner && edge.Line == 3 {
			seen[edge.To] = true
		}
	}
	if !seen[fields["Next"]] || !seen[fields["Value"]] || len(seen) != 2 {
		t.Fatalf("indexed reads=%v, want both fields", seen)
	}
}
