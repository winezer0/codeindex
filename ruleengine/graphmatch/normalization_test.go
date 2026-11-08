package graphmatch

import (
	"errors"
	"reflect"
	"testing"

	"github.com/winezer0/codeindex/ruleengine/pathmatch"
	"github.com/winezer0/codeindex/ruleengine/rule"
	"github.com/winezer0/codeindex/ruleengine/valueendpoint"
	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

// TestNormalizationFailureRetainsSelectedRoots preserves source/sink identity when slot evidence is incomplete.
func TestNormalizationFailureRetainsSelectedRoots(t *testing.T) {
	failure := errors.New("slot query failed")
	for _, role := range []string{"Source", "Sink"} {
		t.Run(role, func(t *testing.T) {
			source := &preparationSource{
				resolve: func(query toolscontract.ResolveSymbolCandidatesRequest) (toolscontract.ResolveSymbolCandidatesResult, error) {
					return exactResolution(toolscontract.NodeInfo{ID: query.Query, Kind: basetypes.KindFunction, Language: basetypes.LanguageGo}), nil
				},
				graph: func(query toolscontract.GraphContextRequest) (toolscontract.GraphContextResult, error) {
					if query.RootID == role {
						return toolscontract.GraphContextResult{SnapshotIdentity: "partial"}, failure
					}
					return toolscontract.GraphContextResult{}, nil
				},
			}
			result, err := Prepare(t.Context(), source, Request{Rule: &rule.Rule{Locate: rule.LocateNode, Mode: rule.ModeTF, Sources: []string{"Source"}, Sinks: []string{"Sink"}}})
			if !errors.Is(err, failure) || !result.Incomplete || !reflect.DeepEqual(endpointIDs(result.Sources), []string{"Source"}) || !reflect.DeepEqual(endpointIDs(result.Sinks), []string{"Sink"}) {
				t.Fatalf("sources=%v sinks=%v incomplete=%v error=%v", endpointIDs(result.Sources), endpointIDs(result.Sinks), result.Incomplete, err)
			}
			if result.ContextFailure == nil || result.ContextFailure.Request.RootID != role || result.ContextFailure.Result.SnapshotIdentity != "partial" || !errors.Is(result.ContextFailure, failure) {
				t.Fatalf("failed context lost: %#v", result.ContextFailure)
			}
		})
	}
}

// TestContextAttachment keeps discovered identity, slots and every root interpretation without aliasing slices.
func TestContextAttachment(t *testing.T) {
	root := &toolscontract.NodeInfo{ID: "root"}
	owner := &toolscontract.NodeInfo{ID: "handler"}
	input := valueendpoint.Endpoint{RootID: "root", ID: "child", Node: &toolscontract.NodeInfo{ID: "child"}, Owner: root, ReturnIndexes: []int{2}, ArgumentIndexes: []int{1}, CarrierNodeIDs: []string{"carrier"}, Prefix: []*toolscontract.EdgeInfo{{From: "root", To: "child"}}, Origin: valueendpoint.EndpointOriginDiscovered}
	contexts := attachContexts([]pathmatch.Endpoint{{Endpoint: valueendpoint.Endpoint{ID: "handler", Node: root, Owner: owner, Prefix: []*toolscontract.EdgeInfo{{From: "contract", To: "handler"}}}, Incomplete: true}, {Endpoint: valueendpoint.Endpoint{ID: "second", Node: root}}}, []valueendpoint.Endpoint{input})
	if len(contexts) != 2 || contexts[0].ID != "child" || !reflect.DeepEqual(contexts[0].Owner, owner) || contexts[0].Prefix[0].To != "handler" || !contexts[0].Incomplete || !reflect.DeepEqual(contexts[1].Owner, root) || contexts[1].Prefix[0].To != "child" || contexts[1].Origin != input.Origin {
		t.Fatalf("context IDs=%v", endpointIDs(contexts))
	}
	contexts[0].ReturnIndexes[0], contexts[0].ArgumentIndexes[0], contexts[0].CarrierNodeIDs[0] = 9, 8, "changed"
	contexts[0].Owner.Name = "changed"
	contexts[1].Owner.Name = "changed"
	if owner.Name != "" || root.Name != "" {
		t.Fatal("callable owner evidence was shared")
	}
	if !reflect.DeepEqual(contexts[1].ReturnIndexes, []int{2}) || !reflect.DeepEqual(input.ArgumentIndexes, []int{1}) || input.CarrierNodeIDs[0] != "carrier" {
		t.Fatal("mutable slot/context slices were shared")
	}
	fallback := attachContexts([]pathmatch.Endpoint{{Endpoint: valueendpoint.Endpoint{ID: "handler", Node: root}}}, []valueendpoint.Endpoint{{ID: "root", Node: root}})
	if len(fallback) != 1 || fallback[0].ID != "handler" {
		t.Fatalf("fallback IDs=%v", endpointIDs(fallback))
	}
}

// TestIncompleteNormalizationKeepsPlaceholder retains bounded selection even with no usable value root.
func TestIncompleteNormalizationKeepsPlaceholder(t *testing.T) {
	source := &preparationSource{resolve: func(toolscontract.ResolveSymbolCandidatesRequest) (toolscontract.ResolveSymbolCandidatesResult, error) {
		return toolscontract.ResolveSymbolCandidatesResult{ResolutionState: toolscontract.SymbolResolutionStateIncomplete, Truncated: true}, nil
	}}
	result, err := Prepare(t.Context(), source, Request{Rule: &rule.Rule{Locate: rule.LocateNode, Mode: rule.ModeTF, Sinks: []string{"Sink"}}})
	if err != nil || !result.Incomplete || len(result.Sinks) != 1 || result.Sinks[0].ID != "" || !result.Sinks[0].Incomplete || len(source.contexts) != 0 {
		t.Fatalf("IDs=%v incomplete=%v error=%v", endpointIDs(result.Sinks), result.Incomplete, err)
	}
}
