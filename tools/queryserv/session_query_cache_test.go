package queryserv

import (
	"context"
	"encoding/json"
	"errors"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/graph/graphquery"
	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

type dispatchLeaseSource struct {
	graph  *graph_memory.Graph
	builds atomic.Int32
}

type unreadableQueryResult struct{}

// MarshalJSON supplies a valid JSON representation that cannot round-trip to the declared result type.
func (unreadableQueryResult) MarshalJSON() ([]byte, error) { return []byte(`"unreadable"`), nil }

// TestCachedQueryDoesNotPublishUndecodableResults keeps serialization failures retryable.
func TestCachedQueryDoesNotPublishUndecodableResults(t *testing.T) {
	owner, err := NewSession(SessionConfig{Source: &sessionTestSource{reader: graph_memory.New()}})
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, owner.Close()) })
	calls := 0
	for range 2 {
		require.NoError(t, owner.WithService(t.Context(), func(service *Service) error {
			_, hit, err := CachedQuery(t.Context(), service, "bad serialization", nil, func() (unreadableQueryResult, error) { calls++; return unreadableQueryResult{}, nil })
			var mismatch *json.UnmarshalTypeError
			require.ErrorAs(t, err, &mismatch)
			require.False(t, hit)
			return nil
		}))
	}
	require.Equal(t, 2, calls)
}

// TestSessionBypassesRevisionOnlyBaseEvenUnderOverlay prevents invented backend identities.
func TestSessionBypassesRevisionOnlyBaseEvenUnderOverlay(t *testing.T) {
	graph := graph_memory.New()
	revision, err := graph_store.CurrentAnalysisRevision(t.Context(), graph)
	require.NoError(t, err)
	source := &sessionTestSource{reader: struct{ graph_store.ContextReader }{graph}, facts: &graphquery.EnrichedFactSet{Revision: revision.CacheKey()}}
	owner, err := NewSession(SessionConfig{Source: source})
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, owner.Close()) })
	calls := 0
	for range 2 {
		require.NoError(t, owner.WithService(t.Context(), func(service *Service) error {
			_, hit, err := CachedQuery(t.Context(), service, "custom", nil, func() (int, error) { calls++; return calls, nil })
			require.NoError(t, err)
			require.False(t, hit)
			return nil
		}))
	}
	require.Equal(t, 2, calls)
}

// TestFlowCachePreservesExactRepositoryScope proves whitespace-distinct filters cannot share results.
func TestFlowCachePreservesExactRepositoryScope(t *testing.T) {
	graph := graph_memory.New()
	sourceNode := &basetypes.Node{ID: "source", Kind: basetypes.KindFunction, Name: "Source"}
	sink := &basetypes.Node{ID: "sink", Kind: basetypes.KindFunction, Name: "Sink"}
	applyQuerySQLiteScope(t, []*basetypes.Node{sourceNode, sink}, nil)
	require.NoError(t, graph.AddBatchContext(t.Context(), []*basetypes.Node{sourceNode, sink}, []*basetypes.Edge{{From: sourceNode.ID, To: sink.ID, Kind: basetypes.EdgeCalls, Origin: basetypes.OriginASTResolved}}))
	owner, err := NewSession(SessionConfig{Source: &sessionTestSource{reader: graph}})
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, owner.Close()) })
	for _, prefix := range []string{sourceNode.RepoPrefix, " " + sourceNode.RepoPrefix + " ", sourceNode.RepoPrefix} {
		require.NoError(t, owner.WithService(t.Context(), func(service *Service) error {
			result, err := service.QueryFlowPaths(t.Context(), toolscontract.FlowPathRequest{SourceIDs: []string{sourceNode.ID}, TargetIDs: []string{sink.ID}, FlowQueryOptions: toolscontract.FlowQueryOptions{Profile: basetypes.FlowCall, RepoPrefix: prefix}})
			require.NoError(t, err)
			if prefix == sourceNode.RepoPrefix {
				require.Len(t, result.Paths, 1)
			} else {
				require.Empty(t, result.Paths)
				require.Zero(t, service.QueryCacheStats(toolscontract.QueryFlowPathsName).CacheHits)
			}
			return nil
		}))
	}
}

type dispatchLeaseReader struct {
	*graph_memory.Graph
	source *dispatchLeaseSource
	active atomic.Bool
}

// WithContextReadSession creates a new independently guarded reader for each query lease.
func (source *dispatchLeaseSource) WithContextReadSession(ctx context.Context, fn func(graph_store.ContextReader) error) error {
	reader := &dispatchLeaseReader{Graph: source.graph, source: source}
	reader.active.Store(true)
	defer reader.active.Store(false)
	return fn(reader)
}

// MethodDispatchInputsContext rejects projection rebuilds through an expired reader.
func (reader *dispatchLeaseReader) MethodDispatchInputsContext(ctx context.Context) ([]*basetypes.Node, []*basetypes.Edge, error) {
	if !reader.active.Load() {
		return nil, nil, errors.New("expired projection reader")
	}
	reader.source.builds.Add(1)
	return reader.Graph.MethodDispatchInputsContext(ctx)
}

// TestSessionSharesProjectionAcrossDifferentRequests keeps cached data detached from returned leases.
func TestSessionSharesProjectionAcrossDifferentRequests(t *testing.T) {
	graph := graph_memory.New()
	require.NoError(t, graph.AddBatchContext(t.Context(), []*basetypes.Node{
		{ID: "caller", Kind: basetypes.KindFunction}, {ID: "parent", Kind: basetypes.KindType, Name: "Parent"},
		{ID: "child", Kind: basetypes.KindType, Name: "Child"},
		{ID: "abstract", Kind: basetypes.KindMethod, Name: "Run", TypeName: "Parent"},
		{ID: "concrete", Kind: basetypes.KindMethod, Name: "Run", TypeName: "Child"},
	}, []*basetypes.Edge{
		{From: "caller", To: "abstract", Kind: basetypes.EdgeCalls},
		{From: "child", To: "parent", Kind: basetypes.EdgeImplements},
		{From: "abstract", To: "parent", Kind: basetypes.EdgeMemberOf},
		{From: "concrete", To: "child", Kind: basetypes.EdgeMemberOf},
	}))
	source := &dispatchLeaseSource{graph: graph}
	owner, err := NewSession(SessionConfig{Source: source})
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, owner.Close()) })
	for _, root := range []string{"caller", "abstract", "caller"} {
		require.NoError(t, owner.WithService(t.Context(), func(service *Service) error {
			result, err := service.QueryFlowPaths(t.Context(), toolscontract.FlowPathRequest{SourceIDs: []string{root}, TargetIDs: []string{"concrete"}, FlowQueryOptions: toolscontract.FlowQueryOptions{Profile: basetypes.FlowCall, MaxDepth: 3, Limit: 1}})
			require.NoError(t, err)
			require.Len(t, result.Paths, 1)
			require.Equal(t, root, result.Paths[0].NodeIDs[0])
			require.Equal(t, "concrete", result.Paths[0].NodeIDs[len(result.Paths[0].NodeIDs)-1])
			return nil
		}))
	}
	require.Equal(t, int32(1), source.builds.Load())
	require.NoError(t, graph.AddNodeContext(t.Context(), &basetypes.Node{ID: "new", Kind: basetypes.KindFunction}))
	require.NoError(t, owner.WithService(t.Context(), func(service *Service) error {
		_, err := service.QueryFlowPaths(t.Context(), toolscontract.FlowPathRequest{SourceIDs: []string{"caller"}, TargetIDs: []string{"concrete"}, FlowQueryOptions: toolscontract.FlowQueryOptions{Profile: basetypes.FlowCall}})
		return err
	}))
	require.Equal(t, int32(2), source.builds.Load())
}

// TestCachedQueryPreservesPartialFailuresAndSerialization validates cache ownership and retry boundaries.
func TestCachedQueryPreservesPartialFailuresAndSerialization(t *testing.T) {
	owner, err := NewSession(SessionConfig{Source: &sessionTestSource{reader: graph_memory.New()}})
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, owner.Close()) })
	require.NoError(t, owner.WithService(t.Context(), func(service *Service) error {
		failure := errors.New("partial computation failed")
		got, hit, err := CachedQuery(t.Context(), service, "partial", nil, func() (string, error) { return "partial evidence", failure })
		require.Equal(t, "partial evidence", got)
		require.False(t, hit)
		require.ErrorIs(t, err, failure)
		got, hit, err = CachedQuery(t.Context(), service, "partial", nil, func() (string, error) { return "complete evidence", nil })
		require.NoError(t, err)
		require.False(t, hit)
		require.Equal(t, "complete evidence", got)
		_, _, err = CachedQuery(t.Context(), service, "unsupported request", make(chan int), func() (string, error) { t.Fatal("invalid request executed"); return "", nil })
		var unsupported *json.UnsupportedTypeError
		require.ErrorAs(t, err, &unsupported)
		_, _, err = CachedQuery(t.Context(), service, "unsupported result", nil, func() (chan int, error) { return make(chan int), nil })
		require.ErrorAs(t, err, &unsupported)
		return nil
	}))
}
