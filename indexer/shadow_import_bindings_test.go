package indexer

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_sqlite"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/precontext"
	"github.com/winezer0/parser/basetypes"
	"go.uber.org/zap"
)

func TestDrainShadowPersistsImportBindings(t *testing.T) {
	disk, err := graph_sqlite.Open(filepath.Join(t.TempDir(), "graph.sqlite"))
	require.NoError(t, err)
	defer disk.Close()

	shadow := graph_memory.New()
	binding := graph_store.ImportBinding{
		RepoPrefix:       "repo",
		ProjectID:        "project",
		FilePath:         "main.go",
		Language:         basetypes.LanguageGo,
		ImportPath:       "example.com/lib",
		LocalName:        "lib",
		ImportedName:     "lib",
		StartLine:        3,
		StartCol:         2,
		BindingKind:      basetypes.ImportBindingKindGoDefault,
		ResolutionSource: basetypes.ImportBindingSourceParserHeuristic,
	}
	require.NoError(t, shadow.ReplaceImportBindingsContext(context.Background(), "repo", "main.go", []graph_store.ImportBinding{binding}))
	shadow.AddNodeContext(context.Background(), &basetypes.Node{
		ID: "main.go", Kind: basetypes.KindFile, Name: "main.go", FilePath: "main.go", RepoPrefix: "repo",
	})

	idx := &Indexer{
		prectx: &precontext.Context{Repo: precontext.RepoContext{RepoPrefix: "repo"}},
		logger: zap.NewNop(),
	}
	result := shadowSwapResult{active: true, shadow: shadow, disk: disk, shadowLoader: disk}
	require.NoError(t, idx.drainShadow(context.Background(), &result))

	got, err := disk.ListImportBindingsContext(context.Background(), "repo", "project", "main.go")
	require.NoError(t, err)
	require.Equal(t, []graph_store.ImportBinding{binding}, got)
}
