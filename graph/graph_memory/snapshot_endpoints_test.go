package graph_memory

import (
	"errors"
	"fmt"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// snapshotEndpointFixture creates a registered graph with independent canonical identities.
func snapshotEndpointFixture(t *testing.T) (*Graph, []*basetypes.Node) {
	t.Helper()
	const label = "snapshot-endpoints"
	graph := New()
	scopeID := registerMemoryTestScope(t, graph, label)
	nodes := make([]*basetypes.Node, 3)
	for i, name := range []string{"Caller", "Target", "Candidate"} {
		nodes[i] = canonicalMemoryTestNode(stampMemoryTestNode(&basetypes.Node{
			Kind: basetypes.KindFunction, Name: name, FilePath: "main.go", StartLine: i + 1, ScopeID: scopeID,
		}, label))
	}
	require.NoError(t, graph.AddBatchContext(t.Context(), nodes, nil))
	return graph, nodes
}

// assertSnapshotEndpointParity checks complete errors and public sentinel identities.
func assertSnapshotEndpointParity(t *testing.T, graph *Graph, edges []*basetypes.Edge) {
	t.Helper()
	want := graph.validateEdgeEndpoints(nil, edges)
	got := graph.validateSnapshotEdgeEndpoints(len(graph.allNodes()), edges)
	require.Equal(t, fmt.Sprint(want), fmt.Sprint(got))
	for _, sentinel := range []error{graph_store.ErrPersistedEdgeEndpoint, graph_store.ErrProjectionEdgePersistence} {
		require.Equal(t, errors.Is(want, sentinel), errors.Is(got, sentinel))
	}
}

// TestSnapshotEndpointCollectionEquivalence preserves normal, invalid, and error-precedence behavior.
func TestSnapshotEndpointCollectionEquivalence(t *testing.T) {
	graph, nodes := snapshotEndpointFixture(t)
	resolved := &basetypes.Edge{From: nodes[0].ID, To: nodes[1].ID, Kind: basetypes.EdgeCalls}
	unresolved := basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "External", ScopeID: nodes[0].ScopeID}.ToNodeID()
	unscoped := basetypes.ToNode{NodeKind: basetypes.KindModule, Name: "external/package"}.ToNodeID()
	missing := *nodes[2]
	missing.StartLine = 99
	missing.InitNodeID()
	malformed := &basetypes.Edge{From: "NODE::malformed", To: nodes[1].ID, Kind: basetypes.EdgeCalls}
	projection := &basetypes.Edge{From: nodes[0].ID, To: nodes[1].ID, Kind: basetypes.EdgeMethodDispatchTo}
	for _, test := range []struct {
		name  string
		edges []*basetypes.Edge
	}{
		{name: "nil edges"},
		{name: "nil edge", edges: []*basetypes.Edge{nil}},
		{name: "resolved", edges: []*basetypes.Edge{resolved}},
		{name: "repeated resolved", edges: []*basetypes.Edge{resolved, nil, resolved}},
		{name: "unresolved target", edges: []*basetypes.Edge{{From: nodes[0].ID, To: unresolved, Kind: basetypes.EdgeCalls}}},
		{name: "unscoped unresolved target", edges: []*basetypes.Edge{{From: nodes[0].ID, To: unscoped, Kind: basetypes.EdgeDependsOnModule}}},
		{name: "unresolved source", edges: []*basetypes.Edge{{From: unresolved, To: nodes[1].ID, Kind: basetypes.EdgeCalls}}},
		{name: "empty endpoint", edges: []*basetypes.Edge{{From: nodes[0].ID, Kind: basetypes.EdgeCalls}}},
		{name: "missing source", edges: []*basetypes.Edge{{From: missing.ID, To: nodes[1].ID, Kind: basetypes.EdgeCalls}}},
		{name: "missing target with candidate", edges: []*basetypes.Edge{{From: nodes[0].ID, To: missing.ID, Kind: basetypes.EdgeCalls}}},
		{name: "projection precedes malformed", edges: []*basetypes.Edge{malformed, projection}},
		{name: "malformed precedes missing", edges: []*basetypes.Edge{{From: nodes[0].ID, To: missing.ID, Kind: basetypes.EdgeCalls}, malformed}},
	} {
		t.Run(test.name, func(t *testing.T) { assertSnapshotEndpointParity(t, graph, test.edges) })
	}
	opaque := []*basetypes.Edge{{From: "opaque-source", To: "opaque-target", Kind: basetypes.EdgeCalls}}
	assertSnapshotEndpointParity(t, New(), opaque)
}

// TestSnapshotEndpointPrimaryKeys retains lookup behavior when public node pointers were changed.
func TestSnapshotEndpointPrimaryKeys(t *testing.T) {
	for _, mode := range []string{"changed ID old key", "changed ID new endpoint", "duplicate pointer keys", "wrong shard", "wrong shard unchanged ID", "secondary only", "nil primary"} {
		t.Run(mode, func(t *testing.T) {
			graph, nodes := snapshotEndpointFixture(t)
			target := nodes[1]
			key := target.ID
			edge := &basetypes.Edge{From: nodes[0].ID, To: key, Kind: basetypes.EdgeCalls}
			switch mode {
			case "changed ID old key", "changed ID new endpoint", "wrong shard":
				target.StartLine = 42
				target.InitNodeID()
				if mode == "changed ID new endpoint" {
					edge.To = target.ID
				}
				if mode == "wrong shard" {
					delete(graph.shardFor(key).nodes, key)
					graph.shards[(shardIdx(key)+1)%numShards].nodes[key] = target
				}
			case "duplicate pointer keys":
				alias := *target
				alias.StartLine = 42
				alias.InitNodeID()
				graph.shardFor(alias.ID).nodes[alias.ID] = target
				edge.To = alias.ID
			case "wrong shard unchanged ID":
				delete(graph.shardFor(key).nodes, key)
				graph.shards[(shardIdx(key)+1)%numShards].nodes[key] = target
			case "secondary only":
				delete(graph.shardFor(key).nodes, key)
			case "nil primary":
				graph.shardFor(key).nodes[key] = nil
			}
			assertSnapshotEndpointParity(t, graph, []*basetypes.Edge{edge, edge})
			want := graph.validateEdgeEndpoints(nil, []*basetypes.Edge{edge})
			if mode == "wrong shard" || mode == "secondary only" || mode == "nil primary" {
				require.ErrorIs(t, want, graph_store.ErrPersistedEdgeEndpoint)
			} else {
				require.NoError(t, want)
			}
			// Model an existing graph whose public node pointers or indexes were changed.
			graph.addEdge(edge)
			_, err := graph.cloneIndexedReadSnapshot(t.Context())
			require.Equal(t, fmt.Sprint(want), fmt.Sprint(err))
		})
	}
}

// TestSnapshotEndpointCollectionDenseAndSparse compares both collection paths on existing fixtures.
func TestSnapshotEndpointCollectionDenseAndSparse(t *testing.T) {
	for _, mode := range []string{"repeated-resolved", "unique-unresolved"} {
		for _, count := range []int{4, 2048} {
			t.Run(fmt.Sprintf("%s/%d", mode, count), func(t *testing.T) {
				graph, _, edges := memoryEndpointCapacityFixture(t, mode, count)
				assertSnapshotEndpointParity(t, graph, edges)
				require.NoError(t, graph.validateSnapshotEdgeEndpoints(len(graph.allNodes()), edges))
			})
		}
	}
}

// BenchmarkSnapshotEndpointCollection compares snapshot collection with the retained write path.
func BenchmarkSnapshotEndpointCollection(b *testing.B) {
	for _, mode := range []string{"repeated-resolved", "unique-unresolved"} {
		for _, count := range []int{4, 2048} {
			graph, _, edges := memoryEndpointCapacityFixture(b, mode, count)
			nodeCount := len(graph.allNodes())
			for _, check := range []struct {
				name string
				run  func() error
			}{
				{name: "write", run: func() error { return graph.validateEdgeEndpoints(nil, edges) }},
				{name: "snapshot", run: func() error { return graph.validateSnapshotEdgeEndpoints(nodeCount, edges) }},
			} {
				b.Run(fmt.Sprintf("%s/%d/%s", mode, count, check.name), func(b *testing.B) {
					b.ReportAllocs()
					b.ResetTimer()
					for range b.N {
						if err := check.run(); err != nil {
							b.Fatal(err)
						}
					}
				})
			}
		}
	}
}
