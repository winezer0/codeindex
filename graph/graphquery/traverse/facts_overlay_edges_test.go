package traverse

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"sort"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

type edgeCatalogReader struct {
	*graph_memory.Graph
	queries                               []graph_store.EdgeQuery
	queryErr, batchErr, outErr, inErr     error
	nodeRequests, outRequests, inRequests [][]string
}

// AllEdgesContext rejects a whole-graph read by the catalog merge.
func (r *edgeCatalogReader) AllEdgesContext(context.Context) ([]*basetypes.Edge, error) {
	return nil, errors.New("unexpected whole graph read")
}

// QueryEdgesContext records the actual persisted window.
func (r *edgeCatalogReader) QueryEdgesContext(ctx context.Context, query graph_store.EdgeQuery) ([]*basetypes.Edge, error) {
	r.queries = append(r.queries, query)
	if r.queryErr != nil {
		return nil, r.queryErr
	}
	return r.Graph.QueryEdgesContext(ctx, query)
}

// GetNodesByIDsContext injects a strict endpoint lookup failure.
func (r *edgeCatalogReader) GetNodesByIDsContext(ctx context.Context, ids []string) (map[string]*basetypes.Node, error) {
	r.nodeRequests = append(r.nodeRequests, append([]string(nil), ids...))
	if r.batchErr != nil {
		return nil, r.batchErr
	}
	return r.Graph.GetNodesByIDsContext(ctx, ids)
}

// GetOutEdgesByNodeIDsContext injects a strict owner-adjacency failure.
func (r *edgeCatalogReader) GetOutEdgesByNodeIDsContext(ctx context.Context, ids []string) (map[string][]*basetypes.Edge, error) {
	r.outRequests = append(r.outRequests, append([]string(nil), ids...))
	if r.outErr != nil {
		return nil, r.outErr
	}
	return r.Graph.GetOutEdgesByNodeIDsContext(ctx, ids)
}

// GetInEdgesByNodeIDsContext injects a strict materialized-target adjacency failure.
func (r *edgeCatalogReader) GetInEdgesByNodeIDsContext(ctx context.Context, ids []string) (map[string][]*basetypes.Edge, error) {
	r.inRequests = append(r.inRequests, append([]string(nil), ids...))
	if r.inErr != nil {
		return nil, r.inErr
	}
	return r.Graph.GetInEdgesByNodeIDsContext(ctx, ids)
}

// TestOverlayEdgeCatalogEndpointReads excludes unrelated overlay owners from scoped storage reads.
func TestOverlayEdgeCatalogEndpointReads(t *testing.T) {
	for _, query := range []graph_store.EdgeQuery{
		{FromIDs: []string{"owner"}},
		{ToIDs: []string{"target"}},
		{FromIDs: []string{"owner"}, ToIDs: []string{"target"}, Kinds: []basetypes.EdgeKind{basetypes.EdgeCalls}},
	} {
		t.Run(fmt.Sprint(query), func(t *testing.T) {
			base := graph_memory.New()
			nodes := []*basetypes.Node{{ID: "owner", Kind: basetypes.KindFunction}, {ID: "target", Kind: basetypes.KindFunction}}
			stored := []*basetypes.Edge{{From: "owner", To: "target", Kind: basetypes.EdgeCalls, Line: 1}}
			extra := []*basetypes.Edge{{From: "owner", To: "target", Kind: basetypes.EdgeCalls, Line: 2}}
			for i := 0; i < 100; i++ {
				from, to := fmt.Sprint("foreign-owner-", i), fmt.Sprint("foreign-target-", i)
				nodes = append(nodes, &basetypes.Node{ID: from, Kind: basetypes.KindFunction}, &basetypes.Node{ID: to, Kind: basetypes.KindFunction})
				stored = append(stored, &basetypes.Edge{From: from, To: to, Kind: basetypes.EdgeCalls, Line: 1})
				extra = append(extra, &basetypes.Edge{From: from, To: to, Kind: basetypes.EdgeCalls, Line: 2})
			}
			if err := base.AddBatchContext(t.Context(), nodes, stored); err != nil {
				t.Fatal(err)
			}
			reader := &edgeCatalogReader{Graph: base}
			overlay, err := newFactsOverlayReader(reader, EnrichedFactSet{Nodes: nodes, Edges: extra})
			if err != nil {
				t.Fatal(err)
			}
			got, err := overlay.QueryEdgesContext(t.Context(), query)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(edgeCatalogSnapshot(got), edgeCatalogSnapshot([]*basetypes.Edge{stored[0], extra[0]})) {
				t.Fatalf("unexpected endpoint results: %v", edgeCatalogSnapshot(got))
			}
			if len(reader.outRequests)+len(reader.inRequests) != 1 || len(reader.nodeRequests) != 1 {
				t.Fatalf("redundant storage reads: out=%v in=%v nodes=%v", reader.outRequests, reader.inRequests, reader.nodeRequests)
			}
			for _, requests := range [][][]string{reader.outRequests, reader.inRequests, reader.nodeRequests} {
				for _, ids := range requests {
					for _, id := range ids {
						if id != "owner" && id != "target" {
							t.Fatalf("unrelated identity hydrated: %q", id)
						}
					}
				}
			}
		})
	}
}

// TestOverlayEdgeCatalogPages match complete native merging at every offset without whole-graph reads.
func TestOverlayEdgeCatalogPages(t *testing.T) {
	base := graph_memory.New()
	nodes := []*basetypes.Node{{ID: "a", Kind: basetypes.KindFunction, ProjectID: "project"}, {ID: "b", Kind: basetypes.KindFunction, ProjectID: "project"}}
	var stored []*basetypes.Edge
	for _, target := range []string{"0", "b"} {
		for _, line := range []int{8, 6, 4, 2} {
			stored = append(stored, &basetypes.Edge{From: "a", To: target, Kind: basetypes.EdgeCalls, SourceFile: "file.go", Line: line, Origin: basetypes.OriginASTInferred})
		}
	}
	if err := base.AddBatchContext(t.Context(), nodes, stored); err != nil {
		t.Fatal(err)
	}
	reader := &edgeCatalogReader{Graph: base}
	var extra []*basetypes.Edge
	for _, line := range []int{5, 3, 1, 2} {
		extra = append(extra, &basetypes.Edge{From: "a", To: "b", Kind: basetypes.EdgeCalls, SourceFile: "file.go", Line: line, Origin: basetypes.OriginASTInferred})
	}
	extra[3].Meta = map[string]any{basetypes.MetaCandidate: true}
	overlay, err := newFactsOverlayReader(reader, EnrichedFactSet{Nodes: []*basetypes.Node{{ID: "0", Kind: basetypes.KindFunction, ProjectID: "other"}}, Edges: extra})
	if err != nil {
		t.Fatal(err)
	}
	merged := mergeOverlayEdges(stored, overlay.allEdges)
	mergedNodes, err := overlay.GetNodesByIDsContext(t.Context(), []string{"a", "b", "0"})
	if err != nil {
		t.Fatal(err)
	}
	for _, query := range []graph_store.EdgeQuery{
		{}, {ProjectIDs: []string{"project"}}, {Text: " B "}, {Kinds: []basetypes.EdgeKind{basetypes.EdgeReads}},
		{FromIDs: []string{"missing"}}, {ToIDs: []string{"b"}},
		{FromIDs: []string{"a"}}, {ToIDs: []string{"0"}, ProjectIDs: []string{"project"}},
		{FromIDs: []string{"a"}, ToIDs: []string{"b"}, Text: " B ", Kinds: []basetypes.EdgeKind{basetypes.EdgeCalls}},
		{FromIDs: []string{"missing", "a", "a"}, ToIDs: []string{"0", "b"}, ProjectIDs: []string{"project"}},
	} {
		var full []*basetypes.Edge
		for _, edge := range merged {
			if graph_store.EdgeMatchesQuery(edge, mergedNodes, query) {
				full = append(full, edge)
			}
		}
		sort.SliceStable(full, func(i, j int) bool {
			return graph_store.EdgeQueryOrderKey(full[i]) < graph_store.EdgeQueryOrderKey(full[j])
		})
		for _, limit := range []int{1, 2, 5, 0} {
			for offset := -1; offset <= len(full)+2; offset++ {
				query.Offset, query.Limit = offset, limit
				got, err := overlay.QueryEdgesContext(t.Context(), query)
				if err != nil {
					t.Fatal(err)
				}
				start, end := min(max(offset, 0), len(full)), len(full)
				if limit > 0 {
					end = start + min(limit, end-start)
				}
				if !reflect.DeepEqual(edgeCatalogSnapshot(got), edgeCatalogSnapshot(full[start:end])) {
					t.Fatalf("query=%+v got=%v want=%v", query, edgeCatalogSnapshot(got), edgeCatalogSnapshot(full[start:end]))
				}
				window := reader.queries[len(reader.queries)-1]
				if limit > 0 && (window.Limit <= 0 || window.Limit > limit+len(extra)+len(stored)) {
					t.Fatalf("unbounded window=%+v", window)
				}
			}
		}
	}
	page, err := overlay.QueryEdgesContext(t.Context(), graph_store.EdgeQuery{ProjectIDs: []string{"project"}})
	if err != nil {
		t.Fatal(err)
	}
	var lines []int
	for _, edge := range page {
		lines = append(lines, edge.Line)
	}
	if !reflect.DeepEqual(lines, []int{1, 2, 3, 4, 5, 6, 8}) {
		t.Fatalf("lines=%v", lines)
	}
	if candidate, _ := page[1].Meta[basetypes.MetaCandidate].(bool); !candidate {
		t.Fatal("base candidate annotation lost")
	}
	if candidate, _ := stored[len(stored)-1].Meta[basetypes.MetaCandidate].(bool); candidate {
		t.Fatal("overlay mutated base")
	}
}

// edgeCatalogSnapshot captures complete occurrence identities and candidate annotations in order.
func edgeCatalogSnapshot(edges []*basetypes.Edge) []string {
	result := make([]string, 0, len(edges))
	for _, edge := range edges {
		value := basetypes.EdgeOverlayIdentity(edge)
		if candidate, _ := edge.Meta[basetypes.MetaCandidate].(bool); candidate {
			value += ":candidate"
		}
		result = append(result, value)
	}
	return result
}

// TestOverlayEdgeCatalogFailures preserves cancellation and storage failures as errors.
func TestOverlayEdgeCatalogFailures(t *testing.T) {
	failure := errors.New("catalog failure")
	for _, name := range []string{"query", "batch", "out", "in", "canceled"} {
		t.Run(name, func(t *testing.T) {
			reader := &edgeCatalogReader{Graph: graph_memory.New()}
			switch name {
			case "query":
				reader.queryErr = failure
			case "batch":
				reader.batchErr = failure
			case "out":
				reader.outErr = failure
			case "in":
				reader.inErr = failure
			}
			overlay, err := newFactsOverlayReader(reader, EnrichedFactSet{})
			if err != nil {
				t.Fatal(err)
			}
			ctx, want := t.Context(), failure
			if name == "canceled" {
				var cancel context.CancelFunc
				ctx, cancel = context.WithCancel(ctx)
				cancel()
				want = context.Canceled
			}
			if _, err := overlay.QueryEdgesContext(ctx, graph_store.EdgeQuery{Limit: 1}); !errors.Is(err, want) {
				t.Fatalf("error=%v want=%v", err, want)
			}
		})
	}
}
