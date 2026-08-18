package graph_memory

import (
	"context"
	"fmt"
	"testing"

	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"

	"github.com/winezer0/parser/basetypes"
)

func BenchmarkGraph_AddNode(b *testing.B) {
	g := New()
	for i := range b.N {
		g.AddNodeContext(context.Background(), &basetypes.Node{
			ID:   fmt.Sprintf("file%d.go::func%d", i/10, i),
			Kind: basetypes.KindFunction,
			Name: fmt.Sprintf("func%d", i),
		})
	}
}

func BenchmarkGraph_AddEdge(b *testing.B) {
	g := New()
	// Pre-populate nodes.
	for i := range 1000 {
		g.AddNodeContext(context.Background(), &basetypes.Node{
			ID:   fmt.Sprintf("node%d", i),
			Kind: basetypes.KindFunction,
			Name: fmt.Sprintf("func%d", i),
		})
	}
	b.ResetTimer()
	for i := range b.N {
		g.AddEdgeContext(context.Background(), &basetypes.Edge{
			From: fmt.Sprintf("node%d", i%1000),
			To:   fmt.Sprintf("node%d", (i+1)%1000),
			Kind: basetypes.EdgeCalls,
		})
	}
}

func BenchmarkGraph_GetNode(b *testing.B) {
	g := New()
	for i := range 1000 {
		g.AddNodeContext(context.Background(), &basetypes.Node{
			ID:   fmt.Sprintf("node%d", i),
			Kind: basetypes.KindFunction,
			Name: fmt.Sprintf("func%d", i),
		})
	}
	b.ResetTimer()
	for i := range b.N {
		graph_testutil.Node(b, context.Background(), g, fmt.Sprintf("node%d", i%1000))
	}
}

func BenchmarkGraph_FindNodesByName(b *testing.B) {
	g := New()
	for i := range 1000 {
		g.AddNodeContext(context.Background(), &basetypes.Node{
			ID:   fmt.Sprintf("node%d", i),
			Kind: basetypes.KindFunction,
			Name: fmt.Sprintf("func%d", i%50), // 50 unique names
		})
	}
	b.ResetTimer()
	for i := range b.N {
		graph_testutil.NodesByName(b, context.Background(), g, fmt.Sprintf("func%d", i%50))
	}
}

func BenchmarkGraph_AllNodes(b *testing.B) {
	g := New()
	for i := range 1000 {
		g.AddNodeContext(context.Background(), &basetypes.Node{
			ID:   fmt.Sprintf("node%d", i),
			Kind: basetypes.KindFunction,
			Name: fmt.Sprintf("func%d", i),
		})
	}
	b.ResetTimer()
	for b.Loop() {
		graph_testutil.AllNodes(b, context.Background(), g)
	}
}

func BenchmarkGraph_Stats(b *testing.B) {
	g := New()
	for i := range 500 {
		g.AddNodeContext(context.Background(), &basetypes.Node{
			ID:   fmt.Sprintf("node%d", i),
			Kind: basetypes.KindFunction,
			Name: fmt.Sprintf("func%d", i),
		})
	}
	for i := range 500 {
		g.AddNodeContext(context.Background(), &basetypes.Node{
			ID:       fmt.Sprintf("type%d", i),
			Kind:     basetypes.KindType,
			Name:     fmt.Sprintf("Type%d", i),
			Language: "go",
		})
	}
	b.ResetTimer()
	for b.Loop() {
		graph_testutil.Stats(b, context.Background(), g)
	}
}
