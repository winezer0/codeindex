package valueendpoint

import (
	"context"
	"testing"

	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

type slotProvider struct {
	subgraph *toolscontract.GraphContextResult
}

func (p slotProvider) QueryGraphContext(context.Context, toolscontract.GraphContextRequest) (toolscontract.GraphContextResult, error) {
	if p.subgraph == nil {
		return toolscontract.GraphContextResult{}, nil
	}
	return *p.subgraph, nil
}

func TestDiscoverReturnIndexesSortsAndDeduplicates(t *testing.T) {
	provider := slotProvider{subgraph: &toolscontract.GraphContextResult{Edges: []toolscontract.EdgeInfo{
		{From: "source", To: "call-1", Kind: basetypes.EdgeReturnsTo, HasReturnPosition: true, ReturnPosition: 2},
		{From: "source", To: "call-2", Kind: basetypes.EdgeReturnsTo, HasReturnPosition: true, ReturnPosition: 0},
		{From: "source", To: "call-3", Kind: basetypes.EdgeReturnsTo, HasReturnPosition: true, ReturnPosition: 2},
	}}}
	got, err := DiscoverReturnIndexes(context.Background(), provider, "source")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0] != 0 || got[1] != 2 {
		t.Fatalf("return indexes = %v, want [0 2]", got)
	}
}

func TestDiscoverArgumentIndexesUsesSinkDirection(t *testing.T) {
	provider := slotProvider{subgraph: &toolscontract.GraphContextResult{Edges: []toolscontract.EdgeInfo{
		{From: "value", To: "sink", Kind: basetypes.EdgeArgOf, HasArgIndex: true, ArgIndex: 3},
	}}}
	got, err := DiscoverArgumentIndexes(context.Background(), provider, "sink")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0] != 3 {
		t.Fatalf("argument indexes = %v, want [3]", got)
	}
}
