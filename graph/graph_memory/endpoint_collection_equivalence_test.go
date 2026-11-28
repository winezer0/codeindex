package graph_memory

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// frozenMemoryEdgeEndpoints preserves endpoint collection before classification reuse.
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
			if id == "" || basetypes.IsCanonicalUnresolvedTarget(id) {
				continue
			}
			if _, exists := seen[id]; exists {
				continue
			}
			seen[id] = struct{}{}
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
	unresolved := basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "External", ScopeID: scopeID}.ToNodeID()
	unscopedUnresolved := basetypes.ToNode{NodeKind: basetypes.KindModule, Name: "external/package"}.ToNodeID()
	valid := &basetypes.Edge{From: caller.ID, To: target.ID, Kind: basetypes.EdgeCalls}
	unresolvedEdge := &basetypes.Edge{From: caller.ID, To: unresolved, Kind: basetypes.EdgeCalls}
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
		{name: "unscoped unresolved target", graph: graph, edges: []*basetypes.Edge{{From: caller.ID, To: unscopedUnresolved, Kind: basetypes.EdgeDependsOnModule}}},
		{name: "unresolved source", graph: graph, edges: []*basetypes.Edge{{From: unresolved, To: target.ID, Kind: basetypes.EdgeCalls}}},
		{name: "unresolved source after target reuse", graph: graph, edges: []*basetypes.Edge{unresolvedEdge, {From: unresolved, To: target.ID, Kind: basetypes.EdgeCalls}}},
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
