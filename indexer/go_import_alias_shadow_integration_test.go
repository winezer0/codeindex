package indexer_test

import (
	"path/filepath"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/parser/basetypes"
)

func TestGoShadowedImportCallStaysLocalAfterIndexing(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "go-flow", DefaultConfig())
	for _, edge := range testutil.AllEdges(t, t.Context(), graph) {
		if edge == nil || filepath.Base(edge.SourceFile) != "ImportAliasShadow.go" || edge.Kind != basetypes.EdgeCalls || edge.Line != 6 {
			continue
		}
		owner := testutil.Node(t, t.Context(), graph, edge.From)
		target := basetypes.ToNodeFromID(edge.To)
		if owner.Name != "inspectImportAlias" || target.Name != "Println" || target.NodeKind != basetypes.KindMethod || target.PkgName != "" || target.IsResolved {
			t.Fatalf("indexed shadow call owner=%#v target=%#v", owner, target)
		}
		if edge.Meta[basetypes.MetaReceiver] != "fmt" || edge.Meta[basetypes.MetaImportPath] != nil || edge.SourceCol != 2 {
			t.Fatalf("indexed shadow call metadata=%#v source_col=%d", edge.Meta, edge.SourceCol)
		}
		return
	}
	t.Fatal("missing indexed shadowed fmt.Println call")
}
