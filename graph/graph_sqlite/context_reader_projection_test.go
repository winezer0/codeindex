package graph_sqlite

import (
	"context"
	"fmt"
	"path/filepath"
	"runtime"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"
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
