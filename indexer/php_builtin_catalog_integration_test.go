package indexer_test

import (
	"testing"

	"github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/parser/basetypes"
)

// TestIndexPHPHTMLSpecialCharsResolvesBuiltin verifies PHP builtin catalog resolution through Phase 1–3.
func TestIndexPHPHTMLSpecialCharsResolvesBuiltin(t *testing.T) {
	t.Run("global_function", func(t *testing.T) {
		fixture := NewRepoFixture().AddFile("main.php", `<?php
function render($value) {
    return htmlspecialchars($value);
}
`)
		graph, _, _ := IndexFixture(t, fixture, DefaultConfig())

		var targetID string
		for _, node := range testutil.AllNodes(t, t.Context(), graph) {
			if node != nil && node.Kind == basetypes.KindFunction && node.Name == "htmlspecialchars" {
				targetID = node.ID
				break
			}
		}
		if targetID == "" {
			t.Fatal("expected persisted htmlspecialchars builtin node")
		}

		for _, edge := range testutil.AllEdges(t, t.Context(), graph) {
			if edge != nil && edge.Kind == basetypes.EdgeCalls && edge.To == targetID && edge.Line == 3 {
				if edge.Origin != basetypes.OriginASTResolved {
					t.Fatalf("htmlspecialchars call origin = %q, want %q", edge.Origin, basetypes.OriginASTResolved)
				}
				return
			}
		}
		t.Fatal("expected render to call the resolved htmlspecialchars builtin at line 3")
	})
}
