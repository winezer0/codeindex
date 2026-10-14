package dataflow

import (
	"github.com/winezer0/codeindex/graph/graph_memory"
	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/parser/basetypes"
	"testing"
)

// TestKeywordParameterKinds rejects forbidden or missing keyword binding evidence.
func TestKeywordParameterKinds(t *testing.T) {
	for _, kind := range []string{basetypes.ParameterPositionalOnly, basetypes.ParameterPositionalOrKeyword, basetypes.ParameterKeywordOnly, basetypes.ParameterVarPositional, basetypes.ParameterVarKeyword, ""} {
		t.Run(kind, func(t *testing.T) {
			g := argumentMaterializeGraph(map[string]any{basetypes.MetaArgIndex: 0, basetypes.MetaArgumentName: "x"}, map[string]any{basetypes.MetaPosition: 1, basetypes.MetaParameterKind: kind}, nil)
			if err := MaterializeParams(t.Context(), g); err != nil {
				t.Fatal(err)
			}
			want := "callee"
			if kind == basetypes.ParameterPositionalOrKeyword || kind == basetypes.ParameterKeywordOnly {
				want = testParamID
			}
			edges := graph_testutil.OutEdges(t, t.Context(), g, "caller")
			if len(edges) != 1 || edges[0].To != want {
				t.Fatalf("edges=%+v want=%s", edges, want)
			}
		})
	}
}

// TestDuplicatePositionalKeywordKeepsCallableTarget avoids confirming an invalid double binding.
func TestDuplicatePositionalKeywordKeepsCallableTarget(t *testing.T) {
	g := graph_memory.New()
	meta := map[string]any{basetypes.MetaPosition: 1, basetypes.MetaParameterKind: basetypes.ParameterPositionalOrKeyword}
	g.AddBatchContext(t.Context(), []*basetypes.Node{{ID: "a", Kind: basetypes.KindParam}, {ID: "b", Kind: basetypes.KindParam}, {ID: "callee", Kind: basetypes.KindFunction}, {ID: testParamID, Kind: basetypes.KindParam, Name: "x", Meta: meta}}, []*basetypes.Edge{
		{From: testParamID, To: "callee", Kind: basetypes.EdgeParamOf},
		{From: "a", To: "callee", Kind: basetypes.EdgeArgOf, SourceFile: "call.py", Line: 3, SourceCol: 5, Meta: map[string]any{basetypes.MetaArgIndex: 1}},
		{From: "b", To: "callee", Kind: basetypes.EdgeArgOf, SourceFile: "call.py", Line: 3, SourceCol: 5, Meta: map[string]any{basetypes.MetaArgIndex: 0, basetypes.MetaArgumentName: "x"}},
	})
	if err := MaterializeParams(t.Context(), g); err != nil {
		t.Fatal(err)
	}
	for _, source := range []string{"a", "b"} {
		edges := graph_testutil.OutEdges(t, t.Context(), g, source)
		if len(edges) != 1 || edges[0].To != "callee" {
			t.Fatalf("%s edges=%+v", source, edges)
		}
	}
}

// TestPositionalArgumentRejectsKeywordOnly prevents ordinal matches to keyword-only declarations.
func TestPositionalArgumentRejectsKeywordOnly(t *testing.T) {
	for _, kind := range []string{basetypes.ParameterKeywordOnly, basetypes.ParameterVarKeyword} {
		t.Run(kind, func(t *testing.T) {
			g := argumentMaterializeGraph(map[string]any{basetypes.MetaArgIndex: 1}, map[string]any{basetypes.MetaPosition: 1, basetypes.MetaParameterKind: kind}, nil)
			if err := MaterializeParams(t.Context(), g); err != nil {
				t.Fatal(err)
			}
			edges := graph_testutil.OutEdges(t, t.Context(), g, "caller")
			if len(edges) != 1 || edges[0].To != "callee" {
				t.Fatalf("invalid positional binding: %+v", edges)
			}
		})
	}
}
