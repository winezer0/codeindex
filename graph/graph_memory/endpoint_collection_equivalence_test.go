package graph_memory

import (
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/parser/basetypes"
)

// frozenMemoryEdgeEndpoints preserves H19's original endpoint collection and capacity.
func frozenMemoryEdgeEndpoints(g *Graph, batchNodes []*basetypes.Node, edges []*basetypes.Edge) error {
	if !g.scopedMode() {
		for _, node := range batchNodes {
			if node != nil && node.ScopeID != "" {
				goto scoped
			}
		}
		return nil
	}
scoped:
	nodes := make(map[string]*basetypes.Node, len(batchNodes)+len(edges)*2)
	for _, node := range batchNodes {
		if node != nil && node.ID != "" {
			nodes[node.ID] = node
		}
	}
	ids := make([]string, 0, len(edges)*2)
	seen := make(map[string]struct{}, len(edges)*2)
	for _, edge := range edges {
		if edge == nil {
			continue
		}
		for _, id := range []string{edge.From, edge.To} {
			if id == "" {
				continue
			}
			if _, exists := seen[id]; exists {
				continue
			}
			seen[id] = struct{}{}
			if basetypes.IsCanonicalUnresolvedTarget(id) {
				continue
			}
			ids = append(ids, id)
		}
	}
	for id, node := range g.getNodesByIDs(ids) {
		nodes[id] = node
	}
	if err := graph_store.ValidateScopedEdgeEndpoints(nodes, edges); err != nil {
		if !errors.Is(err, graph_store.ErrPersistedEdgeEndpoint) {
			return err
		}
		allNodes := g.allNodes()
		nodes = make(map[string]*basetypes.Node, len(allNodes)+len(batchNodes))
		for _, node := range allNodes {
			if node != nil {
				nodes[node.ID] = node
			}
		}
		for _, node := range batchNodes {
			if node != nil && node.ID != "" {
				nodes[node.ID] = node
			}
		}
		return graph_store.ValidateScopedEdgeEndpoints(nodes, edges)
	}
	return nil
}

// assertMemoryEndpointCollectionParity checks complete errors and sentinel identity.
func assertMemoryEndpointCollectionParity(t *testing.T, g *Graph, batch []*basetypes.Node, edges []*basetypes.Edge) {
	t.Helper()
	want := frozenMemoryEdgeEndpoints(g, batch, edges)
	got := g.validateEdgeEndpoints(batch, edges)
	if (got == nil) != (want == nil) || fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("endpoint error = %v, frozen error = %v", got, want)
	}
	for _, sentinel := range []error{graph_store.ErrPersistedEdgeEndpoint, graph_store.ErrProjectionEdgePersistence} {
		if errors.Is(got, sentinel) != errors.Is(want, sentinel) {
			t.Fatalf("classification for %v differs: got %v, frozen %v", sentinel, got, want)
		}
	}
}

// TestMemoryEndpointCollectionEquivalence protects collection and fallback behavior.
func TestMemoryEndpointCollectionEquivalence(t *testing.T) {
	const label = "endpoint-collection-equivalence"
	graph := New()
	scopeID := registerMemoryTestScope(t, graph, label)
	makeNode := func(name string, line int) *basetypes.Node {
		return canonicalMemoryTestNode(stampMemoryTestNode(&basetypes.Node{
			Kind: basetypes.KindFunction, Name: name, FilePath: "main.go",
			StartLine: line, ScopeID: scopeID,
		}, label))
	}
	caller, target := makeNode("Caller", 1), makeNode("Target", 2)
	candidate, missing := makeNode("Candidate", 3), makeNode("Candidate", 99)
	batchTarget := makeNode("BatchTarget", 4)
	for _, node := range []*basetypes.Node{caller, target, candidate} {
		if err := graph.AddNodeContext(context.Background(), node); err != nil {
			t.Fatal(err)
		}
	}
	unresolved := basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "External", ScopeID: scopeID}
	unresolved.ID = unresolved.NativeNodeID()
	unscopedUnresolved := basetypes.ToNode{NodeKind: basetypes.KindModule, Name: "external/package"}
	unscopedUnresolved.ID = unscopedUnresolved.NativeNodeID()
	valid := &basetypes.Edge{From: caller.ID, To: target.ID, Kind: basetypes.EdgeCalls}
	unresolvedEdge := &basetypes.Edge{From: caller.ID, To: unresolved.ID, UnresolvedTarget: unresolved.Clone(), Kind: basetypes.EdgeCalls}
	malformed := &basetypes.Edge{From: "NODE::malformed", To: target.ID, Kind: basetypes.EdgeCalls}
	missingEdge := &basetypes.Edge{From: caller.ID, To: missing.ID, Kind: basetypes.EdgeCalls}
	projection := &basetypes.Edge{From: caller.ID, To: target.ID, Kind: basetypes.EdgeMethodDispatchTo}
	cases := []struct {
		name  string
		graph *Graph
		batch []*basetypes.Node
		edges []*basetypes.Edge
	}{
		{name: "scoped nil", graph: graph},
		{name: "scoped nil edge", graph: graph, edges: []*basetypes.Edge{nil}},
		{name: "resolved", graph: graph, edges: []*basetypes.Edge{valid}},
		{name: "repeated resolved", graph: graph, edges: []*basetypes.Edge{valid, valid, nil, valid}},
		{name: "unresolved", graph: graph, edges: []*basetypes.Edge{unresolvedEdge}},
		{name: "repeated unresolved", graph: graph, edges: []*basetypes.Edge{unresolvedEdge, unresolvedEdge, valid, unresolvedEdge}},
		{name: "unscoped unresolved target", graph: graph, edges: []*basetypes.Edge{{From: caller.ID, To: unscopedUnresolved.ID, UnresolvedTarget: unscopedUnresolved.Clone(), Kind: basetypes.EdgeDependsOnModule}}},
		{name: "unresolved source", graph: graph, edges: []*basetypes.Edge{{From: unresolved.ID, UnresolvedSource: unresolved.Clone(), To: target.ID, Kind: basetypes.EdgeCalls}}},
		{name: "unresolved source after target reuse", graph: graph, edges: []*basetypes.Edge{unresolvedEdge, {From: unresolved.ID, UnresolvedSource: unresolved.Clone(), To: target.ID, Kind: basetypes.EdgeCalls}}},
		{name: "empty endpoints", graph: graph, edges: []*basetypes.Edge{{Kind: basetypes.EdgeCalls}}},
		{name: "empty target", graph: graph, edges: []*basetypes.Edge{{From: caller.ID, Kind: basetypes.EdgeCalls}}},
		{name: "malformed repeated source", graph: graph, edges: []*basetypes.Edge{malformed, malformed}},
		{name: "malformed repeated target", graph: graph, edges: []*basetypes.Edge{{From: caller.ID, To: "UNRS::malformed", Kind: basetypes.EdgeCalls}, {From: target.ID, To: "UNRS::malformed", Kind: basetypes.EdgeCalls}}},
		{name: "missing source", graph: graph, edges: []*basetypes.Edge{{From: missing.ID, To: target.ID, Kind: basetypes.EdgeCalls}}},
		{name: "missing target one fallback candidate", graph: graph, edges: []*basetypes.Edge{missingEdge}},
		{name: "missing target zero fallback candidates", graph: graph, edges: []*basetypes.Edge{{From: caller.ID, To: batchTarget.ID, Kind: basetypes.EdgeCalls}}},
		{name: "projection precedes malformed", graph: graph, edges: []*basetypes.Edge{malformed, projection}},
		{name: "malformed precedes missing", graph: graph, edges: []*basetypes.Edge{missingEdge, malformed}},
		{name: "scoped same batch target", graph: graph, batch: []*basetypes.Node{nil, batchTarget}, edges: []*basetypes.Edge{{From: caller.ID, To: batchTarget.ID, Kind: basetypes.EdgeCalls}}},
		{name: "first scoped same batch", graph: New(), batch: []*basetypes.Node{caller, target}, edges: []*basetypes.Edge{valid, valid}},
		{name: "first scoped batch missing", graph: New(), batch: []*basetypes.Node{caller, nil, {ID: ""}}, edges: []*basetypes.Edge{missingEdge}},
		{name: "unscoped opaque accepted", graph: New(), edges: []*basetypes.Edge{{From: "opaque-from", To: "opaque-to", Kind: basetypes.EdgeCalls}}},
		{name: "unscoped batch remains unscoped", graph: New(), batch: []*basetypes.Node{nil, {ID: "opaque-from"}}, edges: []*basetypes.Edge{{From: "opaque-from", To: "opaque-to", Kind: basetypes.EdgeCalls}}},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			assertMemoryEndpointCollectionParity(t, test.graph, test.batch, test.edges)
		})
	}
}

// TestMemoryEndpointCollectionCallIsolation preserves new graph contents per call.
func TestMemoryEndpointCollectionCallIsolation(t *testing.T) {
	const label = "endpoint-collection-call-isolation"
	graph := New()
	scopeID := registerMemoryTestScope(t, graph, label)
	caller := canonicalMemoryTestNode(stampMemoryTestNode(&basetypes.Node{
		Kind: basetypes.KindFunction, Name: "Caller", FilePath: "main.go", StartLine: 1, ScopeID: scopeID,
	}, label))
	target := canonicalMemoryTestNode(stampMemoryTestNode(&basetypes.Node{
		Kind: basetypes.KindFunction, Name: "Target", FilePath: "target.go", StartLine: 2, ScopeID: scopeID,
	}, label))
	if err := graph.AddNodeContext(context.Background(), caller); err != nil {
		t.Fatal(err)
	}
	edges := []*basetypes.Edge{{From: caller.ID, To: target.ID, Kind: basetypes.EdgeCalls}}
	assertMemoryEndpointCollectionParity(t, graph, nil, edges)
	if err := graph.AddNodeContext(context.Background(), target); err != nil {
		t.Fatal(err)
	}
	assertMemoryEndpointCollectionParity(t, graph, nil, edges)
	if _, _, err := graph.EvictFileContext(context.Background(), target.FilePath); err != nil {
		t.Fatal(err)
	}
	assertMemoryEndpointCollectionParity(t, graph, nil, edges)
}

// TestMemoryEndpointCapacityPrecedence keeps duplicate-batch and fallback precedence.
func TestMemoryEndpointCapacityPrecedence(t *testing.T) {
	const label = "endpoint-capacity-precedence"
	graph := New()
	scopeID := registerMemoryTestScope(t, graph, label)
	makeNode := func(name string, line int) *basetypes.Node {
		return canonicalMemoryTestNode(stampMemoryTestNode(&basetypes.Node{
			Kind: basetypes.KindFunction, Name: name, FilePath: "main.go",
			StartLine: line, ScopeID: scopeID,
		}, label))
	}
	caller, candidate := makeNode("Caller", 1), makeNode("Candidate", 2)
	require.NoError(t, graph.AddBatchContext(t.Context(), []*basetypes.Node{caller, candidate}, nil))
	changed := *candidate
	changed.Name = "Different"
	missing := makeNode("Candidate", 99)
	edge := &basetypes.Edge{From: caller.ID, To: missing.ID, Kind: basetypes.EdgeCalls}
	for _, test := range []struct {
		name  string
		batch []*basetypes.Node
	}{
		{name: "existing candidate"},
		{name: "batch replaces existing", batch: []*basetypes.Node{&changed}},
		{name: "duplicate last removes candidate", batch: []*basetypes.Node{candidate, nil, &changed}},
		{name: "duplicate last restores candidate", batch: []*basetypes.Node{&changed, {ID: ""}, candidate}},
	} {
		t.Run(test.name, func(t *testing.T) {
			assertMemoryEndpointCollectionParity(t, graph, test.batch, []*basetypes.Edge{edge})
			err := graph.validateEdgeEndpoints(test.batch, []*basetypes.Edge{edge})
			require.ErrorIs(t, err, graph_store.ErrPersistedEdgeEndpoint)
			require.EqualError(t, err, fmt.Sprintf("%s: kind=%s from=%q missing to node %q", graph_store.ErrPersistedEdgeEndpoint, edge.Kind, edge.From, edge.To))
			// Successful lookup still accepts a colliding incoming pointer without replacing storage.
			resolved := &basetypes.Edge{From: caller.ID, To: candidate.ID, Kind: basetypes.EdgeCalls}
			assertMemoryEndpointCollectionParity(t, graph, test.batch, []*basetypes.Edge{resolved})
			require.NoError(t, graph.validateEdgeEndpoints(test.batch, []*basetypes.Edge{resolved}))
			stored, err := graph.GetNodeContext(t.Context(), candidate.ID)
			require.NoError(t, err)
			require.Same(t, candidate, stored)
			require.Equal(t, "Candidate", stored.Name)
			require.Equal(t, "Different", changed.Name)
		})
	}
}

// memoryEndpointCapacityFixture retains unique edge identities despite few endpoint hits.
func memoryEndpointCapacityFixture(tb testing.TB, mode string, edgeCount int) (*Graph, []*basetypes.Node, []*basetypes.Edge) {
	tb.Helper()
	label := "endpoint-capacity-" + mode
	repository := memoryTestRepositoryScope(label)
	scopeID, err := scope.BuildScopeID(repository.WorkspaceID, repository.RepoPrefix, ".")
	require.NoError(tb, err)
	graph := New()
	nodes := make([]*basetypes.Node, 32)
	for i := range nodes {
		nodes[i] = canonicalMemoryTestNode(stampMemoryTestNode(&basetypes.Node{
			Kind: basetypes.KindFunction, Name: fmt.Sprintf("Function%d", i),
			FilePath: "main.go", StartLine: i + 1, ScopeID: scopeID,
		}, label))
	}
	var batch []*basetypes.Node
	if mode == "clone-batch" {
		batch = nodes
	} else {
		require.NoError(tb, graph.AddBatchContext(tb.Context(), nodes, nil))
	}
	edges := make([]*basetypes.Edge, edgeCount)
	for i := range edges {
		from, to := nodes[0].ID, nodes[1].ID
		if mode == "clone-batch" {
			from, to = nodes[i%len(nodes)].ID, nodes[(i+1)%len(nodes)].ID
		}
		if mode == "unique-unresolved" {
			target := basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: fmt.Sprintf("External%d", i), ScopeID: scopeID}
			edges[i] = &basetypes.Edge{From: from, Kind: basetypes.EdgeCalls, SourceFile: "main.go", Line: i + 1, Origin: basetypes.OriginTextMatched}
			edges[i].SetTarget(target)
			continue
		}
		edges[i] = &basetypes.Edge{From: from, To: to, Kind: basetypes.EdgeCalls,
			SourceFile: "main.go", Line: i + 1, Origin: basetypes.OriginTextMatched}
	}
	return graph, batch, edges
}

// TestMemoryEndpointCapacityDifferential compares dense/repeated and sparse/unresolved writes.
func TestMemoryEndpointCapacityDifferential(t *testing.T) {
	for _, mode := range []string{"repeated-resolved", "unique-unresolved", "clone-batch"} {
		t.Run(mode, func(t *testing.T) {
			graph, batch, edges := memoryEndpointCapacityFixture(t, mode, 2048)
			assertMemoryEndpointCollectionParity(t, graph, batch, edges)
			require.NoError(t, graph.validateEdgeEndpoints(batch, edges))
			random := rand.New(rand.NewPCG(23, 47))
			for range 32 {
				mixed := append([]*basetypes.Edge(nil), edges...)
				random.Shuffle(len(mixed), func(i, j int) { mixed[i], mixed[j] = mixed[j], mixed[i] })
				mixed[random.IntN(len(mixed))] = nil
				assertMemoryEndpointCollectionParity(t, graph, batch, mixed)
				bad := *edges[random.IntN(len(edges))]
				if random.IntN(2) == 0 {
					bad.To = "UNRS::malformed"
				} else {
					bad.From = "NODE::malformed"
				}
				mixed[random.IntN(len(mixed))] = &bad
				assertMemoryEndpointCollectionParity(t, graph, batch, mixed)
			}
		})
	}
}

// TestMemoryEndpointCapacityCloneIsolation covers the full clone consumer of batch validation.
func TestMemoryEndpointCapacityCloneIsolation(t *testing.T) {
	graph, nodes, edges := memoryEndpointCapacityFixture(t, "clone-batch", 1024)
	nodes[0].Meta = map[string]any{"nested": map[string]any{"values": []any{"before"}}}
	edges[0].Meta = map[string]any{"nested": []any{map[string]any{"value": "before"}}}
	require.NoError(t, graph.AddBatchContext(t.Context(), nodes, edges))
	require.Len(t, graph.allEdges(), len(edges))
	clone, err := graph.CloneContext(t.Context())
	require.NoError(t, err)
	require.Len(t, clone.allNodes(), len(nodes))
	require.Len(t, clone.allEdges(), len(edges))
	for _, node := range nodes {
		got, err := clone.GetNodeContext(t.Context(), node.ID)
		require.NoError(t, err)
		require.Equal(t, node, got)
		require.NotSame(t, node, got)
	}
	for _, node := range nodes {
		wantOut, err := graph.GetOutEdgesContext(t.Context(), node.ID)
		require.NoError(t, err)
		gotOut, err := clone.GetOutEdgesContext(t.Context(), node.ID)
		require.NoError(t, err)
		require.ElementsMatch(t, wantOut, gotOut)
		wantIn, err := graph.GetInEdgesContext(t.Context(), node.ID)
		require.NoError(t, err)
		gotIn, err := clone.GetInEdgesContext(t.Context(), node.ID)
		require.NoError(t, err)
		require.ElementsMatch(t, wantIn, gotIn)
		for _, edge := range gotOut {
			for _, original := range wantOut {
				require.NotSame(t, original, edge)
			}
		}
	}
	clonedNode, err := clone.GetNodeContext(t.Context(), nodes[0].ID)
	require.NoError(t, err)
	clonedNode.Meta["nested"].(map[string]any)["values"].([]any)[0] = "changed"
	require.Equal(t, "before", nodes[0].Meta["nested"].(map[string]any)["values"].([]any)[0])
	clonedEdges, err := clone.GetOutEdgesContext(t.Context(), edges[0].From)
	require.NoError(t, err)
	for _, edge := range clonedEdges {
		if edge.Line == edges[0].Line {
			edge.Meta["nested"].([]any)[0].(map[string]any)["value"] = "changed"
		}
	}
	require.Equal(t, "before", edges[0].Meta["nested"].([]any)[0].(map[string]any)["value"])
}

// BenchmarkMemoryEndpointCapacity compares complete validation with the frozen H19 path.
func BenchmarkMemoryEndpointCapacity(b *testing.B) {
	for _, mode := range []string{"repeated-resolved", "unique-unresolved", "clone-batch"} {
		graph, batch, edges := memoryEndpointCapacityFixture(b, mode, 2048)
		for _, check := range []struct {
			name string
			run  func() error
		}{
			{name: "old", run: func() error { return frozenMemoryEdgeEndpoints(graph, batch, edges) }},
			{name: "actual-nodes", run: func() error { return graph.validateEdgeEndpoints(batch, edges) }},
		} {
			b.Run(strings.Join([]string{mode, check.name}, "/"), func(b *testing.B) {
				b.ReportAllocs()
				b.ResetTimer()
				for range b.N {
					require.NoError(b, check.run())
				}
			})
		}
	}
}
