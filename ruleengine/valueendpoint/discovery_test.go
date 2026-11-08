package valueendpoint

import (
	"context"
	"testing"

	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

type discoveryProvider struct {
	subgraph *toolscontract.GraphContextResult
}

func (p discoveryProvider) QueryGraphContext(context.Context, toolscontract.GraphContextRequest) (toolscontract.GraphContextResult, error) {
	if p.subgraph == nil {
		return toolscontract.GraphContextResult{}, nil
	}
	return *p.subgraph, nil
}

func TestDiscoverSinksUsesPersistedArgumentBindings(t *testing.T) {
	root := &toolscontract.NodeInfo{ID: "source", Kind: basetypes.KindFunction}
	sink := &toolscontract.NodeInfo{ID: "sink", Name: "Command", QualName: "os/exec.Command", Kind: basetypes.KindFunction}
	provider := discoveryProvider{subgraph: &toolscontract.GraphContextResult{
		Nodes: []toolscontract.NodeInfo{*root, *sink},
		Edges: []toolscontract.EdgeInfo{
			{From: "value", To: sink.ID, Kind: basetypes.EdgeArgOf, HasArgIndex: true, ArgIndex: 2},
			{From: "value", To: sink.ID, Kind: basetypes.EdgeArgOf, HasArgIndex: true, ArgIndex: 2},
			{From: "value", To: sink.ID, Kind: basetypes.EdgeArgOf, HasArgIndex: true, ArgIndex: 0},
			{From: "value", To: sink.ID, Kind: basetypes.EdgeArgOf},
		},
	}}
	candidates, discoveries, err := DiscoverSinks(context.Background(), provider, []*toolscontract.NodeInfo{root}, func(node *toolscontract.NodeInfo) bool {
		return node.QualName == "os/exec.Command"
	}, DiscoveryOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if len(candidates) != 1 || len(discoveries) != 1 {
		t.Fatalf("discovery = candidates=%+v discoveries=%+v", candidates, discoveries)
	}
	if candidates[0].Node.ID != sink.ID || len(candidates[0].ArgumentIndexes) != 2 || candidates[0].ArgumentIndexes[0] != 0 || candidates[0].ArgumentIndexes[1] != 2 {
		t.Fatalf("candidate = %+v", candidates[0])
	}
	if discoveries[0].RootID != root.ID || discoveries[0].SinkID != sink.ID {
		t.Fatalf("discovery metadata = %+v", discoveries[0])
	}
}

func TestDiscoverSinksRequiresArgumentBinding(t *testing.T) {
	root := &toolscontract.NodeInfo{ID: "source", Kind: basetypes.KindFunction}
	sink := &toolscontract.NodeInfo{ID: "sink", QualName: "os/exec.Command", Kind: basetypes.KindFunction}
	provider := discoveryProvider{subgraph: &toolscontract.GraphContextResult{
		Nodes: []toolscontract.NodeInfo{*root, *sink},
		Edges: []toolscontract.EdgeInfo{
			{From: "value", To: sink.ID, Kind: basetypes.EdgeArgOf},
			{From: "value", To: sink.ID, Kind: basetypes.EdgeValueFlow},
		},
	}}
	candidates, discoveries, err := DiscoverSinks(context.Background(), provider, []*toolscontract.NodeInfo{root}, func(*toolscontract.NodeInfo) bool { return true }, DiscoveryOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if len(candidates) != 0 || len(discoveries) != 0 {
		t.Fatalf("unbound sink discovery = candidates=%+v discoveries=%+v", candidates, discoveries)
	}
}
