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
	"github.com/winezer0/codeindex/resolver/calltarget"
	"github.com/winezer0/parser/basetypes"
)

// csharpGlobalGraph asserts cross-file uncertainty and returns all normalized graph records.
func csharpGlobalGraph(t *testing.T, store graph_store.ContextGraphWriter, blocked bool) string {
	t.Helper()
	nodes, err := graph_store.ReadAllNodesStrict(t.Context(), store)
	require.NoError(t, err)
	edges, err := graph_store.ReadAllEdgesStrict(t.Context(), store)
	require.NoError(t, err)
	markers, calls := 0, 0
	var wire []string
	hit := ""
	for _, node := range nodes {
		if node.Meta[basetypes.MetaGlobalLexicalBoundary] == true {
			markers++
		}
		if node.Kind == basetypes.KindMethod && node.Name == "Hit" {
			hit = node.ID
		}
		data, err := json.Marshal(node)
		require.NoError(t, err)
		wire = append(wire, "node:"+string(data))
	}
	require.NotEmpty(t, hit)
	require.Equal(t, blocked, markers == 1)
	for _, edge := range edges {
		data, err := json.Marshal(edge)
		require.NoError(t, err)
		wire = append(wire, "edge:"+string(data))
		if blocked && edge.Kind == basetypes.EdgeArgOf && filepath.Base(edge.SourceFile) == "Caller.cs" {
			require.True(t, basetypes.IsUnresolvedTarget(edge.To), "unknown call cannot confirm a callee parameter")
		}
		if edge.Kind == basetypes.EdgeReturnsTo && edge.Meta[basetypes.MetaReturnsToCall] == true && filepath.Base(edge.SourceFile) == "Caller.cs" {
			if blocked {
				require.Equal(t, edge.Meta[basetypes.MetaCallerCallable], edge.From, "unknown call retains its caller placeholder")
			} else {
				require.Equal(t, hit, edge.From)
			}
		}
		if edge.Kind != basetypes.EdgeCalls || filepath.Base(edge.SourceFile) != "Caller.cs" {
			continue
		}
		calls++
		if blocked {
			require.True(t, basetypes.IsUnresolvedTarget(edge.To))
			require.Zero(t, edge.ResolutionEvidence&basetypes.EvidenceSystemCatalog)
		} else {
			require.Equal(t, hit, edge.To)
		}
	}
	require.Equal(t, 1, calls)
	sort.Strings(wire)
	return strings.Join(wire, "\n")
}

// TestCSharpGlobalBoundaryLifecycle verifies scope-wide invalidation when the marker file changes.
func TestCSharpGlobalBoundaryLifecycle(t *testing.T) {
	fixture, err := filepath.Abs("../../vulndemo/others/builtin-binding/csharp/global-boundary")
	require.NoError(t, err)
	root := t.TempDir()
	require.NoError(t, os.CopyFS(root, os.DirFS(fixture)))
	path := filepath.Join(root, "Global.cs")
	original, err := os.ReadFile(path)
	require.NoError(t, err)
	var baseline string
	for _, backend := range []string{"memory", "sqlite"} {
		t.Run(backend, func(t *testing.T) {
			store := bindingMatrixStore(t, backend)
			idx := bindingMatrixIndexer(t, store)
			result, err := idx.IndexCtx(t.Context(), root)
			require.NoError(t, err)
			require.Empty(t, result.FailedFiles)
			before := csharpGlobalGraph(t, store, true)
			if baseline == "" {
				baseline = before
			}
			require.Equal(t, sha256.Sum256([]byte(baseline)), sha256.Sum256([]byte(before)))
			for _, blocked := range []bool{false, true} {
				if blocked {
					require.NoError(t, os.WriteFile(path, original, 0600))
				} else {
					require.NoError(t, os.Remove(path))
				}
				_, err = idx.ReindexFilesContext(t.Context(), root, []string{"Global.cs"})
				require.NoError(t, err)
				want := csharpGlobalGraph(t, store, blocked)
				for range 2 {
					_, err = calltarget.New(store).ResolveAllResult(t.Context())
					require.NoError(t, err)
					actual := csharpGlobalGraph(t, store, blocked)
					require.Equal(t, sha256.Sum256([]byte(want)), sha256.Sum256([]byte(actual)))
				}
			}
			after := csharpGlobalGraph(t, store, true)
			require.Equal(t, sha256.Sum256([]byte(before)), sha256.Sum256([]byte(after)))
		})
	}
}
