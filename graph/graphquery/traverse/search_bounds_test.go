package traverse

import (
	"context"
	"fmt"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_sqlite"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/graph/graphquery"
	querypolicy "github.com/winezer0/codeindex/graph/graphquery/policy"
	"github.com/winezer0/parser/basetypes"
)

// TestQueryPathLimitIncludesFinalization covers target, leaf and depth-bound paths.
func TestQueryPathLimitIncludesFinalization(t *testing.T) {
	for _, test := range pathLimitCases() {
		t.Run(fmt.Sprintf("reverse=%t/%s/%d", test.reverse, test.mode, test.limit), func(t *testing.T) {
			checkPathLimit(t, test)
		})
	}
}

type pathLimitCase struct {
	reverse bool
	limit   int
	mode    string
}

// pathLimitCases enumerates the same bounds for both traversal directions.
func pathLimitCases() []pathLimitCase {
	var cases []pathLimitCase
	for _, reverse := range []bool{false, true} {
		for _, limit := range []int{1, 2, 100} {
			for _, mode := range []string{"leaf", "depth", "target", "edge", "state"} {
				cases = append(cases, pathLimitCase{reverse: reverse, limit: limit, mode: mode})
			}
		}
	}
	return cases
}

// checkPathLimit exercises query admission and frontier finalization with one boundary.
func checkPathLimit(t *testing.T, test pathLimitCase) {
	t.Helper()
	graph := graph_memory.New()
	ctx := t.Context()
	var targets []string
	for index := range test.limit + 2 {
		leaf := fmt.Sprintf("leaf-%03d", index)
		from, to := "root", leaf
		if test.reverse {
			from, to = to, from
		}
		require.NoError(t, graph.AddEdgeContext(ctx, &basetypes.Edge{From: from, To: to, Kind: basetypes.EdgeCalls}))
		targets = append(targets, leaf)
	}
	budget := Budget{MaxPaths: test.limit, MaxDepth: 4, MaxEdges: 1000, MaxFanout: 1000}
	switch test.mode {
	case "depth":
		budget.MaxDepth = 1
	case "edge":
		budget.MaxEdges = test.limit
	case "state":
		budget.MaxStates = test.limit + 1
	}
	request := QueryRequest{Starts: []string{"root"}, Policy: Policy{Budget: budget, AllowedKinds: []basetypes.EdgeKind{basetypes.EdgeCalls}, ReturnMode: querypolicy.ReturnTopPaths}}
	if test.reverse {
		request.Direction = querypolicy.DirectionReverse
	}
	if test.mode == "target" {
		request.Targets = targets
	}
	result, err := newEngine(graph).QueryContext(ctx, request)
	require.NoError(t, err)
	require.Len(t, result.Paths, test.limit)
	require.Len(t, result.Reachable, test.limit)
	require.True(t, result.Truncated)
	if test.mode != "edge" && test.mode != "state" {
		require.Contains(t, result.Truncation.Reasons, graphquery.TruncationPathBudget)
	}
}

// TestQueryBestPairRanksWithinLimit verifies that a return limit cannot select the first weak alternative.
func TestQueryBestPairRanksWithinLimit(t *testing.T) {
	nodes := make([]*basetypes.Node, 4)
	for index, name := range []string{"root", "weak", "strong", "sink"} {
		nodes[index] = &basetypes.Node{Kind: basetypes.KindFunction, Name: name, FilePath: "main.go", Language: basetypes.LanguageGo}
		nodes[index].InitNodeID()
	}
	edges := []*basetypes.Edge{
		{From: nodes[0].ID, To: nodes[1].ID, Kind: basetypes.EdgeCalls, Origin: basetypes.OriginASTInferred},
		{From: nodes[0].ID, To: nodes[2].ID, Kind: basetypes.EdgeCalls, Origin: basetypes.OriginASTResolved},
		{From: nodes[1].ID, To: nodes[3].ID, Kind: basetypes.EdgeCalls, Origin: basetypes.OriginASTInferred},
		{From: nodes[2].ID, To: nodes[3].ID, Kind: basetypes.EdgeCalls, Origin: basetypes.OriginASTResolved},
	}
	for _, backend := range []string{"memory", "sqlite"} {
		t.Run(backend, func(t *testing.T) {
			var store graph_store.ContextGraphWriter = graph_memory.New()
			if backend == "sqlite" {
				db, err := graph_sqlite.Open(filepath.Join(t.TempDir(), "paths.db"))
				require.NoError(t, err)
				t.Cleanup(func() { require.NoError(t, db.Close()) })
				store = db
			}
			require.NoError(t, store.AddBatchContext(t.Context(), nodes, edges))
			reader, ok := store.(graph_store.ContextQueryReader)
			require.True(t, ok)
			for _, reverse := range []bool{false, true} {
				request := QueryRequest{Starts: []string{nodes[0].ID}, Targets: []string{nodes[3].ID}, Policy: Policy{
					Profile: basetypes.FlowCall, ReturnMode: querypolicy.ReturnBestPairs,
					Budget: Budget{MaxPaths: 1, MaxDepth: 8}, Projection: querypolicy.ProjectionPersistedOnly,
				}}
				if reverse {
					request.Starts, request.Targets, request.Direction = request.Targets, request.Starts, querypolicy.DirectionReverse
				}
				result, err := newEngine(reader).QueryContext(t.Context(), request)
				require.NoError(t, err)
				require.Len(t, result.Paths, 1)
				require.Equal(t, []string{nodes[0].ID, nodes[2].ID, nodes[3].ID}, result.Paths[0].Nodes)
				require.False(t, result.Truncated)
			}
		})
	}
}

// TestQueryRecordsEncounteredBounds retains simultaneous losses in all result projections.
func TestQueryRecordsEncounteredBounds(t *testing.T) {
	graph := graph_memory.New()
	for _, to := range []string{"a", "b", "c", "d"} {
		require.NoError(t, graph.AddEdgeContext(t.Context(), &basetypes.Edge{From: "root", To: to, Kind: basetypes.EdgeCalls}))
	}
	result, err := newEngine(graph).QueryContext(t.Context(), QueryRequest{Starts: []string{"root"}, Policy: Policy{
		Budget: Budget{MaxEdges: 3, MaxFanout: 2, MaxDepth: 1, MaxPaths: 1}, AllowedKinds: []basetypes.EdgeKind{basetypes.EdgeCalls},
	}})
	require.NoError(t, err)
	require.Equal(t, []string{graphquery.TruncationMaxEdges, graphquery.TruncationFanoutBudget}, result.Truncation.Reasons)
	require.Equal(t, result.Truncation.Reasons, result.Stats.TruncationReasons)
	for _, reason := range result.Truncation.Reasons {
		require.Contains(t, result.Diagnostics, QueryDiagnostic{Code: reason, Message: queryBoundMessage(reason), Count: 1})
		found := false
		for _, gap := range result.Gaps {
			if gap.Code == reason && gap.Truncated {
				found = true
			}
		}
		require.True(t, found, "missing gap for %s", reason)
	}
}

// TestQueryExactPathLimitCompletes avoids mistaking an exact count for lost work.
func TestQueryExactPathLimitCompletes(t *testing.T) {
	graph := graph_memory.New()
	require.NoError(t, graph.AddEdgeContext(t.Context(), &basetypes.Edge{From: "root", To: "target", Kind: basetypes.EdgeCalls}))
	result, err := newEngine(graph).QueryContext(t.Context(), QueryRequest{Starts: []string{"root"}, Targets: []string{"target"}, Policy: Policy{
		Budget: Budget{MaxPaths: 1, MaxDepth: 1}, AllowedKinds: []basetypes.EdgeKind{basetypes.EdgeCalls},
	}})
	require.NoError(t, err)
	require.Len(t, result.Paths, 1)
	require.False(t, result.Truncated)
	require.Empty(t, result.Truncation.Reasons)
}

// TestAppendEnumeratedPathRejectsOverflow guards the shared admission boundary directly.
func TestAppendEnumeratedPathRejectsOverflow(t *testing.T) {
	result := QueryResult{}
	path := Path{Nodes: []string{"a", "b"}}
	appendEnumeratedPath(t.Context(), &result, path, Policy{Budget: Budget{MaxPaths: 1}, ReturnMode: querypolicy.ReturnTopPaths}, false)
	appendEnumeratedPath(t.Context(), &result, path, Policy{Budget: Budget{MaxPaths: 1}, ReturnMode: querypolicy.ReturnTopPaths}, false)
	require.Equal(t, []Path{path}, result.Paths)
	require.Equal(t, []string{"b"}, result.Reachable)
	require.Equal(t, []string{graphquery.TruncationPathBudget}, result.Stats.TruncationReasons)
}

type adjacencyCountingReader struct {
	*countingQueryReader
	reads map[string]int
}

// GetOutEdgesByNodeIDsContext counts backend reads independently of traversal states.
func (r *adjacencyCountingReader) GetOutEdgesByNodeIDsContext(ctx context.Context, ids []string) (map[string][]*basetypes.Edge, error) {
	for _, id := range ids {
		r.reads[id]++
	}
	return r.countingQueryReader.GetOutEdgesByNodeIDsContext(ctx, ids)
}

// TestQueryAdjacencyReusePreservesPathsAndRefreshesAcrossQueries covers convergence and mutation.
func TestQueryAdjacencyReusePreservesPathsAndRefreshesAcrossQueries(t *testing.T) {
	reader := &adjacencyCountingReader{countingQueryReader: &countingQueryReader{Graph: graph_memory.New()}, reads: make(map[string]int)}
	for _, pair := range [][2]string{{"a", "join"}, {"a", "b"}, {"b", "join"}, {"join", "sink"}} {
		require.NoError(t, reader.AddEdgeContext(t.Context(), &basetypes.Edge{From: pair[0], To: pair[1], Kind: basetypes.EdgeCalls}))
	}
	engine := newEngine(reader)
	request := QueryRequest{Starts: []string{"a"}, Targets: []string{"sink"}, Policy: Policy{
		AllowedKinds: []basetypes.EdgeKind{basetypes.EdgeCalls}, ReturnMode: querypolicy.ReturnTopPaths,
		Budget: Budget{MaxDepth: 8, MaxPaths: 8}, Projection: querypolicy.ProjectionPersistedOnly,
	}}
	result, err := engine.QueryContext(t.Context(), request)
	require.NoError(t, err)
	require.Equal(t, [][]string{{"a", "join", "sink"}, {"a", "b", "join", "sink"}}, [][]string{result.Paths[0].Nodes, result.Paths[1].Nodes})
	require.False(t, result.Truncated)
	require.Equal(t, 5, result.Stats.TraversedEdges, "state expansions remain charged even when adjacency is reused")
	require.Equal(t, map[string]int{"a": 1, "b": 1, "join": 1}, reader.reads)
	require.NoError(t, reader.AddEdgeContext(t.Context(), &basetypes.Edge{From: "a", To: "sink", Kind: basetypes.EdgeCalls}))
	again, err := engine.QueryContext(t.Context(), request)
	require.NoError(t, err)
	require.Len(t, again.Paths, 3)
	require.Equal(t, map[string]int{"a": 2, "b": 2, "join": 2}, reader.reads)
}
