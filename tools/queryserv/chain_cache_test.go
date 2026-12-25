package queryserv

import (
	"context"
	"math"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

// TestChainCacheCanonicalizesPresentation retains evidence and snapshot boundaries while sharing projection work.
func TestChainCacheCanonicalizesPresentation(t *testing.T) {
	a, b := chainDefinition("A", 1, 10), chainDefinition("B", 12, 30)
	graph := graph_memory.New()
	require.NoError(t, graph.AddBatchContext(t.Context(), []*basetypes.Node{a, b}, nil))
	owner, err := NewSession(SessionConfig{Source: &sessionTestSource{reader: graph}})
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, owner.Close()) })
	request := toolscontract.ChainFactsRequest{Path: toolscontract.GraphPath{NodeIDs: []string{a.ID, b.ID}, Edges: []toolscontract.EdgeInfo{{From: a.ID, To: b.ID, Kind: basetypes.EdgeCalls, SourceFile: "main.go", Line: 5, SourceCol: 3}}}}
	var first toolscontract.ChainFactsResult
	require.NoError(t, owner.WithService(t.Context(), func(s *Service) error {
		var err error
		first, err = s.QueryChainFacts(t.Context(), request)
		require.NoError(t, err)
		changed := request
		changed.Path.ID = "display-only"
		changed.Path.Confidence = math.NaN() // Unused metadata must not enter the serialized cache key.
		changed.Path.Classification = toolscontract.FlowPathExecutionOnly
		changed.Path.State = "display-state"
		got, err := s.QueryChainFacts(t.Context(), changed)
		require.NoError(t, err)
		require.Equal(t, first, got)
		require.Equal(t, QueryCacheStats{Queries: 2, CacheHits: 1}, s.QueryCacheStats(toolscontract.ChainFactsQueryName))
		got.Chain.Nodes[0].Owner.Name = "mutated"
		got.Chain.Edges[0].Transition = "mutated"
		again, err := s.QueryChainFacts(t.Context(), request)
		require.NoError(t, err)
		require.Equal(t, first, again)
		return nil
	}))
	for _, test := range []struct {
		name   string
		change func(*toolscontract.ChainFactsRequest)
	}{
		{"occurrence", func(r *toolscontract.ChainFactsRequest) { r.Path.Edges[0].SourceCol++ }},
		{"edge-metadata", func(r *toolscontract.ChainFactsRequest) {
			r.Path.Edges[0].Meta = map[string]any{"projection-specific": "distinct"}
		}},
		{"truncated", func(r *toolscontract.ChainFactsRequest) { r.Path.Truncated = true }},
	} {
		t.Run(test.name, func(t *testing.T) {
			r := request
			r.Path.Edges = append([]toolscontract.EdgeInfo(nil), request.Path.Edges...)
			test.change(&r)
			require.NoError(t, owner.WithService(t.Context(), func(s *Service) error {
				_, err := s.QueryChainFacts(t.Context(), r)
				require.NoError(t, err)
				require.Equal(t, QueryCacheStats{Queries: 1}, s.QueryCacheStats(toolscontract.ChainFactsQueryName))
				return nil
			}))
		})
	}
	require.NoError(t, owner.WithService(t.Context(), func(s *Service) error {
		r := request
		r.ExpectedSnapshotIdentity = "stale"
		_, err := s.QueryChainFacts(t.Context(), r)
		require.ErrorIs(t, err, toolscontract.ErrRevisionMismatch)
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		_, err = s.QueryChainFacts(ctx, request)
		require.ErrorIs(t, err, context.Canceled)
		return nil
	}))
	require.NoError(t, graph.AddNodeContext(t.Context(), chainDefinition("C", 40, 50)))
	require.NoError(t, owner.WithService(t.Context(), func(s *Service) error {
		got, err := s.QueryChainFacts(t.Context(), request)
		require.NoError(t, err)
		require.NotEqual(t, first.SnapshotIdentity, got.SnapshotIdentity)
		require.Equal(t, first.Chain, got.Chain)
		require.Zero(t, s.QueryCacheStats(toolscontract.ChainFactsQueryName).CacheHits)
		return nil
	}))
}
