package indexer_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/codeindex/indexer"
	"github.com/winezer0/codeindex/internal/testfixture"
	"github.com/winezer0/codeindex/resolver/argumentcompat"
	"github.com/winezer0/parser/basetypes"
)

// TestJavaOverloadFactsSurviveReopen checks the observed cross-file String/array ambiguity.
// This small native identity regression remains enabled in short mode.
func TestJavaOverloadFactsSurviveReopen(t *testing.T) {
	for _, backend := range []string{"memory", "sqlite"} {
		t.Run(backend, func(t *testing.T) {
			root, err := testfixture.Path("others/system-call-governance/java")
			require.NoError(t, err)
			store, reopen := callableParameterStore(t, backend)
			cfg := indexer.DefaultConfig()
			cfg.CrashIsolation, cfg.EnableSemanticPhase, cfg.EnableGoAnalysis = false, false, false
			cfg.MaxWorkers = 1
			idx, err := indexer.New(store, indexer.NewRegistry(), cfg, nil)
			require.NoError(t, err)
			indexed, err := idx.IndexCtx(t.Context(), root)
			require.NoError(t, err)
			require.Empty(t, indexed.FailedFiles)
			check := func() {
				nodes := graph_testutil.AllNodes(t, t.Context(), store)
				edges := graph_testutil.AllEdges(t, t.Context(), store)
				for _, tc := range []struct {
					owner, target, receiver string
					resolved                bool
				}{
					{"governOverload", "isEmpty", "LocalUtil", true}, {"governUnknownOverload", "isEmpty", "", false},
					{"governNullOverload", "isEmpty", "", false}, {"governVararg", "accept", "LocalUtil", true},
					{"governShadowCharacters", "toChars", "LocalCharacter", true}, {"governShadowIdentifier", "isJavaIdentifierPart", "LocalCharacter", true},
				} {
					var owner string
					for _, node := range nodes {
						if node.Name == tc.owner {
							owner = node.ID
						}
					}
					require.NotEmpty(t, owner)
					var calls []*basetypes.Edge
					for _, edge := range edges {
						if edge.From == owner && edge.Kind == basetypes.EdgeCalls && basetypes.ToNodeFromID(edge.To).Name == tc.target {
							calls = append(calls, edge)
						}
					}
					require.Len(t, calls, 1, tc.owner)
					require.Equal(t, tc.resolved, basetypes.IsResolvedTarget(calls[0].To), tc.owner)
					if tc.resolved {
						found := false
						for _, node := range nodes {
							if node.ID == calls[0].To {
								found = true
								require.Equal(t, tc.receiver, node.TypeName)
								require.NotEmpty(t, node.FilePath)
								require.Empty(t, node.Meta[basetypes.MetaCallableAvailability])
								if tc.owner == "governOverload" {
									require.Equal(t, []string{"String"}, argumentcompat.NodeTypes(node))
								}
							}
						}
						require.True(t, found, tc.owner)
					}
					if !tc.resolved {
						require.NotEmpty(t, calls[0].Meta[basetypes.MetaCandidateEvidence], tc.owner)
					}
				}
			}
			check()
			require.NoError(t, idx.Close())
			store = reopen()
			check()
		})
	}
}
