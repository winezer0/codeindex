package indexer_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_sqlite"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/internal/testfixture"
	"github.com/winezer0/codeindex/resolver/calltarget"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/modelutils/lexical"
)

// lexicalCalls asserts each marked source occurrence independently of implementation facts.
func lexicalCalls(t *testing.T, store graph_store.ContextGraphWriter, source string) string {
	t.Helper()
	expected := map[int]string{}
	columns := map[int]int{}
	for row, line := range strings.Split(source, "\n") {
		if _, state, ok := strings.Cut(line, "// lexical:"); ok {
			expected[row+1] = strings.TrimSpace(state)
			columns[row+1] = strings.Index(line, "len(") + 1
		}
	}
	edges, err := graph_store.ReadAllEdgesStrict(t.Context(), store)
	require.NoError(t, err)
	var snapshot []string
	for _, edge := range edges {
		want, marked := expected[edge.Line]
		if !marked || edge.Kind != basetypes.EdgeCalls || filepath.Base(edge.SourceFile) != "caller.go" {
			continue
		}
		target := basetypes.ToNodeFromID(edge.To)
		if target.Name != "len" {
			continue
		}
		require.Equal(t, columns[edge.Line], edge.SourceCol, "call line %d", edge.Line)
		if want == basetypes.LexicalAbsent {
			require.Equal(t, basetypes.SystemLayerBuiltin, target.SystemLayer, "line %d: %#v", edge.Line, edge)
			require.Equal(t, basetypes.ResolutionResolved, edge.ResolutionState)
			require.Equal(t, basetypes.OriginASTResolved, edge.Origin)
			require.NotZero(t, edge.ResolutionEvidence&basetypes.EvidenceSystemCatalog)
		} else {
			require.True(t, basetypes.IsUnresolvedTarget(edge.To), "line %d: %#v", edge.Line, edge)
			require.Equal(t, basetypes.SystemLayerNone, target.SystemLayer)
			require.Equal(t, basetypes.ResolutionUnresolved, edge.ResolutionState)
			require.Equal(t, basetypes.OriginASTInferredFallback, edge.Origin)
			require.Equal(t, want, edge.Meta[basetypes.MetaLexicalState])
			require.Equal(t, true, edge.Meta[basetypes.MetaBuiltinShadowed])
			require.Zero(t, edge.ResolutionEvidence&basetypes.EvidenceSystemCatalog)
		}
		wire, err := json.Marshal(edge)
		require.NoError(t, err)
		snapshot = append(snapshot, string(wire))
		delete(expected, edge.Line)
	}
	require.Empty(t, expected, "each marked call must be emitted exactly once")
	sort.Strings(snapshot)
	return strings.Join(snapshot, "\n")
}

// TestGoLexicalBindingMatrix keeps block and initializer correctness enabled in short mode.
func TestGoLexicalBindingMatrix(t *testing.T) {
	root, err := testfixture.Path("others/builtin-binding/go-lexical")
	require.NoError(t, err)
	source, err := os.ReadFile(filepath.Join(root, "caller.go"))
	require.NoError(t, err)
	var baseline string
	for _, backend := range []string{"memory", "sqlite"} {
		t.Run(backend, func(t *testing.T) {
			store := bindingMatrixStore(t, backend)
			idx := bindingMatrixIndexer(t, store)
			result, err := idx.IndexCtx(t.Context(), root)
			require.NoError(t, err)
			require.Empty(t, result.FailedFiles)
			before := lexicalCalls(t, store, string(source))
			if baseline == "" {
				baseline = before
			}
			require.Equal(t, baseline, before)
			for round := 0; round < 2; round++ {
				_, err := calltarget.New(store).ResolveAllResult(t.Context())
				require.NoError(t, err)
				require.Equal(t, before, lexicalCalls(t, store, string(source)))
			}
			result, err = idx.ReindexFilesContext(t.Context(), root, []string{"caller.go"})
			require.NoError(t, err)
			require.Empty(t, result.FailedFiles)
			require.Equal(t, before, lexicalCalls(t, store, string(source)))
			assertLexicalFileFacts(t, store)
		})
	}
}

// assertLexicalFileFacts checks persisted file snapshots instead of transient parser output.
func assertLexicalFileFacts(t *testing.T, store graph_store.ContextGraphWriter) {
	t.Helper()
	nodes, err := graph_store.ReadAllNodesStrict(t.Context(), store)
	require.NoError(t, err)
	for _, node := range nodes {
		if node.Kind != basetypes.KindFile || node.Language != basetypes.LanguageGo {
			continue
		}
		index, err := lexical.Decode(node)
		require.NoError(t, err)
		require.NotNil(t, index)
		_, complete := index.FileBindings()
		require.True(t, complete)
	}
}

// TestGoLexicalPackageMutations verifies unchanged callers when package declarations change.
func TestGoLexicalPackageMutations(t *testing.T) {
	for _, backend := range []string{"memory", "sqlite"} {
		t.Run(backend, func(t *testing.T) {
			fixture, err := testfixture.Path("others/builtin-binding/go-lexical-package")
			require.NoError(t, err)
			root := t.TempDir()
			require.NoError(t, os.CopyFS(root, os.DirFS(fixture)))
			source, err := os.ReadFile(filepath.Join(root, "caller.go"))
			require.NoError(t, err)
			store := bindingMatrixStore(t, backend)
			idx := bindingMatrixIndexer(t, store)
			result, err := idx.IndexCtx(t.Context(), root)
			require.NoError(t, err)
			require.Empty(t, result.FailedFiles)
			for _, stage := range []struct{ name, decl, state string }{
				{"initial", "package lexicalpackage\nvar size = 0\n", basetypes.LexicalAbsent},
				{"shadowed", "package lexicalpackage\nvar len = 0\n", basetypes.LexicalBound},
				{"restored", "package lexicalpackage\nvar size = 0\n", basetypes.LexicalAbsent},
				{"shadowed again", "package lexicalpackage\nvar len = 0\n", basetypes.LexicalBound},
				{"deleted", "", basetypes.LexicalAbsent},
				{"restored after deletion", "package lexicalpackage\nvar len = 0\n", basetypes.LexicalBound},
			} {
				t.Run(stage.name, func(t *testing.T) {
					if stage.decl == "" {
						require.NoError(t, os.Remove(filepath.Join(root, "local.go")))
					} else {
						require.NoError(t, os.WriteFile(filepath.Join(root, "local.go"), []byte(stage.decl), 0600))
					}
					result, err := idx.ReindexFilesContext(t.Context(), root, []string{"local.go"})
					require.NoError(t, err)
					require.Empty(t, result.FailedFiles)
					marked := strings.Replace(string(source), "lexical:absent", "lexical:"+stage.state, 1)
					actual := lexicalCalls(t, store, marked)
					fresh := bindingMatrixStore(t, backend)
					full := bindingMatrixIndexer(t, fresh)
					result, err = full.IndexCtx(t.Context(), root)
					require.NoError(t, err)
					require.Empty(t, result.FailedFiles)
					require.Equal(t, lexicalCalls(t, fresh, marked), actual)
				})
			}
		})
	}
}

// TestGoLexicalBlockMutations compares edited lexical boundaries with fresh full graphs.
func TestGoLexicalBlockMutations(t *testing.T) {
	for _, backend := range []string{"memory", "sqlite"} {
		t.Run(backend, func(t *testing.T) {
			fixture, err := testfixture.Path("others/builtin-binding/go-lexical")
			require.NoError(t, err)
			root := t.TempDir()
			require.NoError(t, os.CopyFS(root, os.DirFS(fixture)))
			path := filepath.Join(root, "caller.go")
			bytes, err := os.ReadFile(path)
			require.NoError(t, err)
			original := strings.ReplaceAll(string(bytes), "\r\n", "\n")
			require.NoError(t, os.WriteFile(path, []byte(original), 0600))
			old := "len := 0\n\t\t_ = len\n\t\tlen(\"x\") // lexical:bound"
			renamed := strings.Replace(original, old, "size := 0\n\t\t_ = size\n\t\tlen(\"x\") // lexical:absent", 1)
			moved := strings.Replace(original, old, "len := 0\n\t\t_ = len\n\t}\n\t{\n\t\tlen(\"x\") // lexical:absent", 1)
			require.NotEqual(t, original, renamed)
			require.NotEqual(t, original, moved)
			store := bindingMatrixStore(t, backend)
			idx := bindingMatrixIndexer(t, store)
			result, err := idx.IndexCtx(t.Context(), root)
			require.NoError(t, err)
			require.Empty(t, result.FailedFiles)
			for _, stage := range []struct{ name, source string }{{"initial", original}, {"renamed", renamed}, {"restored", original}, {"moved to sibling block", moved}, {"restored again", original}} {
				t.Run(stage.name, func(t *testing.T) {
					require.NoError(t, os.WriteFile(path, []byte(stage.source), 0600))
					result, err := idx.ReindexFilesContext(t.Context(), root, []string{"caller.go"})
					require.NoError(t, err)
					require.Empty(t, result.FailedFiles)
					actual := lexicalCalls(t, store, stage.source)
					fresh := bindingMatrixStore(t, backend)
					full := bindingMatrixIndexer(t, fresh)
					result, err = full.IndexCtx(t.Context(), root)
					require.NoError(t, err)
					require.Empty(t, result.FailedFiles)
					require.Equal(t, lexicalCalls(t, fresh, stage.source), actual)
				})
			}
		})
	}
}

// TestGoLexicalSnapshotsSurviveCloneAndReopen checks the graph lifecycle boundaries.
func TestGoLexicalSnapshotsSurviveCloneAndReopen(t *testing.T) {
	root, err := testfixture.Path("others/builtin-binding/go-lexical")
	require.NoError(t, err)
	source, err := os.ReadFile(filepath.Join(root, "caller.go"))
	require.NoError(t, err)
	t.Run("memory clone", func(t *testing.T) {
		store := graph_memory.New()
		idx := bindingMatrixIndexer(t, store)
		result, err := idx.IndexCtx(t.Context(), root)
		require.NoError(t, err)
		require.Empty(t, result.FailedFiles)
		clone, err := store.CloneContext(t.Context())
		require.NoError(t, err)
		require.Equal(t, lexicalCalls(t, store, string(source)), lexicalCalls(t, clone, string(source)))
		assertLexicalFileFacts(t, clone)
	})
	t.Run("sqlite reopen", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "lexical.sqlite")
		var before string
		func() {
			store, err := graph_sqlite.Open(path)
			require.NoError(t, err)
			defer func() { require.NoError(t, store.Close()) }()
			idx := bindingMatrixIndexer(t, store)
			result, err := idx.IndexCtx(t.Context(), root)
			require.NoError(t, err)
			require.Empty(t, result.FailedFiles)
			before = lexicalCalls(t, store, string(source))
		}()
		reopened, err := graph_sqlite.Open(path)
		require.NoError(t, err)
		defer func() { require.NoError(t, reopened.Close()) }()
		assertLexicalFileFacts(t, reopened)
		_, err = calltarget.New(reopened).ResolveAllResult(t.Context())
		require.NoError(t, err)
		require.Equal(t, before, lexicalCalls(t, reopened, string(source)))
	})
}
