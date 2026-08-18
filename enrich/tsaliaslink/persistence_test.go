package tsaliaslink

import (
	"context"
	"path/filepath"
	"testing"

	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"

	"github.com/winezer0/codeindex/graph/graph_sqlite"
	"github.com/winezer0/codeindex/precontext/tsalias"
	"github.com/winezer0/parser/basetypes"
)

func TestResolvePersistsAliasAttributesWithTargetRewrite(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	writeTestFile(t, root, "tsconfig.json", `{"compilerOptions":{"baseUrl":".","paths":{"@/*":["src/*"]}}}`)
	writeTestFile(t, root, "src/lib/helper.ts", "export const helper = 1\n")
	store, err := graph_sqlite.Open(filepath.Join(root, "alias.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	if err := store.AddBatchContext(ctx, []*basetypes.Node{
		{ID: "src/main.ts", Kind: basetypes.KindFile, FilePath: "src/main.ts"},
		{ID: "src/lib/helper.ts", Kind: basetypes.KindFile, FilePath: "src/lib/helper.ts"},
		{ID: "caller", Kind: basetypes.KindFunction, FilePath: "src/main.ts"},
	}, []*basetypes.Edge{{
		From: "caller",
		To:   basetypes.ToNode{NodeKind: basetypes.KindImport, Name: "@/lib/helper", PkgName: "@/lib/helper"}.ToNodeID(),
		Kind: basetypes.EdgeImports, SourceFile: "src/main.ts",
	}}); err != nil {
		t.Fatal(err)
	}
	if count, err := Resolve(Input{Context: ctx, Graph: store, Cache: tsalias.New(), RootPath: root}); err != nil || count != 1 {
		t.Fatalf("Resolve = %d, %v", count, err)
	}
	got := graph_testutil.OutEdges(t, ctx, store, "caller")[0]
	if got.To != "src/lib/helper.ts" || got.Confidence != 0.9 || got.Origin != basetypes.OriginASTResolved {
		t.Fatalf("persisted alias edge = %#v", got)
	}
}
