package traverse

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/analysiscontract"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_sqlite"
	"github.com/winezer0/codeindex/graph/graph_store"
	querypolicy "github.com/winezer0/codeindex/graph/graphquery/policy"
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/parser/basetypes"
)

// TestCandidateProjectionRejectsImpossibleTargets preserves valid peers and the stored unresolved main edge.
func TestCandidateProjectionRejectsImpossibleTargets(t *testing.T) {
	for _, backend := range []string{"memory", "sqlite"} {
		for _, language := range []string{basetypes.LanguagePython, basetypes.LanguageJavaScript, basetypes.LanguageGo} {
			t.Run(backend+"/"+language, func(t *testing.T) {
				scopeID, err := scope.BuildScopeID("workspace", "repo", ".")
				require.NoError(t, err)
				var store graph_store.ContextGraphWriter = graph_memory.New()
				if backend == "sqlite" {
					db, err := graph_sqlite.Open(filepath.Join(t.TempDir(), "identity.sqlite"))
					require.NoError(t, err)
					t.Cleanup(func() { require.NoError(t, db.Close()) })
					require.NoError(t, db.SetRepoIndexStateContext(t.Context(), graph_store.RepoIndexState{ScopeID: scopeID, WorkspaceID: "workspace", RepoPrefix: "repo", ProjectID: ".", AnalysisContractSnapshot: analysiscontract.ContractSnapshot()}))
					store = db
				}
				nodes := []*basetypes.Node{{Name: "caller", Kind: basetypes.KindFunction, Language: language}, {Name: "good", Kind: basetypes.KindFunction, Language: language}, {Name: "bad", Kind: basetypes.KindMethod, Language: basetypes.LanguageGo}}
				relation := basetypes.EdgeCalls
				if language == basetypes.LanguageGo {
					relation, nodes[1].Kind = basetypes.EdgeInstantiates, basetypes.KindType
				}
				for _, node := range nodes {
					node.ScopeID, node.WorkspaceID, node.RepoPrefix, node.ProjectID = scopeID, "workspace", "repo", "."
					node.InitNodeID()
				}
				unknown := (basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "unknown", Language: language, ScopeID: scopeID}).ToNodeID()
				supports := []basetypes.CandidateSupport{{MatchType: basetypes.CandidateMatchName, Reason: basetypes.ResolverReasonUnresolvedTarget}}
				edge := &basetypes.Edge{From: nodes[0].ID, To: unknown, Kind: relation, Origin: basetypes.OriginASTInferred,
					Meta: map[string]any{basetypes.MetaCandidateEvidence: []basetypes.CandidateEvidence{{CandidateID: nodes[1].ID, Supports: supports}, {CandidateID: nodes[2].ID, Supports: supports}}}}
				require.NoError(t, store.AddBatchContext(t.Context(), nodes, []*basetypes.Edge{edge}))
				engine, err := NewEngine(t.Context(), store)
				require.NoError(t, err)
				for _, direction := range []Direction{querypolicy.DirectionForward, querypolicy.DirectionReverse} {
					request := QueryRequest{Starts: []string{nodes[0].ID}, Targets: []string{nodes[1].ID, nodes[2].ID}, Direction: direction,
						Policy: Policy{Profile: basetypes.FlowCall, IncludePotentialCandidates: true, Budget: Budget{MaxPaths: 8, MaxDepth: 4}}}
					if direction == querypolicy.DirectionReverse {
						request.Starts, request.Targets = request.Targets, request.Starts
					}
					result, err := engine.QueryContext(t.Context(), request)
					require.NoError(t, err)
					require.Len(t, result.Paths, 1)
					require.Equal(t, []string{nodes[0].ID, nodes[1].ID}, result.Paths[0].Nodes)
				}
				stored, err := store.GetOutEdgesContext(t.Context(), nodes[0].ID)
				require.NoError(t, err)
				require.Len(t, stored, 1)
				require.Equal(t, unknown, stored[0].To)
				require.NotContains(t, stored[0].Meta, basetypes.MetaQueryCandidateBranch)
			})
		}
	}
}
