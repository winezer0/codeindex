package graph_sqlite_test

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/analysiscontract"
	"github.com/winezer0/codeindex/graph/graph_sqlite"
	"github.com/winezer0/codeindex/graph/graph_store"
	querypolicy "github.com/winezer0/codeindex/graph/graphquery/policy"
	"github.com/winezer0/codeindex/graph/graphquery/traverse"
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/parser/basetypes"
)

// unfilteredAdjacency keeps the original read capabilities while hiding only indexed adjacency selection.
type unfilteredAdjacency struct {
	graph_store.ContextReader
	graph_store.ContextMethodDispatchReader
	graph_store.ContextCandidateEdgeReader
	graph_store.ContextSnapshotIdentityReader
}

// TestProfileAdjacencyMatchesUnfilteredQueries compares complete evidence, scopes, gaps and budgets in both directions.
func TestProfileAdjacencyMatchesUnfilteredQueries(t *testing.T) {
	db, err := graph_sqlite.Open(":memory:")
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, db.Close()) })
	var nodes []*basetypes.Node
	for index, language := range []string{basetypes.LanguageGo, basetypes.LanguagePython, basetypes.LanguageJavaScript, ""} {
		repo := "repo"
		if index == 3 {
			repo = "other"
		}
		scopeID, err := scope.BuildScopeID("workspace", repo, ".")
		require.NoError(t, err)
		require.NoError(t, db.SetRepoIndexStateContext(t.Context(), graph_store.RepoIndexState{ScopeID: scopeID, WorkspaceID: "workspace", RepoPrefix: repo, ProjectID: ".", AnalysisContractSnapshot: analysiscontract.ContractSnapshot()}))
		node := &basetypes.Node{Kind: basetypes.KindFunction, Name: "run", FilePath: repo + ".source", StartLine: index + 1, EndLine: index + 1, Language: language, ScopeID: scopeID, WorkspaceID: "workspace", RepoPrefix: repo, ProjectID: "."}
		node.InitNodeID()
		nodes = append(nodes, node)
	}
	var edges []*basetypes.Edge
	for index, kind := range []basetypes.EdgeKind{basetypes.EdgeCalls, basetypes.EdgeValueFlow, basetypes.EdgeReads, basetypes.EdgeWrites, basetypes.EdgeCaptures, basetypes.EdgeProvides, basetypes.EdgeConsumes, basetypes.EdgeMatches, basetypes.EdgeEmits, basetypes.EdgeListensOn, basetypes.EdgeImplements, basetypes.EdgeContains} {
		from, to := nodes[index%3], nodes[(index+1)%3]
		edges = append(edges, &basetypes.Edge{From: from.ID, To: to.ID, Kind: kind, Origin: basetypes.OriginASTResolved, SourceFile: from.FilePath, Line: index + 1, SourceCol: 2, Meta: map[string]any{basetypes.MetaType: basetypes.ContractTopic, "evidence": "preserved"}})
	}
	edges = append(edges, &basetypes.Edge{From: nodes[0].ID, To: nodes[3].ID, Kind: basetypes.EdgeCalls, Origin: basetypes.OriginASTResolved})
	require.NoError(t, db.AddBatchContext(t.Context(), nodes, edges))
	optimized, err := traverse.NewEngine(t.Context(), db)
	require.NoError(t, err)
	legacy, err := traverse.NewEngine(t.Context(), unfilteredAdjacency{db, db, db, db})
	require.NoError(t, err)
	for _, profile := range []basetypes.FlowProfile{"", basetypes.FlowCall, basetypes.FlowData, basetypes.FlowTaint, basetypes.FlowGraph, basetypes.FlowEvent, basetypes.FlowContract, basetypes.FlowRelation} {
		t.Run(string(profile), func(t *testing.T) {
			for _, direction := range []querypolicy.Direction{querypolicy.DirectionForward, querypolicy.DirectionReverse} {
				for _, depth := range []int{1, 3} {
					request := traverse.QueryRequest{Starts: []string{nodes[0].ID}, Direction: direction, Policy: traverse.Policy{Profile: profile, Scope: querypolicy.GraphScope{RepoPrefix: "repo", WorkspaceID: "workspace"}, Budget: traverse.Budget{MaxDepth: depth, MaxPaths: 16, MaxStates: 64, MaxNodes: 64, MaxEdges: 64}, IncludeEvidenceEdges: true}}
					want, err := legacy.QueryContext(t.Context(), request)
					require.NoError(t, err)
					got, err := optimized.QueryContext(t.Context(), request)
					require.NoError(t, err)
					require.LessOrEqual(t, got.Stats.ReadEdges, want.Stats.ReadEdges)
					// Only actual backend row reads change; no other work/evidence field is excluded.
					want.Stats.ReadEdges, got.Stats.ReadEdges = 0, 0
					wantJSON, err := json.Marshal(want)
					require.NoError(t, err)
					gotJSON, err := json.Marshal(got)
					require.NoError(t, err)
					require.Equal(t, string(wantJSON), string(gotJSON), "profile=%s direction=%s depth=%d", profile, direction, depth)
				}
			}
		})
	}
}
