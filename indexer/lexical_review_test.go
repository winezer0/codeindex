package indexer_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_sqlite"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/internal/testfixture"
	"github.com/winezer0/codeindex/resolver/calltarget"
	"github.com/winezer0/parser/basetypes"
)

// TestLexicalReviewPersistence retains review fixes as a core dual-store incremental gate.
func TestLexicalReviewPersistence(t *testing.T) {
	for _, fixture := range lexicalReviewFixtures() {
		var baseline string
		original, err := testfixture.Path("others/builtin-binding/" + fixture.language + "-lexical-review")
		require.NoError(t, err)
		root := t.TempDir()
		require.NoError(t, os.CopyFS(root, os.DirFS(original)))
		path := filepath.Join(root, fixture.file)
		source, err := os.ReadFile(path)
		require.NoError(t, err)
		source = []byte(strings.ReplaceAll(string(source), "\r\n", "\n"))
		require.NoError(t, os.WriteFile(path, source, 0600))
		for _, backend := range []string{"memory", "sqlite"} {
			t.Run(fixture.language+"/"+backend, func(t *testing.T) {
				store := bindingMatrixStore(t, backend)
				idx := bindingMatrixIndexer(t, store)
				result, err := idx.IndexCtx(t.Context(), root)
				require.NoError(t, err)
				require.Empty(t, result.FailedFiles)
				before := dynamicLexicalCalls(t, store, fixture, string(source))
				if baseline == "" {
					baseline = before
				}
				require.Equal(t, baseline, before)
				for _, edited := range lexicalReviewEdits(string(source), fixture.language) {
					require.NoError(t, os.WriteFile(path, []byte(edited), 0600))
					result, err = idx.ReindexFilesContext(t.Context(), root, []string{fixture.file})
					require.NoError(t, err)
					require.Empty(t, result.FailedFiles)
					fresh := bindingMatrixStore(t, backend)
					full, err := bindingMatrixIndexer(t, fresh).IndexCtx(t.Context(), root)
					require.NoError(t, err)
					require.Empty(t, full.FailedFiles)
					want := dynamicLexicalCalls(t, fresh, fixture, edited)
					require.Equal(t, want, dynamicLexicalCalls(t, store, fixture, edited))
					_, err = calltarget.New(store).ResolveAllResult(t.Context())
					require.NoError(t, err)
					require.Equal(t, want, dynamicLexicalCalls(t, store, fixture, edited))
				}
				require.Equal(t, before, dynamicLexicalCalls(t, store, fixture, string(source)))
				require.NoError(t, os.Remove(path))
				_, err = idx.ReindexFilesContext(t.Context(), root, []string{fixture.file})
				require.NoError(t, err)
				edges, err := graph_store.ReadAllEdgesStrict(t.Context(), store)
				require.NoError(t, err)
				for _, edge := range edges {
					require.NotEqual(t, fixture.file, filepath.Base(edge.SourceFile))
				}
				require.NoError(t, os.WriteFile(path, source, 0600))
				_, err = idx.ReindexFilesContext(t.Context(), root, []string{fixture.file})
				require.NoError(t, err)
				require.Equal(t, before, dynamicLexicalCalls(t, store, fixture, string(source)))
			})
		}
	}
}

// TestLexicalReviewLifecycle verifies detached memory and reopened SQLite write/environment facts.
func TestLexicalReviewLifecycle(t *testing.T) {
	for _, fixture := range lexicalReviewFixtures() {
		t.Run(fixture.language, func(t *testing.T) {
			root, err := testfixture.Path("others/builtin-binding/" + fixture.language + "-lexical-review")
			require.NoError(t, err)
			source, err := os.ReadFile(filepath.Join(root, fixture.file))
			require.NoError(t, err)
			memory := graph_memory.New()
			result, err := bindingMatrixIndexer(t, memory).IndexCtx(t.Context(), root)
			require.NoError(t, err)
			require.Empty(t, result.FailedFiles)
			before := dynamicLexicalCalls(t, memory, fixture, string(source))
			clone, err := memory.CloneContext(t.Context())
			require.NoError(t, err)
			_, err = calltarget.New(clone).ResolveAllResult(t.Context())
			require.NoError(t, err)
			require.Equal(t, before, dynamicLexicalCalls(t, clone, fixture, string(source)))
			path := filepath.Join(t.TempDir(), "review.sqlite")
			store, err := graph_sqlite.Open(path)
			require.NoError(t, err)
			result, err = bindingMatrixIndexer(t, store).IndexCtx(t.Context(), root)
			require.NoError(t, err)
			require.Empty(t, result.FailedFiles)
			require.Equal(t, before, dynamicLexicalCalls(t, store, fixture, string(source)))
			require.NoError(t, store.Close())
			reopened, err := graph_sqlite.Open(path)
			require.NoError(t, err)
			defer func() { require.NoError(t, reopened.Close()) }()
			_, err = calltarget.New(reopened).ResolveAllResult(t.Context())
			require.NoError(t, err)
			require.Equal(t, before, dynamicLexicalCalls(t, reopened, fixture, string(source)))
			files, err := graph_store.ReadNodesByKindStrict(t.Context(), reopened, basetypes.KindFile)
			require.NoError(t, err)
			for file := range files {
				require.Contains(t, file.Meta, basetypes.MetaLexicalSnapshot)
			}
		})
	}
}

// lexicalReviewFixtures includes independently staged language adapters in the shared lifecycle gate.
func lexicalReviewFixtures() []dynamicLexicalFixture {
	return append(dynamicLexicalFixtures(), dynamicLexicalFixture{"kotlin", "caller.kt", "println"})
}

// lexicalReviewEdits applies semantic changes with independently updated source-state markers.
func lexicalReviewEdits(source, language string) []string {
	if language == "kotlin" {
		edited := strings.Replace(source, "fun baseline()", "fun baseline(println: (String) -> Unit)", 1)
		edited = strings.Replace(edited, `println("builtin") // lexical:absent`, `println("builtin") // lexical:bound`, 1)
		return []string{edited, source}
	}
	if language == "python" {
		rebound := strings.Replace(source, "obj.len()", "len = replacement", 1)
		rebound = strings.Replace(rebound, "    global len\n", "", 1)
		rebound = strings.Replace(rebound, "lexical:absent", "lexical:bound", 1)
		return []string{rebound, source}
	}
	removed := strings.Replace(source, "(parseInt) = value => value;", "", 1)
	removed = strings.ReplaceAll(removed, "lexical:unknown", "lexical:absent")
	parameter := strings.Replace(source, "[parseInt('1')](parseInt)", "[key](parseInt = parseInt('1'))", 1)
	parameter = strings.Replace(parameter, "// lexical:absent\n};", "// lexical:uninitialized\n};", 1)
	static := strings.Replace(source, "  value = parseInt('1'); // lexical:unknown", "  static value = parseInt('1'); // lexical:absent", 1)
	global := strings.Replace(source, "(parseInt) = value => value;", "(globalThis.parseInt) = replacement;", 1)
	object := strings.Replace(source, "(parseInt) = value => value;", "(globalThis).parseInt = replacement;", 1)
	rest := strings.Replace(source, "(parseInt) = value => value;", "[...globalThis.parseInt] = values;", 1)
	readOnly := strings.Replace(removed, "parseInt('1'); // lexical:absent\n", "({value:other=globalThis.parseInt}=source);\nparseInt('1'); // lexical:absent\n", 1)
	return []string{removed, source, parameter, source, static, source, global, source, object, source, rest, source, readOnly, source}
}
