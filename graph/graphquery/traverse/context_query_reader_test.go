package traverse

import (
	"context"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_store"
	querypolicy "github.com/winezer0/codeindex/graph/graphquery/policy"
	"github.com/winezer0/parser/basetypes"
)

// contextOnlyReader intentionally implements only the context graph reader
// methods. It verifies that the context query path has no hidden Reader cast.
type contextOnlyReader struct {
	nodes []*basetypes.Node
	edges []*basetypes.Edge
}
type failingEdgeReader struct {
	*contextOnlyReader
	err error
}

var _ graph_store.ContextQueryReader = (*contextOnlyReader)(nil)

func (r *failingEdgeReader) GetOutEdgesContext(context.Context, string) ([]*basetypes.Edge, error) {
	return nil, r.err
}
func (r *failingEdgeReader) GetInEdgesContext(context.Context, string) ([]*basetypes.Edge, error) {
	return nil, r.err
}
func (r *contextOnlyReader) GetNodeContext(_ context.Context, id string) (*basetypes.Node, error) {
	for _, node := range r.nodes {
		if node != nil && node.ID == id {
			return node, nil
		}
	}
	return nil, nil
}
func (r *contextOnlyReader) GetNodesByIDsContext(_ context.Context, ids []string) (map[string]*basetypes.Node, error) {
	out := make(map[string]*basetypes.Node, len(ids))
	for _, id := range ids {
		node, _ := r.GetNodeContext(context.Background(), id)
		if node != nil {
			out[id] = node
		}
	}
	return out, nil
}
func (r *contextOnlyReader) GetOutEdgesContext(_ context.Context, id string) ([]*basetypes.Edge, error) {
	return r.edgesFor(id, false), nil
}
func (r *contextOnlyReader) GetInEdgesContext(_ context.Context, id string) ([]*basetypes.Edge, error) {
	return r.edgesFor(id, true), nil
}
func (r *contextOnlyReader) GetOutEdgesByNodeIDsContext(ctx context.Context, ids []string) (map[string][]*basetypes.Edge, error) {
	out := make(map[string][]*basetypes.Edge, len(ids))
	for _, id := range ids {
		edges, err := r.GetOutEdgesContext(ctx, id)
		if err != nil {
			return nil, err
		}
		out[id] = edges
	}
	return out, nil
}
func (r *contextOnlyReader) GetInEdgesByNodeIDsContext(ctx context.Context, ids []string) (map[string][]*basetypes.Edge, error) {
	out := make(map[string][]*basetypes.Edge, len(ids))
	for _, id := range ids {
		edges, err := r.GetInEdgesContext(ctx, id)
		if err != nil {
			return nil, err
		}
		out[id] = edges
	}
	return out, nil
}
func (r *contextOnlyReader) AllNodesContext(context.Context) ([]*basetypes.Node, error) {
	return r.nodes, nil
}
func (r *contextOnlyReader) AllEdgesContext(context.Context) ([]*basetypes.Edge, error) {
	return r.edges, nil
}
func (r *contextOnlyReader) edgesFor(id string, incoming bool) []*basetypes.Edge {
	out := make([]*basetypes.Edge, 0)
	for _, edge := range r.edges {
		if edge == nil {
			continue
		}
		if (!incoming && edge.From == id) || (incoming && edge.To == id) {
			out = append(out, edge)
		}
	}
	return out
}
func TestContextEngineAcceptsReaderlessContextSource(t *testing.T) {
	reader := &contextOnlyReader{
		nodes: []*basetypes.Node{{ID: "source", Kind: basetypes.KindFunction}, {ID: "sink", Kind: basetypes.KindFunction}},
		edges: []*basetypes.Edge{{From: "source", To: "sink", Kind: basetypes.EdgeCalls, Origin: basetypes.OriginASTResolved}},
	}
	engine, err := NewEngine(context.Background(), reader)
	if err != nil {
		t.Fatalf("NewEngine() error = %v", err)
	}
	result, err := engine.QueryContext(context.Background(), QueryRequest{
		Starts: []string{"source"}, Targets: []string{"sink"}, Direction: querypolicy.DirectionBidirectional,
		Policy: Policy{Budget: Budget{MaxDepth: 2, MaxPaths: 1}, AllowedKinds: []basetypes.EdgeKind{basetypes.EdgeCalls}},
	})
	if err != nil {
		t.Fatalf("QueryContext() error = %v", err)
	}
	if len(result.Paths) != 1 || len(result.Paths[0].Edges) != 1 {
		t.Fatalf("QueryContext() paths = %#v", result.Paths)
	}
}
