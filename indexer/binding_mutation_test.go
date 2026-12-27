package indexer_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/internal/testfixture"
	"github.com/winezer0/parser/basetypes"
)

// TestBindingDeclarationMutations keeps source-edit invalidation in the core semantic gate.
func TestBindingDeclarationMutations(t *testing.T) {
	for _, name := range []string{"go-grouped", "kotlin-ambiguous"} {
		for _, backend := range []string{"memory", "sqlite"} {
			t.Run(name+"/"+backend, func(t *testing.T) { runBindingMutations(t, name, backend) })
		}
	}
}

// runBindingMutations compares edited declaration indexing with a fresh graph at every stage.
func runBindingMutations(t *testing.T, name, backend string) {
	t.Helper()
	fixtureRoot, err := testfixture.Path("others/builtin-binding/" + name)
	require.NoError(t, err)
	root := t.TempDir()
	require.NoError(t, os.CopyFS(root, os.DirFS(fixtureRoot)))
	var original bindingMatrixCase
	for _, fixture := range bindingMatrixCases() {
		if fixture.name == name {
			original = fixture
		}
	}
	file := "local.go"
	if name == "kotlin-ambiguous" {
		file = "Local.kt"
	}
	declaration := filepath.Join(root, file)
	source, err := os.ReadFile(declaration)
	require.NoError(t, err)
	edited := strings.Replace(string(source), "a, b string", "a string", 1)
	unique := original
	unique.file, unique.line = file, 3
	if name == "kotlin-ambiguous" {
		edited = strings.SplitAfter(string(source), "\n")[0]
		unique.line = 1
	}
	unique.origin, unique.state = basetypes.OriginASTResolved, basetypes.ResolutionResolved
	unique.excluded, unique.candidates = false, nil
	store := bindingMatrixStore(t, backend)
	idx := bindingMatrixIndexer(t, store)
	result, err := idx.IndexCtx(t.Context(), root)
	require.NoError(t, err)
	require.Empty(t, result.FailedFiles)
	for _, stage := range []struct {
		name, source string
		expected     bindingMatrixCase
	}{
		{"initial", string(source), original},
		{"unique", edited, unique},
		{"restored", string(source), original},
		{"unique-again", edited, unique},
	} {
		t.Run(stage.name, func(t *testing.T) {
			require.NoError(t, os.WriteFile(declaration, []byte(stage.source), 0600))
			result, err := idx.ReindexFilesContext(t.Context(), root, []string{file})
			require.NoError(t, err)
			require.Empty(t, result.FailedFiles)
			actual, _ := assertBindingMatrix(t, store, stage.expected)
			fresh := graph_memory.New()
			full := bindingMatrixIndexer(t, fresh)
			result, err = full.IndexCtx(t.Context(), root)
			require.NoError(t, err)
			require.Empty(t, result.FailedFiles)
			expected, _ := assertBindingMatrix(t, fresh, stage.expected)
			require.Equal(t, expected, actual, "incremental declarations must match a fresh full index")
		})
	}
}
