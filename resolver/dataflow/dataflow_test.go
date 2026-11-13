package dataflow

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_sqlite"
	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/parser/basetypes"
)

var testParamID = basetypes.ToNode{NodeKind: basetypes.KindParam, Name: "x", FilePath: "callee.go", StartLine: 1, IsResolved: true}.ToNodeID()

// TestResolvedReturnBindingOrigin refines exact return assignments without promoting candidates.
func TestResolvedReturnBindingOrigin(t *testing.T) {
	for _, candidate := range []bool{false, true} {
		t.Run(map[bool]string{false: "exact", true: "candidate"}[candidate], func(t *testing.T) {
			graph := graph_memory.New()
			callee := basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "read", IsResolved: true}.ToNodeID()
			value := basetypes.ToNode{NodeKind: basetypes.KindLocal, Name: "value", IsResolved: true}.ToNodeID()
			returned := &basetypes.Edge{From: "owner", To: value, Kind: basetypes.EdgeReturnsTo,
				SourceFile: "flow.go", Line: 4, SourceCol: 8, Origin: basetypes.OriginASTInferred,
				Meta: map[string]any{basetypes.MetaCallerCallable: "owner", basetypes.MetaReturnsToCall: true,
					basetypes.MetaReturnPosition: 0, basetypes.MetaCandidate: candidate}}
			err := graph.AddBatchContext(t.Context(), []*basetypes.Node{
				{ID: "owner", Kind: basetypes.KindFunction}, {ID: callee, Kind: basetypes.KindFunction}, {ID: value, Kind: basetypes.KindLocal},
			}, []*basetypes.Edge{returned, {From: "owner", To: callee, Kind: basetypes.EdgeCalls, SourceFile: "flow.go", Line: 4, SourceCol: 8}})
			if err != nil {
				t.Fatal(err)
			}
			if err := rewriteReturnsTo(t.Context(), graph, returned); err != nil {
				t.Fatal(err)
			}
			want := basetypes.OriginASTResolved
			if candidate {
				want = basetypes.OriginASTInferred
			}
			edges := graph_testutil.InEdges(t, t.Context(), graph, value)
			if len(edges) != 1 || edges[0].Origin != want || edges[0].From != callee || edges[0].To != value || edges[0].Meta[basetypes.MetaReturnPosition] != 0 {
				t.Fatalf("resolved binding = %+v, want %s with exact endpoints and slot 0", edges, want)
			}
		})
	}
}

func TestMaterializeParamsRewritesArgEdgeToParam(t *testing.T) {
	tests := []struct {
		name      string
		meta      map[string]any
		paramMeta map[string]any
		ownerMeta map[string]any
	}{
		{name: "parser argument index", meta: map[string]any{basetypes.MetaArgIndex: 1}, paramMeta: map[string]any{basetypes.MetaPosition: 1}},
		{name: "owner parameter names", meta: map[string]any{basetypes.MetaArgIndex: 1}, ownerMeta: map[string]any{basetypes.MetaParams: []string{"x"}}},
		{name: "deserialized owner parameter names", meta: map[string]any{basetypes.MetaArgIndex: 1}, ownerMeta: map[string]any{basetypes.MetaParams: []any{"x"}}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			graph := argumentMaterializeGraph(test.meta, test.paramMeta, test.ownerMeta)
			MaterializeParams(context.Background(), graph)
			edges := graph_testutil.OutEdges(t, context.Background(), graph, "caller")
			if len(edges) != 1 || edges[0].To != testParamID {
				t.Fatalf("arg edge = %+v, want target %s", edges, testParamID)
			}
		})
	}
}
func argumentMaterializeGraph(argMeta, paramMeta, ownerMeta map[string]any) *graph_memory.Graph {
	graph := graph_memory.New()
	graph.AddBatchContext(context.Background(),
		[]*basetypes.Node{
			{ID: "caller", Kind: basetypes.KindFunction, Name: "caller"},
			{ID: "callee", Kind: basetypes.KindFunction, Name: "callee", Meta: ownerMeta},
			{ID: testParamID, Kind: basetypes.KindParam, Name: "x", Meta: paramMeta},
		},
		[]*basetypes.Edge{
			{From: testParamID, To: "callee", Kind: basetypes.EdgeParamOf},
			{From: "caller", To: "callee", Kind: basetypes.EdgeArgOf, Meta: argMeta},
		},
	)
	return graph
}
func TestMaterializeParamsRewritesReturnSource(t *testing.T) {
	tests := []struct {
		name string
		meta map[string]any
		want string
	}{
		{name: "explicit call-result marker", meta: map[string]any{
			basetypes.MetaReturnsToCall: true, basetypes.MetaCalleeTarget: "callee", basetypes.MetaCallLine: 7,
		}, want: "callee"},
		{name: "generic callee target", meta: map[string]any{
			basetypes.MetaCalleeTarget: "callee",
		}, want: "callee"},
		{name: "missing call evidence", meta: map[string]any{}, want: "caller"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			graph := returnMaterializeGraph(test.meta)
			MaterializeParams(context.Background(), graph)
			edges := graph_testutil.InEdges(t, context.Background(), graph, "result")
			if len(edges) != 1 || edges[0].From != test.want || edges[0].Kind != basetypes.EdgeReturnsTo {
				t.Fatalf("return edges = %+v, want %s --returns_to--> result", edges, test.want)
			}
		})
	}
}

func TestMaterializeParamsKeepsSameLineReturnCallsitesSeparate(t *testing.T) {
	graph := graph_memory.New()
	graph.AddBatchContext(context.Background(),
		[]*basetypes.Node{
			{ID: "caller", Kind: basetypes.KindFunction, Name: "caller"},
			{ID: "a.open", Kind: basetypes.KindMethod, Name: "open", TypeName: "A"},
			{ID: "b.open", Kind: basetypes.KindMethod, Name: "open", TypeName: "B"},
			{ID: "result_a", Kind: basetypes.KindLocal, Name: "resultA"},
			{ID: "result_b", Kind: basetypes.KindLocal, Name: "resultB"},
		},
		[]*basetypes.Edge{
			{From: "caller", To: "a.open", Kind: basetypes.EdgeCalls, SourceFile: "main.go", Line: 7, SourceCol: 5},
			{From: "caller", To: "b.open", Kind: basetypes.EdgeCalls, SourceFile: "main.go", Line: 7, SourceCol: 20},
			{From: "caller", To: "result_a", Kind: basetypes.EdgeReturnsTo, SourceFile: "main.go", Line: 7, SourceCol: 5, Meta: map[string]any{
				basetypes.MetaReturnsToCall: true, basetypes.MetaCalleeTarget: "open", basetypes.MetaCallLine: 7,
			}},
			{From: "caller", To: "result_b", Kind: basetypes.EdgeReturnsTo, SourceFile: "main.go", Line: 7, SourceCol: 20, Meta: map[string]any{
				basetypes.MetaReturnsToCall: true, basetypes.MetaCalleeTarget: "open", basetypes.MetaCallLine: 7,
			}},
		},
	)

	if err := MaterializeParams(context.Background(), graph); err != nil {
		t.Fatal(err)
	}
	for _, want := range []struct{ result, callee string }{{"result_a", "a.open"}, {"result_b", "b.open"}} {
		t.Run(want.result, func(t *testing.T) {
			edges := graph_testutil.InEdges(t, context.Background(), graph, want.result)
			if len(edges) != 1 || edges[0].From != want.callee || edges[0].SourceCol == 0 {
				t.Fatalf("returns_to edges = %+v, want source %s with callsite column", edges, want.callee)
			}
		})
	}
}

func TestMaterializeParamsReturnCallsiteFallbackIsConservative(t *testing.T) {
	tests := []struct {
		name     string
		calls    []*basetypes.Edge
		wantFrom string
	}{
		{
			name: "legacy unknown-column call is fallback",
			calls: []*basetypes.Edge{
				{From: "caller", To: "other.open", Kind: basetypes.EdgeCalls, SourceFile: "main.go", Line: 7, SourceCol: 28},
				{From: "caller", To: "legacy.open", Kind: basetypes.EdgeCalls, SourceFile: "main.go", Line: 7},
			},
			wantFrom: "legacy.open",
		},
		{
			name: "different known column does not steal callsite",
			calls: []*basetypes.Edge{
				{From: "caller", To: "other.open", Kind: basetypes.EdgeCalls, SourceFile: "main.go", Line: 7, SourceCol: 28},
			},
			wantFrom: "caller",
		},
		{
			name: "ambiguous exact-column targets remain unresolved",
			calls: []*basetypes.Edge{
				{From: "caller", To: "a.open", Kind: basetypes.EdgeCalls, SourceFile: "main.go", Line: 7, SourceCol: 20},
				{From: "caller", To: "b.open", Kind: basetypes.EdgeCalls, SourceFile: "main.go", Line: 7, SourceCol: 20},
			},
			wantFrom: "caller",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			graph := graph_memory.New()
			graph.AddBatchContext(context.Background(), []*basetypes.Node{
				{ID: "caller", Kind: basetypes.KindFunction, Name: "caller"},
				{ID: "result", Kind: basetypes.KindLocal, Name: "result"},
			}, append(test.calls, &basetypes.Edge{
				From: "caller", To: "result", Kind: basetypes.EdgeReturnsTo,
				SourceFile: "main.go", Line: 7, SourceCol: 20,
				Meta: map[string]any{basetypes.MetaReturnsToCall: true, basetypes.MetaCalleeTarget: "open", basetypes.MetaCallLine: 7},
			}))
			if err := MaterializeParams(context.Background(), graph); err != nil {
				t.Fatal(err)
			}
			edges := graph_testutil.InEdges(t, context.Background(), graph, "result")
			if len(edges) != 1 || edges[0].From != test.wantFrom {
				t.Fatalf("returns_to edges = %+v, want source %q", edges, test.wantFrom)
			}
		})
	}
}

func TestMaterializeParamsKeepsReturnCallsiteColumnInSQLite(t *testing.T) {
	ctx := context.Background()
	graph, err := graph_sqlite.Open(filepath.Join(t.TempDir(), "return-callsite.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = graph.Close() })
	if err := graph.AddBatchContext(ctx,
		[]*basetypes.Node{
			{ID: "caller", Kind: basetypes.KindFunction, Name: "caller"},
			{ID: "a.open", Kind: basetypes.KindMethod, Name: "open", TypeName: "A"},
			{ID: "b.open", Kind: basetypes.KindMethod, Name: "open", TypeName: "B"},
			{ID: "value_a", Kind: basetypes.KindLocal, Name: "valueA"},
			{ID: "value_b", Kind: basetypes.KindLocal, Name: "valueB"},
			{ID: "param_a", Kind: basetypes.KindParam, Name: "value", Meta: map[string]any{basetypes.MetaPosition: 1}},
			{ID: "param_b", Kind: basetypes.KindParam, Name: "value", Meta: map[string]any{basetypes.MetaPosition: 1}},
			{ID: "result_a", Kind: basetypes.KindLocal, Name: "resultA"},
			{ID: "result_b", Kind: basetypes.KindLocal, Name: "resultB"},
		},
		[]*basetypes.Edge{
			{From: "param_a", To: "a.open", Kind: basetypes.EdgeParamOf},
			{From: "param_b", To: "b.open", Kind: basetypes.EdgeParamOf},
			{From: "caller", To: "a.open", Kind: basetypes.EdgeCalls, SourceFile: "main.go", Line: 7, SourceCol: 5, Meta: map[string]any{basetypes.MetaCallSiteID: "site-a"}},
			{From: "caller", To: "b.open", Kind: basetypes.EdgeCalls, SourceFile: "main.go", Line: 7, SourceCol: 20, Meta: map[string]any{basetypes.MetaCallSiteID: "site-b"}},
			{From: "value_a", To: "a.open", Kind: basetypes.EdgeArgOf, SourceFile: "main.go", Line: 7, SourceCol: 5, Meta: map[string]any{basetypes.MetaCallSiteID: "site-a", basetypes.MetaArgIndex: 1}},
			{From: "value_b", To: "b.open", Kind: basetypes.EdgeArgOf, SourceFile: "main.go", Line: 7, SourceCol: 20, Meta: map[string]any{basetypes.MetaCallSiteID: "site-b", basetypes.MetaArgIndex: 1}},
			{From: "caller", To: "result_a", Kind: basetypes.EdgeReturnsTo, SourceFile: "main.go", Line: 7, SourceCol: 5, Meta: map[string]any{
				basetypes.MetaCallSiteID: "site-a", basetypes.MetaReturnsToCall: true, basetypes.MetaCalleeTarget: "open", basetypes.MetaCallLine: 7,
			}},
			{From: "caller", To: "result_b", Kind: basetypes.EdgeReturnsTo, SourceFile: "main.go", Line: 7, SourceCol: 20, Meta: map[string]any{
				basetypes.MetaCallSiteID: "site-b", basetypes.MetaReturnsToCall: true, basetypes.MetaCalleeTarget: "open", basetypes.MetaCallLine: 7,
			}},
		}); err != nil {
		t.Fatal(err)
	}
	if err := MaterializeParams(ctx, graph); err != nil {
		t.Fatal(err)
	}
	for _, want := range []struct{ result, callee string }{{"result_a", "a.open"}, {"result_b", "b.open"}} {
		edges, err := graph.GetInEdgesContext(ctx, want.result)
		if err != nil {
			t.Fatal(err)
		}
		if len(edges) != 1 || edges[0].From != want.callee || edges[0].SourceCol == 0 {
			t.Fatalf("SQLite returns_to edges for %s = %+v, want source %s with callsite column", want.result, edges, want.callee)
		}
		wantSite := "site-a"
		if want.result == "result_b" {
			wantSite = "site-b"
		}
		if edges[0].Meta[basetypes.MetaCallSiteID] != wantSite {
			t.Errorf("SQLite returns_to callsite identity = %v, want %s", edges[0].Meta[basetypes.MetaCallSiteID], wantSite)
		}
	}
	for _, want := range []struct {
		value, param, site string
		col                int
	}{
		{"value_a", "param_a", "site-a", 5}, {"value_b", "param_b", "site-b", 20},
	} {
		edges, err := graph.GetOutEdgesContext(ctx, want.value)
		if err != nil {
			t.Fatal(err)
		}
		if len(edges) != 1 || edges[0].To != want.param || edges[0].SourceCol != want.col || edges[0].Meta[basetypes.MetaCallSiteID] != want.site || edges[0].Meta[basetypes.MetaArgIndex] != 1 {
			t.Errorf("SQLite arg_of edges for %s = %+v, want parameter %s at column %d with site %s and argument index 1", want.value, edges, want.param, want.col, want.site)
		}
	}
}

func returnMaterializeGraph(meta map[string]any) *graph_memory.Graph {
	graph := graph_memory.New()
	graph.AddBatchContext(context.Background(),
		[]*basetypes.Node{
			{ID: "caller", Kind: basetypes.KindFunction, Name: "caller"},
			{ID: "callee", Kind: basetypes.KindFunction, Name: "callee"},
			{ID: "result", Kind: basetypes.KindLocal, Name: "result"},
		},
		[]*basetypes.Edge{
			{From: "caller", To: "callee", Kind: basetypes.EdgeCalls, Line: 7},
			{From: "caller", To: "result", Kind: basetypes.EdgeReturnsTo, Line: 7, Meta: meta},
		},
	)
	return graph
}
