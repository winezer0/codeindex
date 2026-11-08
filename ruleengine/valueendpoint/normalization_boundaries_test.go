package valueendpoint

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"testing"

	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

// TestNormalizationBoundaries exercises both endpoint roles under the same native policy.
func TestNormalizationBoundaries(t *testing.T) {
	failure := errors.New("context failed")
	root := &toolscontract.NodeInfo{ID: "root", Kind: basetypes.KindFunction}
	match := func(*toolscontract.NodeInfo) bool { return true }
	for _, sourceSide := range []bool{true, false} {
		for _, test := range []struct {
			name      string
			provider  Source
			roots     []*toolscontract.NodeInfo
			matcher   NodeMatcher
			options   EndpointResolveOptions
			want      string
			wantError error
		}{
			{name: "no_provider", roots: []*toolscontract.NodeInfo{root}, want: "[]"},
			{name: "no_roots", provider: normalizeProvider{}, want: "[]"},
			{name: "invalid_roots", provider: normalizeProvider{}, roots: []*toolscontract.NodeInfo{nil, {}}, options: EndpointResolveOptions{AllowDirect: true}, want: "[]"},
			{name: "unbound_without_discovery", provider: normalizeProvider{}, roots: []*toolscontract.NodeInfo{root, root}, options: EndpointResolveOptions{AllowDirect: true, KeepUnbound: true}, want: "[root:root:direct:[]:[]]"},
			{name: "without_matcher", provider: normalizeProvider{}, roots: []*toolscontract.NodeInfo{root}, options: EndpointResolveOptions{AllowDirect: true, AllowDiscovery: true, KeepUnbound: true}, want: "[root:root:direct:[]:[]]"},
			{name: "discard_unbound", provider: normalizeProvider{}, roots: []*toolscontract.NodeInfo{root}, matcher: match, options: EndpointResolveOptions{AllowDirect: true, AllowDiscovery: true}, want: "[]"},
			{name: "keep_unbound", provider: normalizeProvider{}, roots: []*toolscontract.NodeInfo{root}, matcher: match, options: EndpointResolveOptions{AllowDirect: true, AllowDiscovery: true, KeepUnbound: true}, want: "[root:root:direct:[]:[]]"},
			{name: "configured_slots", provider: contextSourceFunc(func(context.Context, toolscontract.GraphContextRequest) (toolscontract.GraphContextResult, error) {
				t.Fatal("configured slots re-queried")
				return toolscontract.GraphContextResult{}, nil
			}),
				roots: []*toolscontract.NodeInfo{root}, matcher: match, options: EndpointResolveOptions{AllowDirect: true, AllowDiscovery: true, ReturnIndexes: map[string][]int{"root": {1}}, ArgumentIndexes: map[string][]int{"root": {2}}}, want: "configured"},
			{name: "direct_error", provider: contextSourceFunc(func(context.Context, toolscontract.GraphContextRequest) (toolscontract.GraphContextResult, error) {
				return toolscontract.GraphContextResult{}, failure
			}),
				roots: []*toolscontract.NodeInfo{root}, matcher: match, options: EndpointResolveOptions{AllowDirect: true}, wantError: failure, want: "[]"},
			{name: "discovery_error", provider: contextSourceFunc(func(context.Context, toolscontract.GraphContextRequest) (toolscontract.GraphContextResult, error) {
				return toolscontract.GraphContextResult{}, failure
			}),
				roots: []*toolscontract.NodeInfo{root}, matcher: match, options: EndpointResolveOptions{AllowDiscovery: true}, wantError: failure, want: "[]"},
			{name: "optional_discovery_unavailable", provider: contextSourceFunc(func(context.Context, toolscontract.GraphContextRequest) (toolscontract.GraphContextResult, error) {
				return toolscontract.GraphContextResult{}, toolscontract.ErrCapabilityUnavailable
			}),
				roots: []*toolscontract.NodeInfo{root}, matcher: match, options: EndpointResolveOptions{AllowDirect: true, AllowDiscovery: true, KeepUnbound: true}, want: "[root:root:direct:[]:[]]"},
		} {
			t.Run(fmt.Sprintf("%v/%s", sourceSide, test.name), func(t *testing.T) {
				var endpoints []Endpoint
				var err error
				if sourceSide {
					endpoints, _, err = ResolveSourceEndpoints(t.Context(), test.provider, test.roots, test.matcher, test.options)
				} else {
					endpoints, _, err = ResolveSinkEndpoints(t.Context(), test.provider, test.roots, test.matcher, test.options)
				}
				if !errors.Is(err, test.wantError) {
					t.Fatalf("error=%v; want=%v", err, test.wantError)
				}
				got := make([]string, 0, len(endpoints))
				for _, endpoint := range endpoints {
					got = append(got, fmt.Sprintf("%s:%s:%s:%v:%v", endpoint.RootID, endpoint.ID, endpoint.Origin, endpoint.ReturnIndexes, endpoint.ArgumentIndexes))
				}
				want := test.want
				if want == "configured" {
					want = "[root:root:direct:[1]:[]]"
					if !sourceSide {
						want = "[root:root:direct:[]:[2]]"
					}
				}
				if fmt.Sprint(got) != want {
					t.Fatalf("endpoints=%v; want=%s", got, want)
				}
			})
		}
	}
}

// TestValueDiscoveryBoundaries retains separate roots, native budgets and explicit slot evidence.
func TestValueDiscoveryBoundaries(t *testing.T) {
	rootA, rootB := &toolscontract.NodeInfo{ID: "a", Kind: basetypes.KindFunction}, &toolscontract.NodeInfo{ID: "b", Kind: basetypes.KindFunction}
	target := toolscontract.NodeInfo{ID: "target", QualName: "app.Target", Kind: basetypes.KindFunction}
	confidence := toolscontract.ConfidenceFilter{Origins: []string{basetypes.OriginASTResolved}}
	for _, sourceSide := range []bool{true, false} {
		t.Run(fmt.Sprint(sourceSide), func(t *testing.T) {
			calls := 0
			source := contextSourceFunc(func(_ context.Context, request toolscontract.GraphContextRequest) (toolscontract.GraphContextResult, error) {
				expected := toolscontract.GraphContextRequest{RootID: []string{"a", "b"}[calls], Direction: toolscontract.GraphContextForward, EdgeKinds: discoveryEdgeKinds(),
					Budget: toolscontract.FlowQueryBudget{MaxNodes: 5000, MaxEdges: 10000, MaxDepth: 9, MaxPaths: 7}, Confidence: confidence}
				if !reflect.DeepEqual(request, expected) {
					t.Fatalf("request=%#v; want=%#v", request, expected)
				}
				calls++
				return toolscontract.GraphContextResult{Nodes: []toolscontract.NodeInfo{{}, target}, Edges: []toolscontract.EdgeInfo{
					{From: target.ID, To: "value", Kind: basetypes.EdgeReturnsTo, HasReturnPosition: true, ReturnPosition: 0},
					{From: "value", To: target.ID, Kind: basetypes.EdgeArgOf, HasArgIndex: true, ArgIndex: 1},
					{From: "value", To: "absent", Kind: basetypes.EdgeArgOf, HasArgIndex: true, ArgIndex: 2},
				}}, nil
			})
			roots := []*toolscontract.NodeInfo{nil, {}, {ID: "contract", Kind: basetypes.KindContract}, rootA, rootB}
			options := DiscoveryOptions{Depth: 9, MaxPaths: 7, Confidence: confidence}
			var got string
			if sourceSide {
				candidates, discoveries, err := DiscoverSources(t.Context(), source, roots, func(node *toolscontract.NodeInfo) bool { return node.ID == "target" }, options)
				if err != nil {
					t.Fatal(err)
				}
				got = fmt.Sprintf("%v|%v|%v|%v", candidates[0].ReturnIndexes, candidates[1].ReturnIndexes, discoveries[0].RootID, discoveries[1].RootID)
			} else {
				candidates, discoveries, err := DiscoverSinks(t.Context(), source, roots, func(node *toolscontract.NodeInfo) bool { return node.ID == "target" }, options)
				if err != nil {
					t.Fatal(err)
				}
				got = fmt.Sprintf("%v|%v|%v|%v", candidates[0].ArgumentIndexes, candidates[1].ArgumentIndexes, discoveries[0].RootID, discoveries[1].RootID)
			}
			want := "[0]|[0]|a|b"
			if !sourceSide {
				want = "[1]|[1]|a|b"
			}
			if calls != 2 || got != want {
				t.Fatalf("calls=%d result=%s; want 2/%s", calls, got, want)
			}
		})
	}
}
