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
	"github.com/winezer0/parser/basetypes"
)

// TestDynamicCallsWithoutReturnAnnotations preserves actual calls and rejects unrelated foreign targets.
func TestDynamicCallsWithoutReturnAnnotations(t *testing.T) {
	root, err := testfixture.Path("others/dynamic-call-identity")
	require.NoError(t, err)
	for _, backend := range []string{"memory", "sqlite"} {
		t.Run(backend, func(t *testing.T) {
			var store graph_store.ContextGraphWriter = graph_memory.New()
			database := filepath.Join(t.TempDir(), "dynamic.sqlite")
			if backend == "sqlite" {
				db, err := graph_sqlite.Open(database)
				require.NoError(t, err)
				t.Cleanup(func() { require.NoError(t, db.Close()) })
				store = db
			}
			idx := bindingMatrixIndexer(t, store)
			result, err := idx.IndexCtx(t.Context(), root)
			require.NoError(t, err)
			require.Empty(t, result.FailedFiles)
			for _, phase := range []string{"initial", "incremental"} {
				if phase == "incremental" {
					result, err = idx.ReindexFilesContext(t.Context(), root, []string{"caller.py", "caller.js"})
					require.NoError(t, err)
					require.Empty(t, result.FailedFiles)
				}
				assertDynamicCallIdentities(t, store, root)
			}
			if backend == "sqlite" {
				require.NoError(t, idx.Close())
				require.NoError(t, store.(*graph_sqlite.Store).Close())
				db, err := graph_sqlite.OpenReadOnlyValidated(database)
				require.NoError(t, err)
				t.Cleanup(func() { require.NoError(t, db.Close()) })
				assertDynamicCallIdentities(t, db, root)
			}
		})
	}
}

// assertDynamicCallIdentities verifies every marked real source call, including unused and absent return values.
func assertDynamicCallIdentities(t *testing.T, store graph_store.ContextGraphWriter, root string) {
	t.Helper()
	nodes, err := graph_store.ReadAllNodesStrict(t.Context(), store)
	require.NoError(t, err)
	byID := make(map[string]*basetypes.Node)
	for _, node := range nodes {
		byID[node.ID] = node
	}
	edges, err := graph_store.ReadAllEdgesStrict(t.Context(), store)
	require.NoError(t, err)
	var literals []*basetypes.Edge
	for _, edge := range edges {
		caller := byID[edge.From]
		if caller == nil || caller.Name != "Build" || edge.Kind != basetypes.EdgeInstantiates {
			continue
		}
		literals = append(literals, edge)
		target := basetypes.ToNodeFromID(edge.To)
		require.Equal(t, "Drift", target.Name)
		require.Equal(t, basetypes.KindType, target.NodeKind)
		candidates, err := basetypes.DecodeCandidateEvidence(edge.Meta[basetypes.MetaCandidateEvidence])
		require.NoError(t, err)
		for _, candidate := range candidates {
			require.Equal(t, basetypes.KindType, byID[candidate.CandidateID].Kind)
		}
	}
	require.Len(t, literals, 1, "struct initialization must remain present")
	for file, language := range map[string]string{"caller.py": basetypes.LanguagePython, "caller.js": basetypes.LanguageJavaScript} {
		source, err := os.ReadFile(filepath.Join(root, file))
		require.NoError(t, err)
		for row, line := range strings.Split(string(source), "\n") {
			_, name, marked := strings.Cut(line, "call:")
			if !marked {
				continue
			}
			name = strings.TrimSpace(name)
			var selected []*basetypes.Edge
			for _, edge := range edges {
				if edge.Kind != basetypes.EdgeCalls || filepath.Base(edge.SourceFile) != file || edge.Line != row+1 {
					continue
				}
				target := basetypes.ToNodeFromID(edge.To)
				if target.Name != name && target.Method != name && !(name == "systemText" && target.NodeKind == basetypes.KindClosure) {
					continue
				}
				selected = append(selected, edge)
				require.Equal(t, language, target.Language, "%s:%d %s", file, row+1, name)
				candidates, err := basetypes.DecodeCandidateEvidence(edge.Meta[basetypes.MetaCandidateEvidence])
				require.NoError(t, err)
				for _, candidate := range candidates {
					node := byID[candidate.CandidateID]
					require.NotNil(t, node)
					require.Equal(t, language, node.Language)
				}
				if name == "side_effect" || name == "sideEffect" || name == "factory" {
					require.True(t, target.IsResolved, "directly declared functions require exact source binding")
					require.Equal(t, file, filepath.Base(target.FilePath))
				}
				if name == "systemText" {
					require.Equal(t, basetypes.KindClosure, target.NodeKind)
					require.Equal(t, file, filepath.Base(target.FilePath))
					if !target.IsResolved {
						require.NotEmpty(t, candidates, "the actual local closure must survive conservative candidate handling")
					}
				}
				if name == "perform" {
					require.False(t, target.IsResolved, "unknown and branch-dependent receivers cannot select an arbitrary concrete method")
				}
			}
			require.Len(t, selected, 1, "%s:%d %s", file, row+1, name)
		}
	}
}
