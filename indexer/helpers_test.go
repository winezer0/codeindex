package indexer_test

import (
	"context"
	"testing"

	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"

	"github.com/stretchr/testify/assert"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

func FindNodesByKind(g graph_store.Store, kind basetypes.NodeKind) []*basetypes.Node {
	var out []*basetypes.Node
	for _, n := range graph_testutil.AllNodesNoT(context.Background(), g) {
		if n != nil && n.Kind == kind {
			out = append(out, n)
		}
	}
	return out
}

func FindNodesByName(g graph_store.Store, name string) []*basetypes.Node {
	var out []*basetypes.Node
	for _, n := range graph_testutil.AllNodesNoT(context.Background(), g) {
		if n != nil && n.Name == name {
			out = append(out, n)
		}
	}
	return out
}

func FindNodeByID(g graph_store.Store, id string) *basetypes.Node {
	return graph_testutil.NodeNoT(context.Background(), g, id)
}

func FindEdgesByKind(g graph_store.Store, kind basetypes.EdgeKind) []*basetypes.Edge {
	var out []*basetypes.Edge
	for _, e := range graph_testutil.AllEdgesNoT(context.Background(), g) {
		if e != nil && e.Kind == kind {
			out = append(out, e)
		}
	}
	return out
}

func FindEdgesFrom(g graph_store.Store, from string) []*basetypes.Edge {
	return graph_testutil.OutEdgesNoT(context.Background(), g, from)
}

func FindCallEdge(g graph_store.Store, from, to string) *basetypes.Edge {
	for _, e := range graph_testutil.OutEdgesNoT(context.Background(), g, from) {
		if e != nil && e.To == to && e.Kind == basetypes.EdgeCalls {
			return e
		}
	}
	return nil
}

func FindImportEdge(g graph_store.Store, from, to string) *basetypes.Edge {
	for _, e := range graph_testutil.OutEdgesNoT(context.Background(), g, from) {
		if e != nil && e.To == to && e.Kind == basetypes.EdgeImports {
			return e
		}
	}
	return nil
}

func CountUnresolved(g graph_store.Store) int {
	count := 0
	for _, e := range graph_testutil.AllEdgesNoT(context.Background(), g) {
		if e != nil && IsUnresolvedTarget(e.To) {
			count++
		}
	}
	return count
}

func IsUnresolvedTarget(to string) bool {
	return basetypes.IsUnresolvedTarget(to)
}

func AssertNodeExists(t *testing.T, g graph_store.Store, name string, kind basetypes.NodeKind) {
	t.Helper()
	nodes := FindNodesByName(g, name)
	found := false
	for _, n := range nodes {
		if n.Kind == kind {
			found = true
			break
		}
	}
	assert.True(t, found, "expected node %q with kind %q", name, kind)
}

func AssertNodeNotExists(t *testing.T, g graph_store.Store, name string) {
	t.Helper()
	nodes := FindNodesByName(g, name)
	assert.Empty(t, nodes, "expected no node named %q", name)
}

func AssertEdgeExists(t *testing.T, g graph_store.Store, from, to string, kind basetypes.EdgeKind) {
	t.Helper()
	var found bool
	for _, e := range graph_testutil.OutEdges(t, context.Background(), g, from) {
		if e != nil && e.To == to && e.Kind == kind {
			found = true
			break
		}
	}
	assert.True(t, found, "expected edge %s to %s (kind=%s)", from, to, kind)
}

func AssertAllEdgesResolved(t *testing.T, g graph_store.Store) {
	t.Helper()
	unresolved := CountUnresolved(g)
	assert.Equal(t, 0, unresolved, "expected 0 unresolved edges, got %d", unresolved)
}

func AssertNodeCountMin(t *testing.T, g graph_store.Store, min int) {
	t.Helper()
	count := len(graph_testutil.AllNodes(t, context.Background(), g))
	assert.GreaterOrEqual(t, count, min, "expected at least %d nodes, got %d", min, count)
}

func AssertEdgeCountMin(t *testing.T, g graph_store.Store, min int) {
	t.Helper()
	count := len(graph_testutil.AllEdges(t, context.Background(), g))
	assert.GreaterOrEqual(t, count, min, "expected at least %d edges, got %d", min, count)
}

func AssertNoPanic(t *testing.T, fn func()) {
	t.Helper()
	assert.NotPanics(t, fn, "function should not panic")
}
