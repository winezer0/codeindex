package fullvalueflow_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/graph/graphquery/fullvalueflow"
	querypolicy "github.com/winezer0/codeindex/graph/graphquery/policy"
	"github.com/winezer0/parser/basetypes"
)

type adjacencyRead struct {
	id       string
	incoming bool
}

type adjacencyOnlyReader struct {
	graph_store.ContextQueryReader
	reads        map[adjacencyRead]int
	failure      error
	failIncoming bool
	cancel       context.CancelFunc
}

// GetOutEdgesContext records the exact adjacency request without exposing structured queries.
func (r *adjacencyOnlyReader) GetOutEdgesContext(ctx context.Context, id string) ([]*basetypes.Edge, error) {
	r.reads[adjacencyRead{id: id}]++
	if !r.failIncoming && r.failure != nil {
		return nil, r.failure
	}
	if r.cancel != nil {
		r.cancel()
	}
	return r.ContextQueryReader.GetOutEdgesContext(ctx, id)
}

// GetInEdgesContext records incoming reads and preserves backend failures.
func (r *adjacencyOnlyReader) GetInEdgesContext(ctx context.Context, id string) ([]*basetypes.Edge, error) {
	r.reads[adjacencyRead{id: id, incoming: true}]++
	if r.failIncoming && r.failure != nil {
		return nil, r.failure
	}
	return r.ContextQueryReader.GetInEdgesContext(ctx, id)
}

// AllNodesContext rejects an accidental whole-graph fallback.
func (r *adjacencyOnlyReader) AllNodesContext(context.Context) ([]*basetypes.Node, error) {
	return nil, errors.New("unexpected whole-graph node read")
}

// AllEdgesContext rejects an accidental whole-graph fallback.
func (r *adjacencyOnlyReader) AllEdgesContext(context.Context) ([]*basetypes.Edge, error) {
	return nil, errors.New("unexpected whole-graph edge read")
}

// TestResolveAdjacencyParity checks result and budget parity while sharing reads across relation kinds.
func TestResolveAdjacencyParity(t *testing.T) {
	store := graph_memory.New()
	require.NoError(t, store.AddBatchContext(t.Context(), []*basetypes.Node{
		{ID: "root", Kind: basetypes.KindFunction}, {ID: "a", Kind: basetypes.KindFunction},
		{ID: "b", Kind: basetypes.KindFunction}, {ID: "caller", Kind: basetypes.KindFunction},
	}, []*basetypes.Edge{
		{From: "root", To: "b", Kind: basetypes.EdgeCalls, Origin: basetypes.OriginASTResolved},
		{From: "root", To: "a", Kind: basetypes.EdgeCalls, Origin: basetypes.OriginASTResolved},
		{From: "root", To: "a", Kind: basetypes.EdgeValueFlow, Origin: basetypes.OriginASTResolved},
		{From: "caller", To: "root", Kind: basetypes.EdgeCalls, Origin: basetypes.OriginASTResolved},
	}))
	for _, tc := range []struct {
		name   string
		budget querypolicy.Budget
	}{
		{name: "complete", budget: querypolicy.Budget{MaxDepth: 3}},
		{name: "edge sentinel", budget: querypolicy.Budget{MaxEdges: 1}},
		{name: "node budget", budget: querypolicy.Budget{MaxNodes: 2}},
		{name: "fanout budget", budget: querypolicy.Budget{MaxFanout: 1}},
		{name: "candidate budget", budget: querypolicy.Budget{MaxCandidates: 1}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			want, err := fullvalueflow.Resolve(t.Context(), store, []string{"root", "missing"}, tc.budget)
			require.NoError(t, err)
			reader := &adjacencyOnlyReader{ContextQueryReader: store, reads: make(map[adjacencyRead]int)}
			got, err := fullvalueflow.Resolve(t.Context(), reader, []string{"root", "missing"}, tc.budget)
			require.NoError(t, err)
			require.Equal(t, want, got)
			for key, count := range reader.reads {
				require.Equal(t, 1, count, "duplicate adjacency read: %+v", key)
			}
		})
	}
}

// TestResolveAdjacencyErrors preserves cancellation and both directional read failures.
func TestResolveAdjacencyErrors(t *testing.T) {
	store := graph_memory.New()
	require.NoError(t, store.AddBatchContext(t.Context(), []*basetypes.Node{{ID: "root", Kind: basetypes.KindFunction}}, nil))
	failure := errors.New("adjacency read failed")
	for _, incoming := range []bool{false, true} {
		name := "outgoing"
		if incoming {
			name = "incoming"
		}
		t.Run(name, func(t *testing.T) {
			reader := &adjacencyOnlyReader{ContextQueryReader: store, reads: make(map[adjacencyRead]int), failure: failure, failIncoming: incoming}
			_, err := fullvalueflow.Resolve(t.Context(), reader, []string{"root"}, querypolicy.Budget{})
			require.ErrorIs(t, err, failure)
		})
	}
	t.Run("cancel during read", func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		reader := &adjacencyOnlyReader{ContextQueryReader: store, reads: make(map[adjacencyRead]int), cancel: cancel}
		_, err := fullvalueflow.Resolve(ctx, reader, []string{"root"}, querypolicy.Budget{})
		require.ErrorIs(t, err, context.Canceled)
	})
}
