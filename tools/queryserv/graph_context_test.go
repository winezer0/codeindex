package queryserv

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/graph/graphquery"
	"github.com/winezer0/codeindex/graph/graphquery/traverse"
	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

// TestGraphContextUsesSnapshot preserves native direction, projection, bounds and detached facts.
func TestGraphContextUsesSnapshot(t *testing.T) {
	graph := graph_memory.New()
	for _, id := range []string{"a", "b", "c"} {
		if err := graph.AddNodeContext(t.Context(), &basetypes.Node{ID: id, Kind: basetypes.KindFunction}); err != nil {
			t.Fatal(err)
		}
	}
	if err := graph.AddEdgeContext(t.Context(), &basetypes.Edge{From: "a", To: "b", Kind: basetypes.EdgeCalls, Origin: basetypes.OriginASTInferred, Meta: map[string]any{basetypes.MetaCallSiteID: "original"}}); err != nil {
		t.Fatal(err)
	}
	revision, err := graph_store.CurrentAnalysisRevision(t.Context(), graph)
	if err != nil {
		t.Fatal(err)
	}
	facts := &graphquery.EnrichedFactSet{Revision: revision.CacheKey(), Edges: []*basetypes.Edge{{From: "b", To: "c", Kind: basetypes.EdgeCalls, Origin: basetypes.OriginASTInferred}}}
	service, err := NewSnapshotService(t.Context(), SnapshotConfig{Reader: graph, Facts: facts})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := service.CloseSourceOperations(); err != nil {
			t.Error(err)
		}
	})
	for _, test := range []struct {
		name      string
		root      string
		direction toolscontract.GraphContextDirection
		projected bool
		depth     int
		want      []string
		truncated bool
	}{
		{"forward", "a", toolscontract.GraphContextForward, false, 3, []string{"a", "b", "c"}, false},
		{"backward", "c", toolscontract.GraphContextBackward, false, 3, []string{"c", "b", "a"}, false},
		{"both", "b", toolscontract.GraphContextBoth, false, 3, []string{"b", "c", "a"}, false},
		{"projected", "a", toolscontract.GraphContextForward, true, 3, []string{"a", "b", "c"}, false},
		{"depth", "a", toolscontract.GraphContextForward, false, 1, []string{"a", "b"}, true},
		{"missing", "missing", toolscontract.GraphContextForward, false, 3, []string{}, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			request := toolscontract.GraphContextRequest{RootID: test.root, Direction: test.direction, IncludeProjections: test.projected,
				EdgeKinds: []basetypes.EdgeKind{basetypes.EdgeCalls}, Budget: toolscontract.FlowQueryBudget{MaxDepth: test.depth}}
			result, err := service.QueryGraphContext(t.Context(), request)
			if err != nil || !reflect.DeepEqual(catalogNodeIDs(result.Nodes), test.want) || result.Truncation.Truncated != test.truncated {
				t.Fatalf("nodes=%v truncation=%+v error=%v want=%v", catalogNodeIDs(result.Nodes), result.Truncation, err, test.want)
			}
			identity, err := service.SnapshotIdentity(t.Context())
			if err != nil || result.SnapshotIdentity != identity {
				t.Fatalf("snapshot=%q want=%q error=%v", result.SnapshotIdentity, identity, err)
			}
			if len(result.Edges) > 0 && result.Edges[0].From == "a" {
				result.Edges[0].Meta[basetypes.MetaCallSiteID] = "changed"
				edges, err := graph.GetOutEdgesContext(t.Context(), "a")
				if err != nil || edges[0].Meta[basetypes.MetaCallSiteID] != "original" {
					t.Fatal("context mutated stored evidence")
				}
			}
		})
	}
	base, err := traverse.TraverseContext(t.Context(), graph, traverse.Request{StartID: "a"})
	if err != nil || len(base.Nodes) != 2 {
		t.Fatalf("overlay leaked into base: %+v, %v", base, err)
	}
	canceled, cancel := context.WithCancel(t.Context())
	cancel()
	for _, test := range []struct {
		name     string
		ctx      context.Context
		expected string
		want     error
	}{
		{"canceled", canceled, "", context.Canceled},
		{"stale", t.Context(), "stale", toolscontract.ErrRevisionMismatch},
	} {
		t.Run(test.name, func(t *testing.T) {
			result, err := service.QueryGraphContext(test.ctx, toolscontract.GraphContextRequest{RootID: "a", ExpectedSnapshotIdentity: test.expected})
			if !errors.Is(err, test.want) || !reflect.DeepEqual(result, toolscontract.GraphContextResult{}) {
				t.Fatalf("result=%+v error=%v want=%v", result, err, test.want)
			}
		})
	}
	if _, err := service.QueryGraphContext(t.Context(), toolscontract.GraphContextRequest{RootID: "a", Direction: "invalid"}); err == nil {
		t.Fatal("invalid direction accepted")
	}
}
