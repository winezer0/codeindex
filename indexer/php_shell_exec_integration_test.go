package indexer_test

import (
	"path/filepath"
	"runtime"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_sqlite"
	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/codeindex/indexer"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/tsmgr"
)

// TestIndexPHPShellExecCall checks that a built-in call survives Phase 1–3.
func TestIndexPHPShellExecCall(t *testing.T) {
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("resolve test path")
	}
	root := filepath.Join(filepath.Dir(file), "..", "..", "vulndemo", "easy", "php")
	graph, err := graph_sqlite.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = graph.Close() })
	registry := tsmgr.NewRegistry()
	registry.RegisterAll()
	idx, err := indexer.New(graph, registry, DefaultConfig(), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = idx.Close() })
	if _, err := idx.IndexCtx(t.Context(), root); err != nil {
		t.Fatal(err)
	}
	var callerID, targetID string
	for _, node := range graph_testutil.AllNodes(t, t.Context(), graph) {
		if node == nil {
			continue
		}
		if node.Kind == basetypes.KindMethod && node.Name == "exec" && node.TypeName == "VulnParent" {
			callerID = node.ID
		}
		if node.Kind == basetypes.KindFunction && node.Name == "shell_exec" {
			targetID = node.ID
		}
	}
	if callerID == "" || targetID == "" {
		t.Fatalf("persisted caller=%q shell_exec=%q", callerID, targetID)
	}
	for _, edge := range graph_testutil.AllEdges(t, t.Context(), graph) {
		if edge != nil && edge.Kind == basetypes.EdgeCalls && edge.From == callerID && edge.To == targetID && edge.Line == 7 {
			return
		}
	}
	t.Fatal("missing VulnParent.exec → shell_exec call at line 7")
}
