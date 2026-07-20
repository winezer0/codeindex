package tsaliaslink

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/precontext/tsalias"
	"github.com/winezer0/parser/basetypes"
)

func TestResolveRewritesAliasImportEdge(t *testing.T) {
	root := t.TempDir()
	writeTestFile(t, root, "tsconfig.json", `{"compilerOptions":{"baseUrl":".","paths":{"@/*":["src/*"]}}}`)
	writeTestFile(t, root, "src/lib/helper.ts", "export const helper = 1\n")

	g := graph_memory.New()
	g.AddNode(&basetypes.Node{ID: "src/main.ts", Kind: basetypes.KindFile, FilePath: "src/main.ts"})
	g.AddNode(&basetypes.Node{ID: "src/lib/helper.ts", Kind: basetypes.KindFile, FilePath: "src/lib/helper.ts"})
	g.AddNode(&basetypes.Node{ID: "src/main.ts::main", Kind: basetypes.KindFunction, FilePath: "src/main.ts"})
	g.AddEdge(&basetypes.Edge{
		From:       "src/main.ts::main",
		To:         "UNRS::import:@/lib/helper",
		Kind:       basetypes.EdgeImports,
		SourceFile: "src/main.ts",
	})

	count := Resolve(Input{Graph: g, Cache: tsalias.New(), RootPath: root})
	if count != 1 {
		t.Fatalf("resolved count = %d, want 1", count)
	}
	edges := g.GetOutEdges("src/main.ts::main")
	if len(edges) != 1 || edges[0].To != "src/lib/helper.ts" {
		t.Fatalf("edge target = %+v, want src/lib/helper.ts", edges)
	}
}

func writeTestFile(t *testing.T, root, relPath, content string) {
	t.Helper()
	fullPath := filepath.Join(root, filepath.FromSlash(relPath))
	if err := os.MkdirAll(filepath.Dir(fullPath), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(fullPath, []byte(content), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
}
