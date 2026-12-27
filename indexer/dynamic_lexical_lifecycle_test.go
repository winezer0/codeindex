package indexer_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/internal/testfixture"
	"github.com/winezer0/parser/basetypes"
)

// dynamicScopeEdits changes binding ownership and initialization while retaining independent markers.
func dynamicScopeEdits(source, language string) []string {
	if language == basetypes.LanguagePython {
		redirected := strings.Replace(source, "nonlocal len\n        len([])  # lexical:unknown", "global len\n        len([])  # lexical:absent", 1)
		moved := strings.Replace(source, "    len([])  # lexical:uninitialized\n    len = 0\n", "    len = 0\n    len([])  # lexical:bound\n", 1)
		return []string{redirected, source, moved, source, redirected, source}
	}
	hoisted := strings.Replace(source, "parseInt('1'); // lexical:uninitialized\n  let parseInt = 0;", "parseInt('1'); // lexical:bound\n  var parseInt = 0;", 1)
	removed := strings.Replace(source, "  let parseInt = 0;", "", 1)
	start := strings.Index(removed, "function lexical()")
	end := strings.Index(removed[start:], "\n}") + start
	body := strings.ReplaceAll(removed[start:end], "lexical:uninitialized", "lexical:absent")
	body = strings.ReplaceAll(body, "lexical:bound", "lexical:absent")
	removed = removed[:start] + body + removed[end:]
	return []string{hoisted, source, removed, source, hoisted, source}
}

// TestDynamicLexicalScopeEdits compares real scope edits and deletion/restoration with full indexing.
func TestDynamicLexicalScopeEdits(t *testing.T) {
	for _, fixture := range dynamicLexicalFixtures() {
		for _, backend := range []string{"memory", "sqlite"} {
			t.Run(fixture.language+"/"+backend, func(t *testing.T) {
				original, err := testfixture.Path("others/builtin-binding/" + fixture.language + "-lexical")
				require.NoError(t, err)
				root := t.TempDir()
				require.NoError(t, os.CopyFS(root, os.DirFS(original)))
				path := filepath.Join(root, fixture.file)
				source, err := os.ReadFile(path)
				require.NoError(t, err)
				store := bindingMatrixStore(t, backend)
				idx := bindingMatrixIndexer(t, store)
				result, err := idx.IndexCtx(t.Context(), root)
				require.NoError(t, err)
				require.Empty(t, result.FailedFiles)
				baseline := dynamicLexicalCalls(t, store, fixture, string(source))
				for _, edited := range dynamicScopeEdits(string(source), fixture.language) {
					require.NoError(t, os.WriteFile(path, []byte(edited), 0600))
					result, err = idx.ReindexFilesContext(t.Context(), root, []string{fixture.file})
					require.NoError(t, err)
					require.Empty(t, result.FailedFiles)
					fresh := bindingMatrixStore(t, backend)
					full, err := bindingMatrixIndexer(t, fresh).IndexCtx(t.Context(), root)
					require.NoError(t, err)
					require.Empty(t, full.FailedFiles)
					require.Equal(t, dynamicLexicalCalls(t, fresh, fixture, edited), dynamicLexicalCalls(t, store, fixture, edited))
				}
				require.Equal(t, baseline, dynamicLexicalCalls(t, store, fixture, string(source)))
				require.NoError(t, os.Remove(path))
				_, err = idx.ReindexFilesContext(t.Context(), root, []string{fixture.file})
				require.NoError(t, err)
				edges, err := graph_store.ReadAllEdgesStrict(t.Context(), store)
				require.NoError(t, err)
				for _, edge := range edges {
					require.NotEqual(t, fixture.file, filepath.Base(edge.SourceFile))
				}
				require.NoError(t, os.WriteFile(path, source, 0600))
				result, err = idx.ReindexFilesContext(t.Context(), root, []string{fixture.file})
				require.NoError(t, err)
				require.Empty(t, result.FailedFiles)
				require.Equal(t, baseline, dynamicLexicalCalls(t, store, fixture, string(source)))
			})
		}
	}
}
