package resultfilter

import (
	"testing"

	"github.com/winezer0/parser/basetypes"
)

func TestApplyFiltersDisabledFunctionShape(t *testing.T) {
	result := &basetypes.ExtractionResult{
		Nodes: []*basetypes.Node{
			{ID: "fn", Kind: basetypes.KindFunction},
			{ID: "param", Kind: basetypes.KindParam},
		},
		Edges: []*basetypes.Edge{
			{From: "param", To: "fn", Kind: basetypes.EdgeParamOf},
		},
	}

	Apply("main.go", Config{EnableFuncShape: false}, result)

	if len(result.Nodes) != 1 || result.Nodes[0].ID != "fn" {
		t.Fatalf("nodes = %+v, want only function node", result.Nodes)
	}
	if len(result.Edges) != 0 {
		t.Fatalf("edges = %+v, want no dangling param edge", result.Edges)
	}
}
