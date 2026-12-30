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

func rustLexicalGraph(t *testing.T, store graph_store.ContextGraphWriter, edited bool) [32]byte {
	t.Helper()
	nodes, err := graph_store.ReadAllNodesStrict(t.Context(), store)
	require.NoError(t, err)
	edges, err := graph_store.ReadAllEdgesStrict(t.Context(), store)
	require.NoError(t, err)
	declarations := map[string]string{}
	var wire []string
	files, checked, generic, shadowed := 0, 0, 0, 0
	for _, node := range nodes {
		if node.Kind == basetypes.KindMethod && node.Name == "hit" && filepath.Base(node.FilePath) == "types.rs" {
			declarations[node.TypeName] = node.ID
		}
		if node.Kind == basetypes.KindFile && node.Language == basetypes.LanguageRust {
			index, err := lexical.Decode(node)
			require.NoError(t, err)
			require.NotNil(t, index)
			files++
		}
		data, err := json.Marshal(node)
		require.NoError(t, err)
		wire = append(wire, "node:"+string(data))
	}
	require.Equal(t, 7, files)
	require.Len(t, declarations, 2)
	expected := map[int]string{4: "Alpha", 7: "Beta", 9: "Alpha"}
	if edited {
		expected[7] = "Alpha"
	}
	for _, edge := range edges {
		data, err := json.Marshal(edge)
		require.NoError(t, err)
		wire = append(wire, "edge:"+string(data))
		if edge.Kind != basetypes.EdgeCalls {
			continue
		}
		name := basetypes.ToNodeFromID(edge.To).Name
		switch filepath.Base(edge.SourceFile) {
		case "caller.rs":
			if name != "hit" {
				continue
			}
			require.Equal(t, declarations[expected[edge.Line]], edge.To, "receiver at line %d: %+v", edge.Line, edge.Meta)
			checked++
		case "generic.rs":
			if name != "hit" {
				continue
			}
			require.True(t, basetypes.IsUnresolvedTarget(edge.To), "generic receiver cannot confirm a concrete impl")
			generic++
		case "aliases.rs", "captures.rs":
			if name != "hit" {
				continue
			}
			require.Equal(t, declarations["Alpha"], edge.To, "%s: %+v", edge.SourceFile, edge.Meta)
			checked++
		case "shadow.rs":
			if edge.Line == 5 {
				target := basetypes.ToNodeFromID(edge.To)
				require.False(t, target.IsResolved && target.Name == "choose" && target.StartLine == 1, "local closure shadows function item")
				shadowed++
			}
		}
	}
	require.Equal(t, 5, checked)
	require.Equal(t, 1, generic)
	require.Equal(t, 1, shadowed)
	rustAssertCallFlow(t, edges)
	sort.Strings(wire)
	return sha256.Sum256([]byte(strings.Join(wire, "\n")))
}

func rustAssertCallFlow(t *testing.T, edges []*basetypes.Edge) {
	t.Helper()
	owners := map[string]string{}
	for _, edge := range edges {
		if edge.Kind == basetypes.EdgeParamOf {
			owners[edge.From] = edge.To
		}
	}
	checked := 0
	for _, flow := range edges {
		caller, _ := flow.Meta[basetypes.MetaCallerCallable].(string)
		if caller == "" || flow.SourceCol <= 0 {
			continue
		}
		for _, call := range edges {
			if call.Kind != basetypes.EdgeCalls || call.From != caller || call.SourceFile != flow.SourceFile || call.Line != flow.Line || call.SourceCol != flow.SourceCol {
				continue
			}
			if flow.Kind == basetypes.EdgeArgOf {
				if basetypes.IsUnresolvedTarget(call.To) {
					require.True(t, basetypes.IsUnresolvedTarget(flow.To), "unknown Rust call cannot confirm a parameter")
				} else if owner := owners[flow.To]; owner != "" {
					require.Equal(t, call.To, owner, "argument parameter belongs to structural call")
					if target := basetypes.ToNodeFromID(call.To); target.NodeKind == basetypes.KindMethod && target.Name == "hit" {
						parameter := basetypes.ToNodeFromID(flow.To)
						require.Equal(t, "input", parameter.Name, "explicit argument must skip self")
						require.EqualValues(t, 2, flow.Meta[basetypes.MetaArgIndex])
					}
				}
				checked++
			}
			if flow.Kind == basetypes.EdgeReturnsTo && flow.Meta[basetypes.MetaReturnsToCall] == true {
				want := call.To
				if basetypes.IsUnresolvedTarget(want) {
					want = caller
				}
				require.Equal(t, want, flow.From, "result belongs to structural call")
				checked++
			}
		}
	}
	require.GreaterOrEqual(t, checked, 3, "call projections must retain exact caller and source column")
}

func TestRustLexicalLifecycle(t *testing.T) {
	fixture, err := testfixture.Path("others/builtin-binding/rust/lifecycle")
	require.NoError(t, err)
	root := t.TempDir()
	require.NoError(t, os.CopyFS(root, os.DirFS(fixture)))
	path := filepath.Join(root, "caller.rs")
	original, err := os.ReadFile(path)
	require.NoError(t, err)
	edited := strings.Replace(string(original), "let client: Beta = Beta", "let client: Alpha = Alpha", 1)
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
			require.Empty(t, result.FailedFiles)
			before := rustLexicalGraph(t, store, false)
			if baseline == ([32]byte{}) {
				baseline = before
			}
			require.Equal(t, baseline, before)
			for _, stage := range []struct {
				source string
				edited bool
			}{{edited, true}, {string(original), false}} {
				require.NoError(t, os.WriteFile(path, []byte(stage.source), 0600))
				result, err = idx.ReindexFilesContext(t.Context(), root, []string{"caller.rs"})
				require.NoError(t, err)
				require.Empty(t, result.FailedFiles)
				fresh := bindingMatrixStore(t, backend)
				_, err = bindingMatrixIndexer(t, fresh).IndexCtx(t.Context(), root)
				require.NoError(t, err)
				want := rustLexicalGraph(t, fresh, stage.edited)
				require.Equal(t, want, rustLexicalGraph(t, store, stage.edited))
				for range 2 {
					_, err = calltarget.New(store).ResolveAllResult(t.Context())
					require.NoError(t, err)
					require.Equal(t, want, rustLexicalGraph(t, store, stage.edited))
				}
			}
			require.NoError(t, os.Remove(path))
			_, err = idx.ReindexFilesContext(t.Context(), root, []string{"caller.rs"})
			require.NoError(t, err)
			edges, err := graph_store.ReadAllEdgesStrict(t.Context(), store)
			require.NoError(t, err)
			for _, edge := range edges {
				require.NotEqual(t, "caller.rs", filepath.Base(edge.SourceFile))
			}
			require.NoError(t, os.WriteFile(path, original, 0600))
			_, err = idx.ReindexFilesContext(t.Context(), root, []string{"caller.rs"})
			require.NoError(t, err)
			require.Equal(t, before, rustLexicalGraph(t, store, false))
		})
	}
	assertLexicalReopenedGraph(t, root, baseline, rustLexicalGraph)
}
