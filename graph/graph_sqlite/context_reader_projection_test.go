package graph_sqlite

import (
	"context"
	"fmt"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/analysiscontract"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/graph/graphquery"
	querycompose "github.com/winezer0/codeindex/graph/graphquery/compose"
	querypolicy "github.com/winezer0/codeindex/graph/graphquery/policy"
	"github.com/winezer0/codeindex/resolver/contracts"
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/parser/basetypes"
)

func TestContextEdgeBatchUsesOneLogicalResultPerNode(t *testing.T) {
	store, err := Open(filepath.Join(t.TempDir(), "batch.sqlite"))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, store.Close()) })
	store.AddBatchContext(context.Background(),
		[]*basetypes.Node{{ID: "a"}, {ID: "b"}, {ID: "c"}},
		[]*basetypes.Edge{{From: "a", To: "b"}, {From: "a", To: "c"}, {From: "c", To: "a"}},
	)
	out, err := store.GetOutEdgesByNodeIDsContext(context.Background(), []string{"a", "b", "a", "missing"})
	require.NoError(t, err)
	require.Len(t, out["a"], 2)
	require.Empty(t, out["b"])
	require.Empty(t, out["missing"])
	in, err := store.GetInEdgesByNodeIDsContext(context.Background(), []string{"a", "b", "c"})
	require.NoError(t, err)
	require.Len(t, in["a"], 1)
	require.Len(t, in["b"], 1)
	require.Len(t, in["c"], 1)
}
func TestProjectionInputsContextReadsOneSQLiteSnapshot(t *testing.T) {
	store, err := Open(filepath.Join(t.TempDir(), "projection.sqlite"))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, store.Close()) })
	store.AddBatchContext(context.Background(),
		[]*basetypes.Node{{ID: "a"}, {ID: "b"}},
		[]*basetypes.Edge{{From: "a", To: "b", Kind: basetypes.EdgeCalls}},
	)
	nodes, edges, err := store.ProjectionInputsContext(context.Background())
	require.NoError(t, err)
	require.Len(t, nodes, 2)
	require.Len(t, edges, 1)
	require.Equal(t, "a", edges[0].From)
	require.Equal(t, "b", edges[0].To)
}

func TestMethodDispatchInputsExcludeUnrelatedSQLiteFacts(t *testing.T) {
	store, err := Open(filepath.Join(t.TempDir(), "dispatch-inputs.sqlite"))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, store.Close()) })
	require.NoError(t, store.AddBatchContext(context.Background(), []*basetypes.Node{
		{ID: "type", Kind: basetypes.KindType},
		{ID: "method", Kind: basetypes.KindMethod},
		{ID: "parameter", Kind: basetypes.KindParam, Meta: map[string]any{basetypes.MetaPosition: 1, basetypes.MetaType: "String"}},
		{ID: "generic-parameter", Kind: basetypes.KindGenericParam},
		{ID: "function", Kind: basetypes.KindFunction},
	}, []*basetypes.Edge{
		{From: "method", To: "type", Kind: basetypes.EdgeMemberOf},
		{From: "parameter", To: "method", Kind: basetypes.EdgeParamOf},
		{From: "generic-parameter", To: "method", Kind: basetypes.EdgeParamOf},
		{From: "function", To: "method", Kind: basetypes.EdgeCalls},
	}))
	nodes, edges, err := store.MethodDispatchInputsContext(context.Background())
	require.NoError(t, err)
	require.Len(t, nodes, 4)
	require.Len(t, edges, 3)
	require.ElementsMatch(t, []basetypes.EdgeKind{basetypes.EdgeMemberOf, basetypes.EdgeParamOf, basetypes.EdgeParamOf}, []basetypes.EdgeKind{edges[0].Kind, edges[1].Kind, edges[2].Kind})
}

func TestCandidateTargetIndexExcludesUnrelatedSQLiteFacts(t *testing.T) {
	store, err := Open(filepath.Join(t.TempDir(), "candidate-inputs.sqlite"))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, store.Close()) })
	unresolved := (basetypes.ToNode{NodeKind: basetypes.KindMethod, Name: "Run", Method: "Run", IsResolved: false}).ToNodeID()
	require.NoError(t, store.AddBatchContext(context.Background(), []*basetypes.Node{{ID: "caller"}, {ID: "target"}}, []*basetypes.Edge{
		{From: "caller", To: unresolved, Kind: basetypes.EdgeCalls, Meta: candidateMeta("target")},
		{From: "caller", To: "target", Kind: basetypes.EdgeCalls},
	}))
	edges, err := store.CandidateEdgesByTargetIDsContext(context.Background(), []string{"target"})
	require.NoError(t, err)
	require.Len(t, edges, 1)
	require.Equal(t, unresolved, edges[0].To)
}

func TestCandidateTargetIndexTracksEdgeLifecycle(t *testing.T) {
	ctx := context.Background()
	store, err := Open(filepath.Join(t.TempDir(), "candidate-lifecycle.sqlite"))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, store.Close()) })
	unresolved := (basetypes.ToNode{NodeKind: basetypes.KindMethod, Name: "Run", Method: "Run", IsResolved: false}).ToNodeID()
	edge := &basetypes.Edge{
		From: "caller", To: unresolved, Kind: basetypes.EdgeCalls,
		Meta: map[string]any{
			basetypes.MetaCandidateEvidence: []basetypes.CandidateEvidence{
				{CandidateID: "target-a", Supports: []basetypes.CandidateSupport{{MatchType: basetypes.CandidateMatchName, Reason: "test"}}},
				{CandidateID: "target-b", Supports: []basetypes.CandidateSupport{{MatchType: basetypes.CandidateMatchName, Reason: "test"}}},
			},
		},
	}
	require.NoError(t, store.AddEdgeContext(ctx, edge))
	for _, target := range []string{"target-a", "target-b"} {
		matches, queryErr := store.CandidateEdgesByTargetIDsContext(ctx, []string{target})
		require.NoError(t, queryErr)
		require.Len(t, matches, 1)
	}
	edge.Meta = candidateMeta("target-c")
	require.NoError(t, store.PersistEdgeAttributesContext(ctx, edge))
	oldMatches, err := store.CandidateEdgesByTargetIDsContext(ctx, []string{"target-a", "target-b"})
	require.NoError(t, err)
	require.Empty(t, oldMatches)
	newMatches, err := store.CandidateEdgesByTargetIDsContext(ctx, []string{"target-c"})
	require.NoError(t, err)
	require.Len(t, newMatches, 1)
	removed, err := store.RemoveEdgeContext(ctx, edge.From, edge.To, edge.Kind)
	require.NoError(t, err)
	require.True(t, removed)
	newMatches, err = store.CandidateEdgesByTargetIDsContext(ctx, []string{"target-c"})
	require.NoError(t, err)
	require.Empty(t, newMatches)
	require.NoError(t, store.ValidateScopeIntegrityContext(ctx))
}

func TestCandidateTargetLookupUsesBackendIndex(t *testing.T) {
	store, err := Open(filepath.Join(t.TempDir(), "candidate-plan.sqlite"))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, store.Close()) })
	rows, err := store.db.Query(`EXPLAIN QUERY PLAN SELECT e.id FROM edges e JOIN edge_candidate_targets c ON c.edge_id=e.id WHERE c.target_id IN (?)`, "target")
	require.NoError(t, err)
	defer rows.Close()
	details := make([]string, 0)
	for rows.Next() {
		var id, parent, unused int
		var detail string
		require.NoError(t, rows.Scan(&id, &parent, &unused, &detail))
		details = append(details, detail)
	}
	require.NoError(t, rows.Err())
	require.Contains(t, strings.Join(details, "\n"), "edge_candidates_by_target")
}

func TestCandidateTargetIntegrityDetectsMissingSidecarEntry(t *testing.T) {
	ctx := context.Background()
	store, err := Open(filepath.Join(t.TempDir(), "candidate-integrity.sqlite"))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, store.Close()) })
	unresolved := (basetypes.ToNode{NodeKind: basetypes.KindMethod, Name: "Run", Method: "Run", IsResolved: false}).ToNodeID()
	require.NoError(t, store.AddEdgeContext(ctx, &basetypes.Edge{From: "caller", To: unresolved, Kind: basetypes.EdgeCalls, Meta: candidateMeta("target")}))
	_, err = store.db.ExecContext(ctx, `DELETE FROM edge_candidate_targets WHERE target_id=?`, "target")
	require.NoError(t, err)
	require.ErrorContains(t, store.ValidateScopeIntegrityContext(ctx), "edge candidate index is inconsistent")
}

func candidateMeta(ids ...string) map[string]any {
	evidence := make([]basetypes.CandidateEvidence, 0, len(ids))
	for _, id := range ids {
		evidence = append(evidence, basetypes.CandidateEvidence{CandidateID: id, Supports: []basetypes.CandidateSupport{{MatchType: basetypes.CandidateMatchName, Reason: "test candidate"}}})
	}
	return map[string]any{basetypes.MetaCandidateEvidence: evidence}
}
func TestProjectionInputsContextConcurrentBatchWritesRemainConsistent(t *testing.T) {
	store, err := Open(filepath.Join(t.TempDir(), "projection-concurrent.sqlite"))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, store.Close()) })
	store.AddNodeContext(context.Background(), &basetypes.Node{ID: "root", Kind: basetypes.KindFunction})
	const rounds = 100
	start := make(chan struct{})
	var writerWG sync.WaitGroup
	writerWG.Add(1)
	go func() {
		defer writerWG.Done()
		<-start
		for i := 0; i < rounds; i++ {
			nodeID := fmt.Sprintf("node-%03d", i)
			store.AddBatchContext(context.Background(),
				[]*basetypes.Node{{ID: nodeID, Kind: basetypes.KindFunction}},
				[]*basetypes.Edge{{From: "root", To: nodeID, Kind: basetypes.EdgeCalls}},
			)
			runtime.Gosched()
		}
	}()
	close(start)
	for i := 0; i < rounds*2; i++ {
		nodes, edges, readErr := store.ProjectionInputsContext(context.Background())
		require.NoError(t, readErr)
		nodeIDs := make(map[string]struct{}, len(nodes))
		for _, node := range nodes {
			if node != nil {
				nodeIDs[node.ID] = struct{}{}
			}
		}
		for _, edge := range edges {
			require.NotNil(t, edge)
			require.Contains(t, nodeIDs, edge.From, "snapshot contains an edge source without its node")
			require.Contains(t, nodeIDs, edge.To, "snapshot contains an edge target without its node")
		}
		runtime.Gosched()
	}
	writerWG.Wait()
}
func TestQueryProjectionsDoNotPersistDerivedEdges(t *testing.T) {
	ctx := context.Background()
	store, err := Open(filepath.Join(t.TempDir(), "projection-persistence.sqlite"))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, store.Close()) })
	scopeID, err := scope.BuildScopeID("workspace", "repo", ".")
	require.NoError(t, err)
	require.NoError(t, store.SetRepoIndexStateContext(ctx, graph_store.RepoIndexState{
		ScopeID: scopeID, WorkspaceID: "workspace", RepoPrefix: "repo", ProjectID: ".",
		AnalysisContractSnapshot: analysiscontract.ContractSnapshot(),
	}))
	route := canonicalSQLiteTestNode(&basetypes.Node{WorkspaceID: "workspace", RepoPrefix: "repo", ProjectID: ".", ScopeID: scopeID, Kind: basetypes.KindContract, Name: "route", Meta: map[string]any{basetypes.MetaContractType: basetypes.ContractHTTP}})
	handler := canonicalSQLiteTestNode(&basetypes.Node{WorkspaceID: "workspace", RepoPrefix: "repo", ProjectID: ".", ScopeID: scopeID, Kind: basetypes.KindFunction, Name: "handler"})
	fn := canonicalSQLiteTestNode(&basetypes.Node{WorkspaceID: "workspace", RepoPrefix: "repo", ProjectID: ".", ScopeID: scopeID, Kind: basetypes.KindFunction, Name: "fn"})
	field := canonicalSQLiteTestNode(&basetypes.Node{WorkspaceID: "workspace", RepoPrefix: "repo", ProjectID: ".", ScopeID: scopeID, Kind: basetypes.KindField, Name: "field"})
	testNode := canonicalSQLiteTestNode(&basetypes.Node{WorkspaceID: "workspace", RepoPrefix: "repo", ProjectID: ".", ScopeID: scopeID, Kind: basetypes.KindFunction, Name: "test"})
	require.NoError(t, store.AddBatchContext(ctx,
		[]*basetypes.Node{route, handler, fn, field, testNode},
		[]*basetypes.Edge{
			{From: handler.ID, To: route.ID, Kind: basetypes.EdgeProvides},
			{From: fn.ID, To: field.ID, Kind: basetypes.EdgeReads},
			{From: testNode.ID, To: fn.ID, Kind: basetypes.EdgeTests},
		}))
	engine, err := querycompose.NewEngine(ctx, store)
	require.NoError(t, err)
	for _, request := range []graphquery.QueryRequest{
		{Starts: []string{route.ID}, Targets: []string{handler.ID}, Policy: querypolicy.Policy{Budget: querypolicy.Budget{MaxDepth: 1}, IncludeRouteHandlers: true, AllowedKinds: []basetypes.EdgeKind{basetypes.EdgeRouteToHandler}}},
		{Starts: []string{fn.ID}, Targets: []string{field.ID}, Policy: querypolicy.Policy{Budget: querypolicy.Budget{MaxDepth: 1}, AllowedKinds: []basetypes.EdgeKind{basetypes.EdgeAccessesField}}},
		{Starts: []string{fn.ID}, Targets: []string{testNode.ID}, Policy: querypolicy.Policy{Budget: querypolicy.Budget{MaxDepth: 1}, AllowedKinds: []basetypes.EdgeKind{basetypes.EdgeCoveredBy}}},
	} {
		result, queryErr := engine.Traverse.QueryContext(ctx, request)
		require.NoError(t, queryErr)
		require.Len(t, result.Paths, 1)
	}
	stored, err := store.AllEdgesContext(ctx)
	require.NoError(t, err)
	for _, edge := range stored {
		require.False(t, basetypes.IsProjectionEdge(edge.Kind), "projection edge was persisted: %#v", edge)
	}
}

// TestResolverProvidesRemainUniqueAcrossSQLiteIncrementalPasses verifies that
// resolver retries cannot duplicate the authoritative Provides row.
func TestResolverProvidesRemainUniqueAcrossSQLiteIncrementalPasses(t *testing.T) {
	ctx := context.Background()
	store, err := Open(filepath.Join(t.TempDir(), "resolver-provides.sqlite"))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, store.Close()) })
	route := &basetypes.Node{
		ID: "route-contract", Kind: basetypes.KindContract, Name: "http::GET::/users",
		FilePath: "routes.go",
		Meta: map[string]any{
			basetypes.MetaContractID:   "http::GET::/users",
			basetypes.MetaContractType: string(basetypes.ContractHTTP),
			basetypes.MetaRole:         string(basetypes.ContractRoleProvider),
			basetypes.MetaSymbolID:     "",
			basetypes.MetaContractMeta: map[string]any{
				basetypes.MetaRouteHandlers: []string{"GetUsers"},
			},
		},
	}
	require.NoError(t, store.AddNodeContext(ctx, route))
	_, err = contracts.Resolve(store, contracts.Options{Context: ctx})
	require.NoError(t, err)
	handler := &basetypes.Node{ID: "handler", Kind: basetypes.KindFunction, Name: "GetUsers", FilePath: "handlers.go"}
	require.NoError(t, store.AddNodeContext(ctx, handler))
	for i := 0; i < 2; i++ {
		_, err = contracts.Resolve(store, contracts.Options{Context: ctx})
		require.NoError(t, err)
	}
	edges, err := store.AllEdgesContext(ctx)
	require.NoError(t, err)
	provides := 0
	for _, edge := range edges {
		if edge != nil && edge.From == handler.ID && edge.To == route.ID && edge.Kind == basetypes.EdgeProvides {
			provides++
		}
	}
	require.Equal(t, 1, provides)
}
