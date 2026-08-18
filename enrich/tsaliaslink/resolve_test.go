package tsaliaslink

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/precontext/tsalias"
	"github.com/winezer0/parser/basetypes"
)

func TestResolveRewritesAliasImportEdge(t *testing.T) {
	root := t.TempDir()
	writeTestFile(t, root, "tsconfig.json", `{"compilerOptions":{"baseUrl":".","paths":{"@/*":["src/*"]}}}`)
	writeTestFile(t, root, "src/lib/helper.ts", "export const helper = 1\n")

	g := graph_memory.New()
	g.AddNodeContext(context.Background(), &basetypes.Node{ID: "src/main.ts", Kind: basetypes.KindFile, FilePath: "src/main.ts"})
	g.AddNodeContext(context.Background(), &basetypes.Node{ID: "src/lib/helper.ts", Kind: basetypes.KindFile, FilePath: "src/lib/helper.ts"})
	g.AddNodeContext(context.Background(), &basetypes.Node{ID: "src/main.ts::main", Kind: basetypes.KindFunction, FilePath: "src/main.ts"})
	g.AddEdgeContext(context.Background(), &basetypes.Edge{
		From: "src/main.ts::main",
		To: basetypes.ToNode{
			NodeKind: basetypes.KindImport,
			Name:     "@/lib/helper",
			PkgName:  "@/lib/helper",
		}.ToNodeID(),
		Kind:       basetypes.EdgeImports,
		SourceFile: "src/main.ts",
	})

	count, err := Resolve(Input{Context: context.Background(), Graph: g, Cache: tsalias.New(), RootPath: root})
	if err != nil {
		t.Fatalf("resolve alias imports: %v", err)
	}
	if count != 1 {
		t.Fatalf("resolved count = %d, want 1", count)
	}
	edges := graph_testutil.OutEdges(t, context.Background(), g, "src/main.ts::main")
	if len(edges) != 1 || edges[0].To != "src/lib/helper.ts" {
		t.Fatalf("edge target = %+v, want src/lib/helper.ts", edges)
	}
}

func TestResolveRewritesCanonicalAliasImportEdges(t *testing.T) {
	tests := []struct {
		name string
		ext  string
	}{
		{name: "typescript", ext: ".ts"},
		{name: "tsx", ext: ".tsx"},
		{name: "javascript", ext: ".js"},
		{name: "jsx", ext: ".jsx"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := t.TempDir()
			writeTestFile(t, root, "tsconfig.json", `{"compilerOptions":{"baseUrl":".","paths":{"@/*":["src/*"]}}}`)
			relPath := "src/lib/helper" + tt.ext
			writeTestFile(t, root, relPath, "export const helper = 1\n")

			g := graph_memory.New()
			g.AddNodeContext(context.Background(), &basetypes.Node{ID: "src/main.ts", Kind: basetypes.KindFile, FilePath: "src/main.ts"})
			g.AddNodeContext(context.Background(), &basetypes.Node{ID: relPath, Kind: basetypes.KindFile, FilePath: relPath})
			g.AddNodeContext(context.Background(), &basetypes.Node{ID: "src/main.ts::main", Kind: basetypes.KindFunction, FilePath: "src/main.ts"})
			importPath := "@/lib/helper"
			target := basetypes.ToNode{
				NodeKind:   basetypes.KindImport,
				Name:       importPath,
				PkgName:    importPath,
				ImportType: basetypes.ImportTypeModule,
				Language:   basetypes.LanguageTypeScript,
			}
			g.AddEdgeContext(context.Background(), &basetypes.Edge{
				From:       "src/main.ts::main",
				To:         target.ToNodeID(),
				Kind:       basetypes.EdgeImports,
				SourceFile: "src/main.ts",
			})

			count, err := Resolve(Input{Context: context.Background(), Graph: g, Cache: tsalias.New(), RootPath: root})
			if err != nil {
				t.Fatalf("resolve alias imports: %v", err)
			}
			if count != 1 {
				t.Fatalf("resolved count = %d, want 1", count)
			}
			edges := graph_testutil.OutEdges(t, context.Background(), g, "src/main.ts::main")
			if len(edges) != 1 || edges[0].To != relPath {
				t.Fatalf("edge target = %+v, want %s", edges, relPath)
			}
		})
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
