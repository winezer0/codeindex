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

// TestNameOnlyCandidateStopsLocally preserves hypotheses without multiplying upstream call paths.
func TestNameOnlyCandidateStopsLocally(t *testing.T) {
	for _, backend := range []string{"memory", "sqlite"} {
		for _, language := range []string{basetypes.LanguageGo, basetypes.LanguageJava, basetypes.LanguagePython, basetypes.LanguageTypeScript} {
			for _, test := range []struct {
				name                string
				supports            []basetypes.CandidateSupport
				prefer, pair, local bool
			}{
				{name: "name-only", supports: []basetypes.CandidateSupport{{MatchType: basetypes.CandidateMatchMethodNameArity, Reason: basetypes.ResolverReasonUnresolvedTarget, ResolutionEvidence: basetypes.EvidenceHeuristic}}, prefer: true, local: true},
				{name: "typed-support", supports: []basetypes.CandidateSupport{{MatchType: basetypes.CandidateMatchReceiverType, Reason: basetypes.ResolverReasonUnresolvedTarget, ResolutionEvidence: basetypes.EvidenceReceiverType}}, prefer: true},
				{name: "other-support", supports: []basetypes.CandidateSupport{{MatchType: basetypes.CandidateMatchWorkspace, Reason: basetypes.ResolverReasonUnresolvedTarget}}, prefer: true},
				{name: "ordinary-query", supports: []basetypes.CandidateSupport{{MatchType: basetypes.CandidateMatchName, Reason: basetypes.ResolverReasonUnresolvedTarget}}},
				{name: "explicit-pair", supports: []basetypes.CandidateSupport{{MatchType: basetypes.CandidateMatchName, Reason: basetypes.ResolverReasonUnresolvedTarget}}, prefer: true, pair: true},
			} {
				t.Run(backend+"/"+language+"/"+test.name, func(t *testing.T) {
					scopeID, err := scope.BuildScopeID("workspace", "repo", ".")
					require.NoError(t, err)
					var store graph_store.ContextGraphWriter = graph_memory.New()
					if backend == "sqlite" {
						db, err := graph_sqlite.Open(filepath.Join(t.TempDir(), "boundary.sqlite"))
						require.NoError(t, err)
						t.Cleanup(func() { require.NoError(t, db.Close()) })
						require.NoError(t, db.SetRepoIndexStateContext(t.Context(), graph_store.RepoIndexState{
							ScopeID: scopeID, WorkspaceID: "workspace", RepoPrefix: "repo", ProjectID: ".", AnalysisContractSnapshot: analysiscontract.ContractSnapshot(),
						}))
						store = db
					}
					nodes := []*basetypes.Node{
						{Name: "entry", Kind: basetypes.KindFunction, Language: language},
						{Name: "caller", Kind: basetypes.KindFunction, Language: language},
						{Name: "operation", Kind: basetypes.KindMethod, Language: language},
					}
					for _, node := range nodes {
						node.ScopeID, node.WorkspaceID, node.RepoPrefix, node.ProjectID = scopeID, "workspace", "repo", "."
						node.InitNodeID()
					}
					unknown := (basetypes.ToNode{NodeKind: basetypes.KindMethod, Name: "operation", Language: language, ScopeID: scopeID}).ToNodeID()
					edge := &basetypes.Edge{From: nodes[1].ID, To: unknown, Kind: basetypes.EdgeCalls, Origin: basetypes.OriginASTInferred,
						SourceFile: "source", Line: 4, SourceCol: 2, Meta: map[string]any{basetypes.MetaCandidateEvidence: []basetypes.CandidateEvidence{{CandidateID: nodes[2].ID, Supports: test.supports}}}}
					require.NoError(t, store.AddBatchContext(t.Context(), nodes, []*basetypes.Edge{
						{From: nodes[0].ID, To: nodes[1].ID, Kind: basetypes.EdgeCalls, Origin: basetypes.OriginASTResolved}, edge,
					}))
					engine, err := NewEngine(t.Context(), store)
					require.NoError(t, err)
					request := QueryRequest{Starts: []string{nodes[2].ID}, Direction: querypolicy.DirectionReverse,
						Policy: Policy{Profile: basetypes.FlowCall, PreferBoundaryPaths: test.prefer, IncludePotentialCandidates: true,
							BoundaryNodeIDs: []string{nodes[0].ID}, Budget: Budget{MaxPaths: 8, MaxDepth: 8}}}
					if test.pair {
						request.Targets = []string{nodes[0].ID}
					}
					result, err := engine.QueryContext(t.Context(), request)
					require.NoError(t, err)
					require.Len(t, result.Paths, 1)
					require.False(t, result.Truncated)
					want := []string{nodes[0].ID, nodes[1].ID, nodes[2].ID}
					if test.local {
						want = want[1:]
					}
					require.Equal(t, want, result.Paths[0].Nodes)
					var identityGaps int
					for _, gap := range result.Gaps {
						if gap.Code == analysiscontract.GapCandidateIdentityUnproven {
							identityGaps++
							require.False(t, gap.Truncated)
						}
					}
					if test.local {
						require.Equal(t, 1, identityGaps)
					} else {
						require.Zero(t, identityGaps)
					}
					require.Equal(t, unknown, edge.To)
					persisted, err := store.GetOutEdgesContext(t.Context(), nodes[1].ID)
					require.NoError(t, err)
					require.Len(t, persisted, 1)
					require.Equal(t, unknown, persisted[0].To)
					require.NotContains(t, persisted[0].Meta, basetypes.MetaQueryCandidateBranch)
				})
			}
		}
	}
}

// TestNameOnlyCandidateBoundaryEvidence keeps absent, mixed and stronger support out of weak-only classification.
func TestNameOnlyCandidateBoundaryEvidence(t *testing.T) {
	for _, test := range []struct {
		name string
		edge *basetypes.Edge
		want bool
	}{
		{name: "nil"},
		{name: "unprojected", edge: &basetypes.Edge{}},
		{name: "missing-evidence", edge: &basetypes.Edge{Meta: map[string]any{basetypes.MetaQueryCandidateBranch: true}}},
		{name: "empty-support", edge: candidateBoundaryTestEdge(nil)},
		{name: "name", edge: candidateBoundaryTestEdge([]basetypes.CandidateSupport{{MatchType: basetypes.CandidateMatchName, Reason: basetypes.ResolverReasonUnresolvedTarget}}), want: true},
		{name: "explicit-name", edge: candidateBoundaryTestEdge([]basetypes.CandidateSupport{{MatchType: basetypes.CandidateMatchName, Reason: basetypes.ResolverReasonUnresolvedTarget, ResolutionEvidence: basetypes.EvidenceExplicitImport}})},
		{name: "mixed", edge: candidateBoundaryTestEdge([]basetypes.CandidateSupport{{MatchType: basetypes.CandidateMatchName, Reason: basetypes.ResolverReasonUnresolvedTarget}, {MatchType: basetypes.CandidateMatchReceiverType, Reason: basetypes.ResolverReasonUnresolvedTarget}})},
	} {
		t.Run(test.name, func(t *testing.T) { require.Equal(t, test.want, nameOnlyCandidateBoundary(test.edge)) })
	}
}

// candidateBoundaryTestEdge builds isolated query evidence without a source fixture.
func candidateBoundaryTestEdge(supports []basetypes.CandidateSupport) *basetypes.Edge {
	return &basetypes.Edge{Meta: map[string]any{
		basetypes.MetaQueryCandidateBranch: true,
		basetypes.MetaCandidateEvidence:    []basetypes.CandidateEvidence{{CandidateID: "candidate", Supports: supports}},
	}}
}
