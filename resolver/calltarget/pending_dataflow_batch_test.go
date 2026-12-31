package calltarget

import (
	"context"
	"fmt"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/parser/basetypes"
)

type pendingLookupProbe struct {
	*graph_memory.Graph
	reads int
}

func (g *pendingLookupProbe) AllEdgesContext(ctx context.Context) ([]*basetypes.Edge, error) {
	g.reads++
	return g.Graph.AllEdgesContext(ctx)
}

func TestPendingBatchReuseTracksGraphWritesAndPassBoundary(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	g := &pendingLookupProbe{Graph: graph_memory.New()}
	caller := &basetypes.Node{ID: "caller", Kind: basetypes.KindFunction, Name: "Driver", FilePath: "main.go"}
	local := &basetypes.Node{ID: "local", Kind: basetypes.KindLocal, Name: "value", FilePath: "main.go", StartLine: 2}
	target := &basetypes.Node{ID: "target", Kind: basetypes.KindParam, Name: "input", FilePath: "main.go"}
	for _, n := range []*basetypes.Node{caller, target} {
		if err := g.AddNodeContext(ctx, n); err != nil {
			t.Fatal(err)
		}
	}
	id := basetypes.ToNode{NodeKind: basetypes.KindLocal, Name: "value.member", FilePath: "main.go"}.InitToNodeID()
	facts := []basetypes.DataflowFact{{Kind: basetypes.EdgeArgOf, SourceKey: id, TargetID: target.ID, SourceFile: "main.go", Line: 5, CallerCallable: caller.ID}}
	r := New(g)
	process := r.PendingDataflowBatchProcessor(ctx)
	expect := func(run func([]basetypes.DataflowFact) ([]basetypes.DataflowFact, int, error), want int) {
		t.Helper()
		left, count, err := run(facts)
		if err != nil || count != want || len(left) != 1-want {
			t.Fatalf("batch result (%d pending, %d resolved, %v), want %d resolved", len(left), count, err, want)
		}
	}
	expect(process, 0)
	before := g.reads
	if before == 0 {
		t.Fatal("did not read primary edge facts")
	}
	expect(process, 0)
	if g.reads != before {
		t.Fatal("read-only batch rebuilt the unchanged context")
	}
	if err := g.AddNodeContext(ctx, local); err != nil {
		t.Fatal(err)
	}
	if err := g.AddEdgeContext(ctx, &basetypes.Edge{From: local.ID, To: caller.ID, Kind: basetypes.EdgeMemberOf}); err != nil {
		t.Fatal(err)
	}
	expect(process, 1)
	if g.reads <= before {
		t.Fatal("external graph write did not invalidate the read context")
	}
	before = g.reads
	expect(process, 1)
	if g.reads <= before {
		t.Fatal("successful materializer write did not discard the read context")
	}
	before = g.reads
	expect(r.PendingDataflowBatchProcessor(ctx), 1)
	if g.reads <= before {
		t.Fatal("new pass inherited the previous callback's graph context")
	}
	cancel()
	_, count, err := process(facts)
	if err != context.Canceled || count != 0 {
		t.Fatalf("cancelled batch = (%d, %v)", count, err)
	}
}

func BenchmarkPendingBatchContextReuse(b *testing.B) {
	ctx := context.Background()
	g := graph_memory.New()
	nodes := make([]*basetypes.Node, 4096)
	for i := range nodes {
		id := fmt.Sprint("node-", i)
		nodes[i] = &basetypes.Node{ID: id, Name: fmt.Sprint("name-", i%512), Kind: basetypes.KindLocal, FilePath: "fixture.go"}
	}
	if err := g.AddBatchContext(ctx, nodes, nil); err != nil {
		b.Fatal(err)
	}
	id := basetypes.ToNode{NodeKind: basetypes.KindLocal, Name: "missing", FilePath: "fixture.go"}.InitToNodeID()
	facts := []basetypes.DataflowFact{{Kind: basetypes.EdgeArgOf, SourceKey: id, TargetID: "unknown-target", SourceFile: "fixture.go"}}
	r := New(g)
	for _, useReuse := range []bool{false, true} {
		b.Run(fmt.Sprintf("reuse=%v", useReuse), func(b *testing.B) {
			b.ReportAllocs()
			for range b.N {
				batch := func(input []basetypes.DataflowFact) ([]basetypes.DataflowFact, int, error) {
					return r.ResolvePendingDataflowFacts(ctx, input)
				}
				if useReuse {
					batch = r.PendingDataflowBatchProcessor(ctx)
				}
				for range 12 {
					if _, count, err := batch(facts); err != nil || count != 0 {
						b.Fatalf("unexpected fixture result %d, %v", count, err)
					}
				}
			}
		})
	}
}
