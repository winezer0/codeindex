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
	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

type catalogCacheReader struct {
	*graph_memory.Graph
	reads   atomic.Int32
	failure error
}

// QueryNodesContext counts actual catalog loads and injects retryable backend errors.
func (r *catalogCacheReader) QueryNodesContext(ctx context.Context, query graph_store.NodeQuery) ([]*basetypes.Node, error) {
	r.reads.Add(1)
	if r.failure != nil {
		return nil, r.failure
	}
	return r.Graph.QueryNodesContext(ctx, query)
}

// TestCatalogCacheSharesCompleteDetachedPages checks page receipts, scope keys and full-read boundaries.
func TestCatalogCacheSharesCompleteDetachedPages(t *testing.T) {
	reader := &catalogCacheReader{Graph: graph_memory.New()}
	require.NoError(t, reader.AddBatchContext(t.Context(), []*basetypes.Node{
		{ID: "a", Kind: basetypes.KindFunction, Name: "Alpha", RepoPrefix: "repo"},
		{ID: "b", Kind: basetypes.KindFunction, Name: "Beta", RepoPrefix: "repo"},
		{ID: "c", Kind: basetypes.KindFunction, Name: "Gamma", RepoPrefix: "repo"},
	}, nil))
	owner, err := NewSession(SessionConfig{Source: &sessionTestSource{reader: reader}})
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, owner.Close()) })
	request := toolscontract.NodeCatalogRequest{IdentityOnly: true, Kinds: []basetypes.NodeKind{basetypes.KindFunction}, CatalogPage: toolscontract.CatalogPage{Limit: 1}}
	var first []byte
	for run := range 2 {
		require.NoError(t, owner.WithService(t.Context(), func(service *Service) error {
			got, err := service.QueryNodes(t.Context(), request)
			require.NoError(t, err)
			require.True(t, got.Truncated)
			require.Equal(t, 1, got.NextOffset)
			data, err := json.Marshal(got)
			require.NoError(t, err)
			if run == 0 {
				first = data
			} else {
				require.Equal(t, string(first), string(data))
			}
			got.Nodes[0].Name = "consumer mutation"
			require.Equal(t, run, service.QueryCacheStats(toolscontract.QueryNodesName).CacheHits)
			return nil
		}))
	}
	require.Equal(t, int32(1), reader.reads.Load())
	request.Offset = 1
	require.NoError(t, owner.WithService(t.Context(), func(service *Service) error {
		second, err := service.QueryNodes(t.Context(), request)
		require.NoError(t, err)
		require.Equal(t, "b", second.Nodes[0].ID)
		request.RepoPrefix = " repo "
		foreign, err := service.QueryNodes(t.Context(), request)
		require.NoError(t, err)
		require.Empty(t, foreign.Nodes)
		return nil
	}))
	require.Equal(t, int32(3), reader.reads.Load())
	request.RepoPrefix, request.Offset, request.IdentityOnly = "", 0, false
	for range 2 {
		require.NoError(t, owner.WithService(t.Context(), func(service *Service) error { _, err := service.QueryNodes(t.Context(), request); return err }))
	}
	require.Equal(t, int32(5), reader.reads.Load())
}

// TestCatalogCacheInvalidatesSnapshotsAndRetriesErrors keeps mutations, pinned identities and cancellations authoritative.
func TestCatalogCacheInvalidatesSnapshotsAndRetriesErrors(t *testing.T) {
	reader := &catalogCacheReader{Graph: graph_memory.New()}
	require.NoError(t, reader.AddNodeContext(t.Context(), &basetypes.Node{ID: "a", Kind: basetypes.KindFunction}))
	owner, err := NewSession(SessionConfig{Source: &sessionTestSource{reader: reader}})
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, owner.Close()) })
	request := toolscontract.NodeCatalogRequest{IdentityOnly: true}
	load := func() toolscontract.NodeCatalogResult {
		var got toolscontract.NodeCatalogResult
		require.NoError(t, owner.WithService(t.Context(), func(service *Service) error {
			var err error
			got, err = service.QueryNodes(t.Context(), request)
			return err
		}))
		return got
	}
	before := load()
	require.NoError(t, reader.AddNodeContext(t.Context(), &basetypes.Node{ID: "b", Kind: basetypes.KindFunction}))
	after := load()
	require.NotEqual(t, before.SnapshotIdentity, after.SnapshotIdentity)
	require.Equal(t, []string{"a", "b"}, []string{after.Nodes[0].ID, after.Nodes[1].ID})
	request.ExpectedSnapshotIdentity = before.SnapshotIdentity
	require.NoError(t, owner.WithService(t.Context(), func(service *Service) error {
		_, err := service.QueryNodes(t.Context(), request)
		require.ErrorIs(t, err, toolscontract.ErrRevisionMismatch)
		return nil
	}))
	request.ExpectedSnapshotIdentity, request.Offset = "", 1
	reader.failure = errors.New("catalog unavailable")
	require.NoError(t, owner.WithService(t.Context(), func(service *Service) error {
		_, err := service.QueryNodes(t.Context(), request)
		require.ErrorIs(t, err, reader.failure)
		return nil
	}))
	reader.failure = nil
	require.Equal(t, "b", load().Nodes[0].ID)
	require.Equal(t, int32(4), reader.reads.Load())
	require.NoError(t, owner.WithService(t.Context(), func(service *Service) error {
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		_, err := service.QueryNodes(ctx, request)
		require.ErrorIs(t, err, context.Canceled)
		return nil
	}))
}
