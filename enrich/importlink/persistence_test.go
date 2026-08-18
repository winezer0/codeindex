package importlink

import (
	"context"
	"path/filepath"
	"testing"

	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"

	"github.com/winezer0/codeindex/graph/graph_sqlite"
	"github.com/winezer0/parser/basetypes"
)

func TestResolveFileImportsPersistsAmbiguousCandidates(t *testing.T) {
	ctx := context.Background()
	store, err := graph_sqlite.Open(filepath.Join(t.TempDir(), "imports.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	edge := &basetypes.Edge{
		From: "caller",
		To:   basetypes.ToNode{NodeKind: basetypes.KindImport, Name: "common", IsResolved: false}.ToNodeID(),
		Kind: basetypes.EdgeImports, SourceFile: "main.go",
	}
	if err := store.AddBatchContext(ctx, []*basetypes.Node{
		{ID: "a/common.go", Kind: basetypes.KindFile, Name: "common.go", FilePath: "a/common.go"},
		{ID: "b/common.go", Kind: basetypes.KindFile, Name: "common.go", FilePath: "b/common.go"},
	}, []*basetypes.Edge{edge}); err != nil {
		t.Fatal(err)
	}
	if count, err := ResolveFileImports(ctx, store); err != nil || count != 0 {
		t.Fatalf("ResolveFileImports = %d, %v", count, err)
	}
	got := graph_testutil.OutEdges(t, ctx, store, "caller")[0]
	if got.Meta[basetypes.MetaResolverReason] != basetypes.ResolverReasonAmbiguousFallback {
		t.Fatalf("persisted candidate meta = %#v", got.Meta)
	}
}
