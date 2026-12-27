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

type dynamicLexicalFixture struct{ language, file, symbol string }

// dynamicLexicalFixtures enumerates the three adapters sharing persisted query semantics.
func dynamicLexicalFixtures() []dynamicLexicalFixture {
	return []dynamicLexicalFixture{{"python", "caller.py", "len"}, {"javascript", "caller.js", "parseInt"}, {"typescript", "caller.ts", "parseInt"}}
}

// dynamicLexicalCalls checks source-state oracles and persisted resolver decisions together.
func dynamicLexicalCalls(t *testing.T, store graph_store.ContextGraphWriter, fixture dynamicLexicalFixture, source string) string {
	t.Helper()
	nodes, err := graph_store.ReadAllNodesStrict(t.Context(), store)
	require.NoError(t, err)
	var query *lexical.Index
	for _, node := range nodes {
		if node.Kind == basetypes.KindFile && filepath.Base(node.FilePath) == fixture.file {
			query, err = lexical.Decode(node)
			require.NoError(t, err)
		}
	}
	require.NotNil(t, query)
	expected := map[int]string{}
	for row, line := range strings.Split(source, "\n") {
		_, state, marked := strings.Cut(line, "lexical:")
		if !marked {
			continue
		}
		expected[row+1] = strings.TrimSpace(state)
		want, _, _ := strings.Cut(strings.TrimSpace(state), ":")
		got := query.Lookup(fixture.symbol, basetypes.LexicalPosition{Line: row + 1, Column: strings.Index(line, fixture.symbol+"(") + 1})
		require.Equal(t, want, got.State, "line %d", row+1)
	}
	edges, err := graph_store.ReadAllEdgesStrict(t.Context(), store)
	require.NoError(t, err)
	var snapshot []string
	for _, edge := range edges {
		want, marked := expected[edge.Line]
		if !marked || edge.Kind != basetypes.EdgeCalls || filepath.Base(edge.SourceFile) != fixture.file {
			continue
		}
		target := basetypes.ToNodeFromID(edge.To)
		if target.Name != fixture.symbol {
			continue
		}
		state, kind, _ := strings.Cut(want, ":")
		if state == basetypes.LexicalAbsent {
			require.Equal(t, basetypes.SystemLayerBuiltin, target.SystemLayer, "line %d: %#v", edge.Line, edge)
			require.True(t, target.IsResolved)
			require.NotZero(t, edge.ResolutionEvidence&basetypes.EvidenceSystemCatalog)
		} else if kind == basetypes.LexicalFunction {
			require.True(t, target.IsResolved, "line %d: %#v", edge.Line, edge)
			require.Equal(t, basetypes.SystemLayerNone, target.SystemLayer)
			require.Equal(t, fixture.file, filepath.Base(target.FilePath))
		} else {
			require.False(t, target.IsResolved, "line %d: %#v", edge.Line, edge)
			require.Equal(t, basetypes.SystemLayerNone, target.SystemLayer)
			require.Equal(t, state, edge.Meta[basetypes.MetaLexicalState])
			require.Zero(t, edge.ResolutionEvidence&basetypes.EvidenceSystemCatalog)
		}
		wire, err := json.Marshal(edge)
		require.NoError(t, err)
		snapshot = append(snapshot, string(wire))
		delete(expected, edge.Line)
	}
	require.Empty(t, expected, "every marked call must have an independent graph decision")
	sort.Strings(snapshot)
	return strings.Join(snapshot, "\n")
}

// TestDynamicLexicalBindingMatrix is a deterministic core semantic gate retained in short mode.
func TestDynamicLexicalBindingMatrix(t *testing.T) {
	for _, fixture := range dynamicLexicalFixtures() {
		t.Run(fixture.language, func(t *testing.T) {
			root, err := testfixture.Path("others/builtin-binding/" + fixture.language + "-lexical")
			require.NoError(t, err)
			source, err := os.ReadFile(filepath.Join(root, fixture.file))
			require.NoError(t, err)
			var baseline string
			for _, backend := range []string{"memory", "sqlite"} {
				t.Run(backend, func(t *testing.T) {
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
					for round := 0; round < 2; round++ {
						_, err := calltarget.New(store).ResolveAllResult(t.Context())
						require.NoError(t, err)
						require.Equal(t, before, dynamicLexicalCalls(t, store, fixture, string(source)))
					}
					result, err = idx.ReindexFilesContext(t.Context(), root, []string{fixture.file})
					require.NoError(t, err)
					require.Empty(t, result.FailedFiles)
					require.Equal(t, before, dynamicLexicalCalls(t, store, fixture, string(source)))
				})
			}
		})
	}
}

// TestDynamicLexicalMutations compares each real edit with a fresh full index.
func TestDynamicLexicalMutations(t *testing.T) {
	for _, fixture := range dynamicLexicalFixtures() {
		for _, backend := range []string{"memory", "sqlite"} {
			t.Run(fixture.language+"/"+backend, func(t *testing.T) {
				original, err := testfixture.Path("others/builtin-binding/" + fixture.language + "-lexical")
				require.NoError(t, err)
				root := t.TempDir()
				require.NoError(t, os.CopyFS(root, os.DirFS(original)))
				source, err := os.ReadFile(filepath.Join(root, fixture.file))
				require.NoError(t, err)
				store := bindingMatrixStore(t, backend)
				idx := bindingMatrixIndexer(t, store)
				result, err := idx.IndexCtx(t.Context(), root)
				require.NoError(t, err)
				require.Empty(t, result.FailedFiles)
				for _, shadowed := range []bool{true, false, true, false} {
					edited := string(source)
					if shadowed {
						edited = strings.Replace(edited, "size = 0", fixture.symbol+" = 0", 1)
						last := strings.LastIndex(edited, "lexical:absent")
						state := basetypes.LexicalBound
						if fixture.language == "python" {
							state = basetypes.LexicalUninitialized
						}
						// The TypeScript fixture has an additional erased declaration after mutation.
						if fixture.language == "typescript" {
							last = strings.LastIndex(edited[:last], "lexical:absent")
						}
						edited = edited[:last] + strings.Replace(edited[last:], "lexical:absent", "lexical:"+state, 1)
					}
					require.NoError(t, os.WriteFile(filepath.Join(root, fixture.file), []byte(edited), 0600))
					result, err = idx.ReindexFilesContext(t.Context(), root, []string{fixture.file})
					require.NoError(t, err)
					require.Empty(t, result.FailedFiles)
					actual := dynamicLexicalCalls(t, store, fixture, edited)
					fresh := bindingMatrixStore(t, backend)
					full := bindingMatrixIndexer(t, fresh)
					result, err = full.IndexCtx(t.Context(), root)
					require.NoError(t, err)
					require.Empty(t, result.FailedFiles)
					require.Equal(t, dynamicLexicalCalls(t, fresh, fixture, edited), actual)
				}
			})
		}
	}
}

// TestDynamicLexicalCloneAndReopen checks real storage lifecycle boundaries.
func TestDynamicLexicalCloneAndReopen(t *testing.T) {
	for _, fixture := range dynamicLexicalFixtures() {
		t.Run(fixture.language, func(t *testing.T) {
			root, err := testfixture.Path("others/builtin-binding/" + fixture.language + "-lexical")
			require.NoError(t, err)
			source, err := os.ReadFile(filepath.Join(root, fixture.file))
			require.NoError(t, err)
			t.Run("memory clone", func(t *testing.T) {
				store := graph_memory.New()
				idx := bindingMatrixIndexer(t, store)
				result, err := idx.IndexCtx(t.Context(), root)
				require.NoError(t, err)
				require.Empty(t, result.FailedFiles)
				before := dynamicLexicalCalls(t, store, fixture, string(source))
				clone, err := store.CloneContext(t.Context())
				require.NoError(t, err)
				_, err = calltarget.New(clone).ResolveAllResult(t.Context())
				require.NoError(t, err)
				require.Equal(t, before, dynamicLexicalCalls(t, clone, fixture, string(source)))
			})
			t.Run("sqlite reopen", func(t *testing.T) {
				path := filepath.Join(t.TempDir(), "lexical.sqlite")
				store, err := graph_sqlite.Open(path)
				require.NoError(t, err)
				idx := bindingMatrixIndexer(t, store)
				result, err := idx.IndexCtx(t.Context(), root)
				require.NoError(t, err)
				require.Empty(t, result.FailedFiles)
				before := dynamicLexicalCalls(t, store, fixture, string(source))
				require.NoError(t, store.Close())
				reopened, err := graph_sqlite.Open(path)
				require.NoError(t, err)
				defer func() { require.NoError(t, reopened.Close()) }()
				_, err = calltarget.New(reopened).ResolveAllResult(t.Context())
				require.NoError(t, err)
				require.Equal(t, before, dynamicLexicalCalls(t, reopened, fixture, string(source)))
			})
		})
	}
}
