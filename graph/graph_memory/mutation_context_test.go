package graph_memory

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_store"
	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/parser/basetypes"
)

var _ graph_store.MutationWriter = (*Graph)(nil)

type cancelOnThirdCheckContext struct {
	context.Context
	checks int
	done   chan struct{}
}

func (c *cancelOnThirdCheckContext) Err() error {
	c.checks++
	if c.checks >= 3 {
		if c.checks == 3 {
			close(c.done)
		}
		return context.Canceled
	}
	return nil
}

func (c *cancelOnThirdCheckContext) Done() <-chan struct{} {
	return c.done
}

func TestMutationWriterHonorsCancellation(t *testing.T) {
	g := New()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := g.AddNodeContext(ctx, &basetypes.Node{ID: "cancelled"}); !errors.Is(err, context.Canceled) {
		t.Fatalf("AddNodeContext error = %v, want context.Canceled", err)
	}
	if got := graph_testutil.NodeCount(t, context.Background(), g); got != 0 {
		t.Fatalf("cancelled mutation inserted %d nodes", got)
	}
}

func TestApplyEdgeMutationContextChecksCancellationAfterLock(t *testing.T) {
	g := New()
	ctx := &cancelOnThirdCheckContext{Context: context.Background(), done: make(chan struct{})}
	result, err := g.ApplyEdgeMutationContext(ctx, basetypes.EdgeMutation{
		UpsertEdges: []*basetypes.Edge{{From: "a", To: "b", Kind: basetypes.EdgeCalls}},
	})
	if !errors.Is(err, context.Canceled) || result != (basetypes.EdgeMutationResult{}) {
		t.Fatalf("result, error = %#v, %v, want zero result and context.Canceled", result, err)
	}
	if edges, readErr := g.GetOutEdgesContext(context.Background(), "a"); readErr != nil || len(edges) != 0 {
		t.Fatalf("cancelled mutation edges, error = %#v, %v", edges, readErr)
	}
}
func TestAddEdgeContextRejectsProjectionEdge(t *testing.T) {
	g := New()
	err := g.AddEdgeContext(context.Background(), &basetypes.Edge{From: "a", To: "b", Kind: basetypes.EdgeMethodDispatchTo})
	if !errors.Is(err, graph_store.ErrProjectionEdgePersistence) {
		t.Fatalf("error = %v", err)
	}
}

func TestScopedEdgeEndpointValidationReportsExactMissingIdentity(t *testing.T) {
	ctx := context.Background()
	graph := New()
	label := "endpoint-validation"
	scopeID := registerMemoryTestScope(t, graph, label)
	makeNode := func(name string, line int) *basetypes.Node {
		return canonicalMemoryTestNode(stampMemoryTestNode(&basetypes.Node{
			Kind: basetypes.KindFunction, Name: name, FilePath: "main.go",
			StartLine: line, ScopeID: scopeID,
		}, label))
	}
	caller := makeNode("Caller", 1)
	candidate := makeNode("Missing", 5)
	if err := graph.AddNodeContext(ctx, caller); err != nil {
		t.Fatal(err)
	}
	if err := graph.AddNodeContext(ctx, candidate); err != nil {
		t.Fatal(err)
	}

	missingTarget := basetypes.ToNode{
		NodeKind: basetypes.KindFunction, Name: "Missing", FilePath: "main.go",
		StartLine: 99, ScopeID: scopeID, IsResolved: true,
	}.NativeNodeID()
	err := graph.AddEdgeContext(ctx, &basetypes.Edge{
		From: caller.ID, To: missingTarget, Kind: basetypes.EdgeCalls,
	})
	if !errors.Is(err, graph_store.ErrPersistedEdgeEndpoint) {
		t.Fatalf("error = %v, want missing endpoint error", err)
	}
	want := fmt.Sprintf("%s: kind=%s from=%q missing to node %q", graph_store.ErrPersistedEdgeEndpoint, basetypes.EdgeCalls, caller.ID, missingTarget)
	if err.Error() != want {
		t.Fatalf("missing endpoint diagnostics=%q, want %q", err, want)
	}
}

func TestScopedAddBatchAcceptsSameBatchEndpoints(t *testing.T) {
	ctx := context.Background()
	graph := New()
	label := "same-batch-endpoints"
	scopeID := registerMemoryTestScope(t, graph, label)
	makeNode := func(name string, line int) *basetypes.Node {
		return canonicalMemoryTestNode(stampMemoryTestNode(&basetypes.Node{
			Kind: basetypes.KindFunction, Name: name, FilePath: "main.go",
			StartLine: line, ScopeID: scopeID,
		}, label))
	}
	caller, callee := makeNode("Caller", 1), makeNode("Callee", 5)
	if err := graph.AddBatchContext(ctx, []*basetypes.Node{caller, callee}, []*basetypes.Edge{{
		From: caller.ID, To: callee.ID, Kind: basetypes.EdgeCalls,
	}}); err != nil {
		t.Fatalf("same-batch scoped edge: %v", err)
	}
	if got := graph_testutil.EdgeCount(t, ctx, graph); got != 1 {
		t.Fatalf("edge count = %d, want 1", got)
	}
}

// TestMutationContextRejectsProjectionEdgesAcrossWritePaths protects every edge mutation boundary.
func TestMutationContextRejectsProjectionEdgesAcrossWritePaths(t *testing.T) {
	ctx := context.Background()
	projectionKinds := []basetypes.EdgeKind{
		basetypes.EdgeMethodDispatchTo,
		basetypes.EdgeRouteToHandler,
		basetypes.EdgeAccessesField,
		basetypes.EdgeCoveredBy,
	}
	for _, kind := range projectionKinds {
		t.Run(string(kind), func(t *testing.T) {
			edge := &basetypes.Edge{From: "a", To: "b", Kind: kind}
			oldKey := basetypes.EdgeKeyOf(edge)
			for _, test := range []struct {
				name string
				call func(*Graph) error
			}{
				{"add-batch", func(g *Graph) error { return g.AddBatchContext(ctx, nil, []*basetypes.Edge{edge}) }},
				{"set-provenance", func(g *Graph) error {
					_, err := g.SetEdgeProvenanceContext(ctx, edge, basetypes.OriginLSPResolved)
					return err
				}},
				{"persist-attributes", func(g *Graph) error { return g.PersistEdgeAttributesContext(ctx, edge) }},
				{"reindex", func(g *Graph) error { return g.ReindexEdgeByKeyContext(ctx, oldKey, edge) }},
				{"reindex-batch", func(g *Graph) error {
					return g.ReindexEdgesContext(ctx, []graph_store.EdgeReindex{{Edge: edge, OldKey: &oldKey}})
				}},
				{"provenance-batch", func(g *Graph) error {
					_, err := g.SetEdgeProvenanceBatchContext(ctx, []graph_store.EdgeProvenanceUpdate{{Edge: edge}})
					return err
				}},
			} {
				t.Run(test.name, func(t *testing.T) {
					if err := test.call(New()); !errors.Is(err, graph_store.ErrProjectionEdgePersistence) {
						t.Fatalf("error = %v", err)
					}
				})
			}
		})
	}
}
func TestContextReaderPropagatesCancellation(t *testing.T) {
	g := New()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := g.AllNodesContext(ctx)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("AllNodesContext error = %v, want context.Canceled", err)
	}
}
