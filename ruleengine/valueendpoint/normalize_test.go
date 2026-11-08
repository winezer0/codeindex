package valueendpoint

import (
	"context"
	"testing"

	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

type normalizeProvider struct {
	graphs map[string]*toolscontract.GraphContextResult
}

// TestConcreteValueEndpointsRemainDirect prevents callable discovery from replacing actual values.
func TestConcreteValueEndpointsRemainDirect(t *testing.T) {
	for _, kind := range []basetypes.NodeKind{basetypes.KindParam, basetypes.KindLocal, basetypes.KindVariable} {
		t.Run(string(kind), func(t *testing.T) {
			root := &toolscontract.NodeInfo{ID: "value", Kind: kind}
			options := EndpointResolveOptions{AllowDirect: true, AllowDiscovery: true, KeepUnbound: true}
			matcher := func(*toolscontract.NodeInfo) bool { t.Fatal("value endpoint reached discovery"); return false }
			for _, resolve := range []func(context.Context, Source, []*toolscontract.NodeInfo, NodeMatcher, EndpointResolveOptions) ([]Endpoint, error){
				func(ctx context.Context, provider Source, roots []*toolscontract.NodeInfo, match NodeMatcher, opts EndpointResolveOptions) ([]Endpoint, error) {
					result, _, err := ResolveSourceEndpoints(ctx, provider, roots, match, opts)
					return result, err
				},
				func(ctx context.Context, provider Source, roots []*toolscontract.NodeInfo, match NodeMatcher, opts EndpointResolveOptions) ([]Endpoint, error) {
					result, _, err := ResolveSinkEndpoints(ctx, provider, roots, match, opts)
					return result, err
				},
			} {
				result, err := resolve(t.Context(), normalizeProvider{}, []*toolscontract.NodeInfo{root}, matcher, options)
				if err != nil || len(result) != 1 || result[0].ID != root.ID || result[0].Origin != EndpointOriginDirect {
					t.Fatalf("direct value endpoint lost: result=%+v error=%v", result, err)
				}
			}
		})
	}
}

func (p normalizeProvider) QueryGraphContext(_ context.Context, request toolscontract.GraphContextRequest) (toolscontract.GraphContextResult, error) {
	if p.graphs[request.RootID] == nil {
		return toolscontract.GraphContextResult{}, nil
	}
	return *p.graphs[request.RootID], nil
}

func TestResolveSourceEndpointsUsesDirectSlotsBeforeDiscovery(t *testing.T) {
	root := &toolscontract.NodeInfo{ID: "source", QualName: "pkg.Read", Kind: basetypes.KindFunction}
	provider := normalizeProvider{graphs: map[string]*toolscontract.GraphContextResult{
		root.ID: {Nodes: []toolscontract.NodeInfo{*root}, Edges: []toolscontract.EdgeInfo{{From: root.ID, To: "value", Kind: basetypes.EdgeReturnsTo, HasReturnPosition: true, ReturnPosition: 0}}},
	}}

	endpoints, discoveries, err := ResolveSourceEndpoints(context.Background(), provider, []*toolscontract.NodeInfo{root}, func(*toolscontract.NodeInfo) bool { return false }, EndpointResolveOptions{AllowDirect: true, AllowDiscovery: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(discoveries) != 0 || len(endpoints) != 1 {
		t.Fatalf("endpoints=%+v discoveries=%+v", endpoints, discoveries)
	}
	if endpoints[0].Origin != EndpointOriginDirect || len(endpoints[0].ReturnIndexes) != 1 || endpoints[0].ReturnIndexes[0] != 0 {
		t.Fatalf("endpoint=%+v", endpoints[0])
	}
}

func TestResolveSinkEndpointsDiscoversUnboundRoot(t *testing.T) {
	root := &toolscontract.NodeInfo{ID: "handler", Kind: basetypes.KindFunction}
	sink := &toolscontract.NodeInfo{ID: "sink", QualName: "os/exec.Command", Kind: basetypes.KindFunction}
	provider := normalizeProvider{graphs: map[string]*toolscontract.GraphContextResult{
		root.ID: {Nodes: []toolscontract.NodeInfo{*root, *sink}, Edges: []toolscontract.EdgeInfo{{From: "value", To: sink.ID, Kind: basetypes.EdgeArgOf, HasArgIndex: true, ArgIndex: 2}}},
	}}

	endpoints, discoveries, err := ResolveSinkEndpoints(context.Background(), provider, []*toolscontract.NodeInfo{root}, func(node *toolscontract.NodeInfo) bool {
		return node != nil && node.QualName == "os/exec.Command"
	}, EndpointResolveOptions{AllowDiscovery: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(endpoints) != 1 || len(discoveries) != 1 {
		t.Fatalf("endpoints=%+v discoveries=%+v", endpoints, discoveries)
	}
	if endpoints[0].Origin != EndpointOriginDiscovered || endpoints[0].RootID != root.ID || endpoints[0].ID != sink.ID || len(endpoints[0].ArgumentIndexes) != 1 || endpoints[0].ArgumentIndexes[0] != 2 {
		t.Fatalf("endpoint=%+v", endpoints[0])
	}
}

func TestResolveSinkEndpointsPreservesIndependentRoots(t *testing.T) {
	first := &toolscontract.NodeInfo{ID: "handler-a", Kind: basetypes.KindFunction}
	second := &toolscontract.NodeInfo{ID: "handler-b", Kind: basetypes.KindFunction}
	sink := &toolscontract.NodeInfo{ID: "sink", QualName: "os/exec.Command", Kind: basetypes.KindFunction}
	subgraph := func(root *toolscontract.NodeInfo) *toolscontract.GraphContextResult {
		return &toolscontract.GraphContextResult{Nodes: []toolscontract.NodeInfo{*root, *sink}, Edges: []toolscontract.EdgeInfo{{From: "value", To: sink.ID, Kind: basetypes.EdgeArgOf, HasArgIndex: true, ArgIndex: 1}}}
	}
	provider := normalizeProvider{graphs: map[string]*toolscontract.GraphContextResult{first.ID: subgraph(first), second.ID: subgraph(second)}}

	endpoints, discoveries, err := ResolveSinkEndpoints(context.Background(), provider, []*toolscontract.NodeInfo{first, second}, func(*toolscontract.NodeInfo) bool { return true }, EndpointResolveOptions{AllowDiscovery: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(endpoints) != 2 || len(discoveries) != 2 || endpoints[0].RootID == endpoints[1].RootID {
		t.Fatalf("endpoints=%+v discoveries=%+v, want one endpoint per root", endpoints, discoveries)
	}
}
