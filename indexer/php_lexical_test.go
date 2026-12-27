package indexer_test

import (
	"crypto/sha256"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/internal/testfixture"
	"github.com/winezer0/codeindex/resolver/calltarget"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/modelutils/lexical"
)

// phpLexicalGraph verifies independent source identities before comparing complete graphs.
func phpLexicalGraph(t *testing.T, store graph_store.ContextGraphWriter, edited bool) [32]byte {
	t.Helper()
	nodes, err := graph_store.ReadAllNodesStrict(t.Context(), store)
	require.NoError(t, err)
	edges, err := graph_store.ReadAllEdgesStrict(t.Context(), store)
	require.NoError(t, err)
	methods, functions := map[string]string{}, map[string]string{}
	var records []string
	files := 0
	for _, node := range nodes {
		if node.Kind == basetypes.KindFile && node.Language == basetypes.LanguagePHP {
			index, err := lexical.Decode(node)
			require.NoError(t, err)
			require.NotNil(t, index)
			files++
		}
		if node.Kind == basetypes.KindMethod && node.Name == "hit" {
			methods[filepath.Base(node.FilePath)] = node.ID
		}
		if node.Kind == basetypes.KindFunction {
			functions[strings.ToLower(node.QualName)] = node.ID
		}
		wire, err := json.Marshal(node)
		require.NoError(t, err)
		records = append(records, "node:"+string(wire))
	}
	require.Equal(t, 7, files)
	require.Len(t, methods, 2)
	checked := 0
	for _, edge := range edges {
		wire, err := json.Marshal(edge)
		require.NoError(t, err)
		records = append(records, "edge:"+string(wire))
		if edge.Kind != basetypes.EdgeCalls {
			continue
		}
		target := basetypes.ToNodeFromID(edge.To)
		file := filepath.Base(edge.SourceFile)
		var want string
		switch {
		case file == "caller.php" && target.Name == "hit":
			want = methods["Alpha.php"]
			if edited {
				want = methods["Beta.php"]
			}
		case (file == "captures.php" || file == "aliases.php") && target.Name == "hit":
			want = methods["Alpha.php"]
		case file == "functions.php" && strings.EqualFold(target.Name, "strlen"):
			want = functions["demo\\strlen"]
			if edge.Line == 8 {
				want = functions["other\\strlen"]
			}
			require.NotEmpty(t, want, "each namespace must retain its independent function declaration")
		case file == "shadow.php" && edge.Line == 6:
			want = functions["demo\\choose"]
		case file == "shadow.php" && edge.Line == 7:
			require.Equal(t, basetypes.KindClosure, target.NodeKind, "variable call selects its direct initializer")
			checked++
		case file == "aliases.php" && edge.Line == 6 && (target.Name == "pick" || target.Name == "choose"):
			want = functions["demo\\choose"]
		}
		if want != "" {
			require.Equal(t, want, edge.To, "%s:%d %+v", file, edge.Line, edge.Meta)
			checked++
		}
	}
	require.Equal(t, 10, checked)
	assertLexicalCallFlow(t, edges)
	sort.Strings(records)
	return sha256.Sum256([]byte(strings.Join(records, "\n")))
}

// TestPHPLexicalLifecycle preserves complete graph parity through source changes in both stores.
func TestPHPLexicalLifecycle(t *testing.T) {
	fixture, err := testfixture.Path("others/builtin-binding/php/lifecycle")
	require.NoError(t, err)
	root := t.TempDir()
	require.NoError(t, os.CopyFS(root, os.DirFS(fixture)))
	path := filepath.Join(root, "caller.php")
	original, err := os.ReadFile(path)
	require.NoError(t, err)
	edited := strings.Replace(string(original), "new Client()", "new Beta()", 1)
	require.NotEqual(t, string(original), edited)
	var baseline [32]byte
	for _, backend := range []string{"memory", "sqlite"} {
		t.Run(backend, func(t *testing.T) {
			require.NoError(t, os.WriteFile(path, original, 0600))
			t.Cleanup(func() { require.NoError(t, os.WriteFile(path, original, 0600)) })
			store := bindingMatrixStore(t, backend)
			idx := bindingMatrixIndexer(t, store)
			result, err := idx.IndexCtx(t.Context(), root)
			require.NoError(t, err)
			require.Empty(t, result.FailedFiles, "%+v", result.Errors)
			before := phpLexicalGraph(t, store, false)
			if baseline == ([32]byte{}) {
				baseline = before
			}
			require.Equal(t, baseline, before)
			for _, stage := range []struct {
				source string
				edited bool
			}{{edited, true}, {string(original), false}} {
				require.NoError(t, os.WriteFile(path, []byte(stage.source), 0600))
				_, err = idx.ReindexFilesContext(t.Context(), root, []string{"caller.php"})
				require.NoError(t, err)
				fresh := bindingMatrixStore(t, backend)
				_, err = bindingMatrixIndexer(t, fresh).IndexCtx(t.Context(), root)
				require.NoError(t, err)
				want := phpLexicalGraph(t, fresh, stage.edited)
				require.Equal(t, want, phpLexicalGraph(t, store, stage.edited))
				for range 2 {
					_, err = calltarget.New(store).ResolveAllResult(t.Context())
					require.NoError(t, err)
					require.Equal(t, want, phpLexicalGraph(t, store, stage.edited))
				}
			}
			require.NoError(t, os.Remove(path))
			_, err = idx.ReindexFilesContext(t.Context(), root, []string{"caller.php"})
			require.NoError(t, err)
			edges, err := graph_store.ReadAllEdgesStrict(t.Context(), store)
			require.NoError(t, err)
			for _, edge := range edges {
				require.NotEqual(t, "caller.php", filepath.Base(edge.SourceFile))
			}
			require.NoError(t, os.WriteFile(path, original, 0600))
			_, err = idx.ReindexFilesContext(t.Context(), root, []string{"caller.php"})
			require.NoError(t, err)
			require.Equal(t, before, phpLexicalGraph(t, store, false))
		})
	}
	if !t.Failed() {
		assertLexicalReopenedGraph(t, root, baseline, phpLexicalGraph)
	}
}
