package calltarget

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_sqlite"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

type resolverTestGraph interface {
	graph_store.ContextReader
	graph_store.ContextGraphWriter
}

// TestPendingContextPreservesBatchVisibility checks that each batch sees current call targets.
func TestPendingContextPreservesBatchVisibility(t *testing.T) {
	for _, backend := range []string{"memory", "sqlite"} {
		t.Run(backend, func(t *testing.T) {
			var graph resolverTestGraph = graph_memory.New()
			if backend == "sqlite" {
				db, err := graph_sqlite.Open(":memory:")
				require.NoError(t, err)
				t.Cleanup(func() { require.NoError(t, db.Close()) })
				graph = db
			}
			ctx := t.Context()
			caller := builtinBoundaryNode(t, "Caller", "caller.go", basetypes.LanguageGo, basetypes.KindFunction)
			callee := builtinBoundaryNode(t, "Callee", "callee.go", basetypes.LanguageGo, basetypes.KindFunction)
			result := builtinBoundaryNode(t, "result", "caller.go", basetypes.LanguageGo, basetypes.KindLocal)
			require.NoError(t, graph.AddBatchContext(ctx, []*basetypes.Node{caller, callee, result}, nil))
			addLexicalFile(t, graph, caller, nil)
			r := New(graph)
			fact := basetypes.DataflowFact{
				Kind: basetypes.EdgeReturnsTo, SourceKey: (basetypes.ToNode{
					NodeKind: basetypes.KindFunction, Name: callee.Name, Language: callee.Language,
				}).ToNodeID(),
				TargetID: result.ID, SourceFile: caller.FilePath, Line: 5, SourceCol: 3,
				CallerCallable: caller.ID, ReturnsToCall: true,
			}
			facts := []basetypes.DataflowFact{fact}
			remaining, written, err := r.ResolvePendingDataflowFacts(ctx, facts)
			require.NoError(t, err)
			require.Zero(t, written)
			require.Equal(t, facts, remaining)
			call := &basetypes.Edge{
				Kind: basetypes.EdgeCalls, From: caller.ID, To: callee.ID, SourceFile: caller.FilePath,
				Line: fact.Line, SourceCol: fact.SourceCol, Origin: basetypes.OriginASTResolved,
			}
			require.NoError(t, graph.AddEdgeContext(ctx, call))
			remaining, written, err = r.ResolvePendingDataflowFacts(ctx, remaining)
			require.NoError(t, err)
			require.Equal(t, 1, written)
			require.Empty(t, remaining)
			edges, err := graph_store.ReadOutEdgesStrict(ctx, graph, callee.ID)
			require.NoError(t, err)
			require.Len(t, edges, 1)
			expected := fact.ToEdge(callee.ID)
			expected.Meta[basetypes.MetaCalleeTarget] = callee.ID
			expected.Origin = basetypes.OriginASTResolved
			require.Equal(t, basetypes.EdgeKeyOf(expected), basetypes.EdgeKeyOf(edges[0]))
			require.Equal(t, expected.Origin, edges[0].Origin)
			require.Equal(t, callee.ID, edges[0].Meta[basetypes.MetaCalleeTarget])
		})
	}
}

// TestPendingContextPropagatesValidationErrors checks errors from facts it does not index.
func TestPendingContextPropagatesValidationErrors(t *testing.T) {
	graph := graph_memory.New()
	ctx := t.Context()
	file := builtinBoundaryNode(t, "broken.go", "broken.go", basetypes.LanguageGo, basetypes.KindFile)
	file.Meta = map[string]any{basetypes.MetaLexicalSnapshot: "{"}
	require.NoError(t, graph.AddNodeContext(ctx, file))
	facts := []basetypes.DataflowFact{{Kind: basetypes.EdgeValueFlow}}
	remaining, written, err := New(graph).ResolvePendingDataflowFacts(ctx, facts)
	require.ErrorContains(t, err, "decode lexical snapshot in broken.go")
	require.Zero(t, written)
	require.Equal(t, facts, remaining)

	canceled, cancel := context.WithCancel(ctx)
	cancel()
	_, _, err = New(graph).ResolvePendingDataflowFacts(canceled, facts)
	require.True(t, errors.Is(err, context.Canceled))
}

// BenchmarkResolverContextPurposes compares graph-read and index construction costs.
func BenchmarkResolverContextPurposes(b *testing.B) {
	graph := graph_memory.New()
	ctx := b.Context()
	for i := range 100 {
		file := fmt.Sprintf("package/file%d.go", i)
		caller := builtinBoundaryNode(b, fmt.Sprintf("Caller%d", i), file, basetypes.LanguageGo, basetypes.KindFunction)
		require.NoError(b, graph.AddNodeContext(ctx, caller))
		at := basetypes.LexicalPosition{Line: 2, Column: 1}
		addLexicalFile(b, graph, caller, []basetypes.LexicalBindingFact{{
			Name: "value", Kind: basetypes.LexicalVariable, Declaration: at, VisibleFrom: at, InitializedAt: &at,
		}})
		for j := range 16 {
			local := builtinBoundaryNode(b, fmt.Sprintf("local%d", j), file, basetypes.LanguageGo, basetypes.KindLocal)
			local.QualName = fmt.Sprintf("%s.local%d", caller.Name, j)
			local.InitNodeID()
			require.NoError(b, graph.AddNodeContext(ctx, local))
			require.NoError(b, graph.AddEdgeContext(ctx, &basetypes.Edge{
				From: local.ID, To: caller.ID, Kind: basetypes.EdgeMemberOf, Origin: basetypes.OriginASTResolved,
			}))
		}
	}
	for _, entry := range []struct {
		name    string
		purpose resolverContextPurpose
	}{{"full", resolverContextFull}, {"pending", resolverContextPending}} {
		b.Run(entry.name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				_, err := buildResolverContextFor(b.Context(), graph, entry.purpose, nil)
				require.NoError(b, err)
			}
		})
	}
}
