package calltarget

import (
	"context"
	"fmt"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

type pendingSessionGraph struct {
	*graph_memory.Graph
	sessions int
}

// WithContextReadSession counts snapshot creation without changing the real backend behavior.
func (g *pendingSessionGraph) WithContextReadSession(ctx context.Context, fn func(graph_store.ContextReader) error) error {
	g.sessions++
	return g.Graph.WithContextReadSession(ctx, fn)
}

// TestPendingLexicalReuseHonorsLeaseAndFreshBytes checks the public path without adding graph snapshots.
func TestPendingLexicalReuseHonorsLeaseAndFreshBytes(t *testing.T) {
	graph, caller, file := contextReuseFixture(t, 4)
	tracked := &pendingSessionGraph{Graph: graph}
	resolver := New(tracked)
	release := resolver.ReuseLexicalSnapshots()
	t.Cleanup(release)
	_, err := resolver.buildResolverContextInSession(t.Context())
	require.NoError(t, err)
	previous := resolver.lexicalReuse.decoded[file.ID]
	require.NotNil(t, previous.index)
	from := basetypes.ToNode{NodeKind: basetypes.KindLocal, Name: "missing", FilePath: caller.FilePath, IsResolved: false}.ToNodeID()
	facts := []basetypes.DataflowFact{{Kind: basetypes.EdgeArgOf, SourceKey: from, TargetID: "missing-target", SourceFile: caller.FilePath}}
	remaining, count, err := resolver.ResolvePendingDataflowFacts(t.Context(), facts)
	require.NoError(t, err)
	require.Zero(t, count)
	require.Equal(t, facts, remaining)
	require.Same(t, previous.index, resolver.lexicalReuse.decoded[file.ID].index)
	file.Meta[basetypes.MetaLexicalSnapshot] = previous.wire + " "
	require.NoError(t, graph.AddNodeContext(t.Context(), file))
	_, _, err = resolver.ResolvePendingDataflowFacts(t.Context(), facts)
	require.NoError(t, err)
	require.NotSame(t, previous.index, resolver.lexicalReuse.decoded[file.ID].index)
	require.Equal(t, previous.wire+" ", resolver.lexicalReuse.decoded[file.ID].wire)
	_, _, err = graph.RemoveNodesByIDContext(t.Context(), []string{file.ID})
	require.NoError(t, err)
	_, _, err = resolver.ResolvePendingDataflowFacts(t.Context(), facts)
	require.NoError(t, err)
	require.Empty(t, resolver.lexicalReuse.decoded)
	require.Equal(t, 1, tracked.sessions, "pending batches must not clone a full graph")
	release()
	_, _, err = resolver.ResolvePendingDataflowFacts(t.Context(), facts)
	require.NoError(t, err)
	require.Nil(t, resolver.lexicalReuse.decoded)
}

// BenchmarkPendingLexicalReuse measures the public batch path under the existing bounded reuse lease.
func BenchmarkPendingLexicalReuse(b *testing.B) {
	for _, enabled := range []bool{false, true} {
		b.Run(fmt.Sprintf("reuse=%t", enabled), func(b *testing.B) {
			graph, caller, _ := contextReuseFixture(b, 2000)
			resolver := New(graph)
			if enabled {
				b.Cleanup(resolver.ReuseLexicalSnapshots())
				_, err := resolver.buildResolverContextInSession(b.Context())
				require.NoError(b, err)
			}
			from := basetypes.ToNode{NodeKind: basetypes.KindLocal, Name: "missing", FilePath: caller.FilePath, IsResolved: false}.ToNodeID()
			facts := []basetypes.DataflowFact{{Kind: basetypes.EdgeArgOf, SourceKey: from, TargetID: "missing-target", SourceFile: caller.FilePath}}
			_, _, err := resolver.ResolvePendingDataflowFacts(b.Context(), facts)
			require.NoError(b, err)
			b.ReportAllocs()
			b.ResetTimer()
			for b.Loop() {
				_, _, err := resolver.ResolvePendingDataflowFacts(b.Context(), facts)
				if err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
