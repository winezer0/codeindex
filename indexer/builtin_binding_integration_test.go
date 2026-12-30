package indexer_test

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_sqlite"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/codeindex/indexer"
	"github.com/winezer0/codeindex/internal/testfixture"
	"github.com/winezer0/parser/basetypes"
)

// TestBuiltinBindingSurvivesIncremental is a core target-identity regression for both backends.
func TestBuiltinBindingSurvivesIncremental(t *testing.T) {
	for _, fixture := range []struct {
		name, symbol, declaration string
		unresolved                bool
	}{
		{"kotlin-local", "run", "Local.kt", false},
		{"go-local", "len", "local.go", false},
		{"kotlin-unknown", "run", "", true},
		{"kotlin-member", "let", "Caller.kt", false},
		{"go-arity", "len", "local.go", true},
		{"go-callable", "len", "", true},
	} {
		for _, backend := range []string{"memory", "sqlite"} {
			t.Run(fixture.name+"/"+backend, func(t *testing.T) {
				root, err := testfixture.Path("others/builtin-binding/" + fixture.name)
				require.NoError(t, err)
				var store graph_store.ContextGraphWriter = graph_memory.New()
				if backend == "sqlite" {
					db, err := graph_sqlite.Open(filepath.Join(t.TempDir(), "index.sqlite"))
					require.NoError(t, err)
					t.Cleanup(func() { require.NoError(t, db.Close()) })
					store = db
				}
				config := indexer.DefaultConfig()
				config.CrashIsolation, config.EnableLSP, config.EnableSemanticPhase = false, false, false
				config.MaxWorkers = 1
				idx, err := indexer.New(store, indexer.NewRegistry(), config, nil)
				require.NoError(t, err)
				t.Cleanup(func() { require.NoError(t, idx.Close()) })
				result, err := idx.IndexCtx(t.Context(), root)
				require.NoError(t, err)
				require.Empty(t, result.FailedFiles)
				before := builtinBindingCall(t, store, fixture.symbol, fixture.declaration, fixture.unresolved)
				file := fixture.declaration
				if file == "" {
					file = "Caller.kt"
					if fixture.name == "go-callable" {
						file = "caller.go"
					}
				}
				_, err = idx.ReindexFilesContext(t.Context(), root, []string{file})
				require.NoError(t, err)
				after := builtinBindingCall(t, store, fixture.symbol, fixture.declaration, fixture.unresolved)
				require.Equal(t, before.To, after.To)
				require.Equal(t, before.Origin, after.Origin)
				require.Equal(t, before.ResolutionState, after.ResolutionState)
			})
		}
	}
}

// builtinBindingCall asserts the complete target identity rather than an edge count.
func builtinBindingCall(t *testing.T, store graph_store.ContextGraphWriter, symbol, declaration string, unresolved bool) *basetypes.Edge {
	t.Helper()
	nodes := map[string]*basetypes.Node{}
	for _, node := range testutil.AllNodes(t, t.Context(), store) {
		nodes[node.ID] = node
	}
	var matches []*basetypes.Edge
	for _, edge := range testutil.AllEdges(t, t.Context(), store) {
		caller := nodes[edge.From]
		target := basetypes.ToNodeFromID(edge.To)
		if edge.Kind == basetypes.EdgeCalls && caller != nil && caller.Name == "Caller" && (target.Name == symbol || target.Method == symbol) {
			matches = append(matches, edge)
		}
	}
	require.Len(t, matches, 1, "callsite must retain exactly one authoritative edge")
	for _, edge := range matches {
		caller := nodes[edge.From]
		target := basetypes.ToNodeFromID(edge.To)
		if edge.Kind != basetypes.EdgeCalls || caller == nil || caller.Name != "Caller" || target.Name != symbol && target.Method != symbol {
			continue
		}
		if unresolved {
			require.True(t, basetypes.IsUnresolvedTarget(edge.To), "%#v", edge)
			require.Equal(t, basetypes.SystemLayerNone, target.SystemLayer)
			if declaration != "" {
				require.Equal(t, true, edge.Meta[basetypes.MetaBuiltinShadowed])
				exclusions, err := basetypes.DecodeCandidateExclusions(edge.Meta[basetypes.MetaCandidateExclusions])
				require.NoError(t, err)
				require.NotEmpty(t, exclusions)
				require.Equal(t, basetypes.CandidateExclusionArityConflict, exclusions[0].Reason)
				require.Equal(t, declaration, filepath.Base(nodes[exclusions[0].CandidateID].FilePath))
			}
			return edge
		}
		require.NotNil(t, nodes[edge.To])
		require.Equal(t, declaration, filepath.Base(nodes[edge.To].FilePath))
		wantKind := basetypes.KindFunction
		if symbol == "let" {
			wantKind = basetypes.KindMethod
			require.Equal(t, "Alpha", nodes[edge.To].TypeName)
		}
		require.Equal(t, wantKind, nodes[edge.To].Kind)
		require.Equal(t, symbol, nodes[edge.To].Name)
		require.Equal(t, basetypes.SystemLayerNone, nodes[edge.To].SystemLayer)
		require.Equal(t, basetypes.OriginASTResolved, edge.Origin)
		require.Equal(t, basetypes.ResolutionResolved, edge.ResolutionState)
		require.NotContains(t, edge.Meta, basetypes.MetaSynthetic)
		return edge
	}
	t.Fatalf("missing Caller -> %s call", symbol)
	return nil
}
