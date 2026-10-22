package hotspot

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

type metricsReader struct {
	graph_store.ContextReader
	out       map[string][]*basetypes.Edge
	in        map[string][]*basetypes.Edge
	targets   map[string]*basetypes.Node
	outErr    error
	inErr     error
	targetErr error
	batchSize int
}

// GetOutEdgesByNodeIDsContext supplies isolated outgoing edge fixtures.
func (r *metricsReader) GetOutEdgesByNodeIDsContext(ctx context.Context, ids []string) (map[string][]*basetypes.Edge, error) {
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	r.batchSize = max(r.batchSize, len(ids))
	return r.out, r.outErr
}

// GetInEdgesByNodeIDsContext supplies fallback fan-in fixtures.
func (r *metricsReader) GetInEdgesByNodeIDsContext(context.Context, []string) (map[string][]*basetypes.Edge, error) {
	return r.in, r.inErr
}

// GetNodesByIDsContext exposes targets independently from candidate selection.
func (r *metricsReader) GetNodesByIDsContext(context.Context, []string) (map[string]*basetypes.Node, error) {
	return r.targets, r.targetErr
}

type aggregateReader struct {
	*metricsReader
	err error
}

// NodeFanCountsContext supplies the optional aggregate fan-in capability.
func (r aggregateReader) NodeFanCountsContext(_ context.Context, ids []string, _, _ []basetypes.EdgeKind) ([]graph_store.NodeFanRow, error) {
	return []graph_store.NodeFanRow{{NodeID: ids[0], FanIn: 2}}, r.err
}

// TestCollect verifies repeated targets, optional aggregation and preserved backend errors.
func TestCollect(t *testing.T) {
	ctx := context.Background()
	source := &basetypes.Node{Kind: basetypes.KindFunction, Name: "caller", QualName: "pkg.caller", FilePath: "caller.go", StartLine: 1, Language: "go"}
	source.InitNodeID()
	target := basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "Println", QualName: "log.Println", Language: "go"}
	targetID := target.InitToNodeID()
	call := &basetypes.Edge{From: source.ID, To: targetID, Kind: basetypes.EdgeCalls, Origin: basetypes.OriginASTResolved}
	reader := &metricsReader{
		out:     map[string][]*basetypes.Edge{source.ID: {call, nil, {Kind: basetypes.EdgeReferences, Origin: basetypes.OriginASTResolved}, call}},
		in:      map[string][]*basetypes.Edge{source.ID: {call, nil, call}},
		targets: map[string]*basetypes.Node{targetID: {ModuleClass: basetypes.ModuleStandardLibrary}},
	}
	want := map[string]Metrics{source.ID: {FanIn: 2, FanOut: 2, ExternalFanOut: 2}}
	for _, store := range []graph_store.ContextReader{reader, aggregateReader{metricsReader: reader}} {
		got, err := Collect(ctx, store, []*basetypes.Node{nil, source})
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Fatalf("Collect()=%+v, %v; want %+v", got, err, want)
		}
	}
	if got, err := Collect(ctx, reader, nil); err != nil || len(got) != 0 {
		t.Fatalf("empty Collect()=%+v, %v", got, err)
	}
	sentinel := errors.New("backend read failed")
	for _, test := range []struct {
		name  string
		store graph_store.ContextReader
	}{
		{"outgoing", &metricsReader{outErr: sentinel}},
		{"incoming", &metricsReader{inErr: sentinel}},
		{"targets", &metricsReader{out: reader.out, targetErr: sentinel}},
		{"aggregate", aggregateReader{metricsReader: reader, err: sentinel}},
	} {
		t.Run(test.name, func(t *testing.T) {
			if _, err := Collect(ctx, test.store, []*basetypes.Node{source}); !errors.Is(err, sentinel) {
				t.Fatalf("got %v; want %v", err, sentinel)
			}
		})
	}
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := Collect(cancelled, reader, []*basetypes.Node{source}); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled Collect()=%v", err)
	}
}

// TestCollectBoundsBatches preserves every zero-call candidate across batch boundaries.
func TestCollectBoundsBatches(t *testing.T) {
	nodes := make([]*basetypes.Node, sourceBatchSize+1)
	for i := range nodes {
		nodes[i] = &basetypes.Node{Kind: basetypes.KindFunction, Name: "f", FilePath: "batch.go", StartLine: i + 1, Language: "go"}
		nodes[i].InitNodeID()
	}
	reader := &metricsReader{}
	got, err := Collect(context.Background(), reader, nodes)
	if err != nil || len(got) != len(nodes) || reader.batchSize != sourceBatchSize {
		t.Fatalf("got %d candidates, batch=%d, err=%v", len(got), reader.batchSize, err)
	}
	for _, node := range nodes {
		if metric, ok := got[node.ID]; !ok || metric != (Metrics{}) {
			t.Fatalf("missing or nonzero metric for %s: %+v", node.ID, metric)
		}
	}
}
