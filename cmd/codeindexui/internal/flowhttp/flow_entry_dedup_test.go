package flowhttp

import (
	"testing"

	"github.com/winezer0/parser/basetypes"

	"github.com/winezer0/codeindex/cmd/codeindexui/internal/graphview"
)

func TestMergeEquivalentFlowEntriesPrefersContractAndKeepsEvidence(t *testing.T) {
	event := routeEntryPath("event", string(basetypes.KindEvent), 0.7)
	contract := routeEntryPath("contract", string(basetypes.KindContract), 0.9)
	result := mergeEquivalentFlowEntries([]flowPath{event, contract})
	if len(result) != 1 || result[0].Nodes[0].ID != "contract" || len(result[0].EntryEvidence) != 1 || result[0].EntryEvidence[0].NodeID != "event" {
		t.Fatalf("merged paths = %+v", result)
	}
}

func TestMergeEquivalentFlowEntriesDoesNotGuessMissingBinding(t *testing.T) {
	event := routeEntryPath("event", string(basetypes.KindEvent), 0.7)
	contract := routeEntryPath("contract", string(basetypes.KindContract), 0.9)
	event.Edges[0].Meta = nil
	contract.Edges[0].Meta = nil
	result := mergeEquivalentFlowEntries([]flowPath{event, contract})
	if len(result) != 2 {
		t.Fatalf("paths = %+v, want unbound entries preserved", result)
	}
}

func routeEntryPath(rootID, rootKind string, confidence float64) flowPath {
	binding := basetypes.FrameworkBinding{
		Kind: basetypes.FrameworkBindingRoute, RegistrationID: "main.go:8:http::ANY::/exec",
		SourceContractID: "http::ANY::/exec", RuntimeEntryID: "handler", TargetCallableID: "handler", DispatchID: "http::ANY::/exec",
		Status: basetypes.FrameworkBindingAuthoritative,
	}
	return flowPath{
		Nodes: []*graphview.Node{
			{ID: rootID, Kind: rootKind, QualName: rootID, FilePath: "main.go", StartLine: 8, ContractType: basetypes.ContractHTTP, ContractMeta: map[string]any{basetypes.MetaMethod: "ANY", basetypes.MetaPath: "/exec"}, NodeMeta: map[string]any{basetypes.MetaHTTPMethod: "ANY", basetypes.MetaPath: "/exec"}},
			{ID: "handler", Kind: string(basetypes.KindFunction)},
			{ID: "sink", Kind: string(basetypes.KindFunction)},
		},
		Edges: []*graphview.Relation{
			{From: rootID, To: "handler", Kind: string(basetypes.EdgeRouteToHandler), Meta: basetypes.ApplyFrameworkBinding(nil, binding)},
			{From: "handler", To: "sink", Kind: string(basetypes.EdgeCalls)},
		},
		Confidence: confidence,
	}
}
