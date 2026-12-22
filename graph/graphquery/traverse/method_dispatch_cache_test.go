package traverse

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/graph/graphquery"
	"github.com/winezer0/codeindex/internal/snapshotcache"
	"github.com/winezer0/parser/basetypes"
)

type dispatchCacheReader struct {
	*graph_memory.Graph
	builds                int
	identityErr, buildErr error
}

// SnapshotIdentityContext exposes identity failures before projection lookup.
func (reader *dispatchCacheReader) SnapshotIdentityContext(ctx context.Context) (string, error) {
	if reader.identityErr != nil {
		return "", reader.identityErr
	}
	return reader.Graph.SnapshotIdentityContext(ctx)
}

// MethodDispatchInputsContext records real projection reads and retryable backend errors.
func (reader *dispatchCacheReader) MethodDispatchInputsContext(ctx context.Context) ([]*basetypes.Node, []*basetypes.Edge, error) {
	reader.builds++
	if reader.buildErr != nil {
		return nil, nil, reader.buildErr
	}
	return reader.Graph.MethodDispatchInputsContext(ctx)
}

type revisionOnlyDispatchReader struct {
	graph_store.ContextQueryReader
	graph_store.ContextProjectionRevisionReader
	graph_store.ContextMethodDispatchReader
}

// TestMethodDispatchCacheInvalidatesOwnersAndOverlays protects identical-count snapshot replacements.
func TestMethodDispatchCacheInvalidatesOwnersAndOverlays(t *testing.T) {
	cache := NewMethodDispatchCache("test-query")
	t.Cleanup(cache.Close)
	first := &dispatchCacheReader{Graph: graph_memory.New()}
	second := &dispatchCacheReader{Graph: graph_memory.New()}
	for _, reader := range []*dispatchCacheReader{first, second} {
		require.NoError(t, reader.AddNodeContext(t.Context(), &basetypes.Node{ID: "type", Kind: basetypes.KindType, Name: "Type"}))
	}
	before, err := cache.load(t.Context(), first)
	require.NoError(t, err)
	hit, err := cache.load(t.Context(), first)
	require.NoError(t, err)
	require.Same(t, before, hit)
	require.Equal(t, 1, first.builds)
	reopened, err := cache.load(t.Context(), second)
	require.NoError(t, err)
	require.NotSame(t, before, reopened)
	require.Equal(t, before.InputCount(), reopened.InputCount())
	revision, err := graph_store.CurrentAnalysisRevision(t.Context(), first)
	require.NoError(t, err)
	var previous *MethodDispatchProjector
	for _, name := range []string{"overlay-one", "overlay-two"} {
		view, err := NewGraphViewWithFacts(first, graphquery.EnrichedFactSet{Revision: revision.CacheKey(), Nodes: []*basetypes.Node{{ID: "overlay", Kind: basetypes.KindType, Name: name}}})
		require.NoError(t, err)
		projection, err := cache.load(t.Context(), view.ContextReader())
		require.NoError(t, err)
		if previous != nil {
			require.NotSame(t, previous, projection)
			require.Equal(t, previous.InputCount(), projection.InputCount())
		}
		previous = projection
	}
	require.NoError(t, first.AddNodeContext(t.Context(), &basetypes.Node{ID: "new-type", Kind: basetypes.KindType, Name: "New"}))
	mutated, err := cache.load(t.Context(), first)
	require.NoError(t, err)
	require.NotSame(t, before, mutated)
	require.Equal(t, before.InputCount()+1, mutated.InputCount())
}

// TestMethodDispatchCachePreservesErrorsAndBypassesRevisionOnlyReaders checks incomplete identity boundaries.
func TestMethodDispatchCachePreservesErrorsAndBypassesRevisionOnlyReaders(t *testing.T) {
	cache := NewMethodDispatchCache("test-query")
	reader := &dispatchCacheReader{Graph: graph_memory.New()}
	failure := errors.New("projection read failed")
	reader.identityErr = failure
	_, err := cache.load(t.Context(), reader)
	require.ErrorIs(t, err, failure)
	require.Zero(t, reader.builds)
	reader.identityErr, reader.buildErr = nil, failure
	_, err = cache.load(t.Context(), reader)
	require.ErrorIs(t, err, failure)
	reader.buildErr = nil
	_, err = cache.load(t.Context(), reader)
	require.NoError(t, err)
	require.Equal(t, 2, reader.builds)
	custom := revisionOnlyDispatchReader{reader, reader, reader}
	first, err := cache.load(t.Context(), custom)
	require.NoError(t, err)
	second, err := cache.load(t.Context(), custom)
	require.NoError(t, err)
	require.NotSame(t, first, second)
	cache.Close()
	_, err = cache.load(t.Context(), reader)
	require.ErrorIs(t, err, snapshotcache.ErrClosed)
}
