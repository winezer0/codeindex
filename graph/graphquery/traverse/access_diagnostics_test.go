package traverse

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/analysiscontract"
	"github.com/winezer0/parser/basetypes"
)

// TestAccessDiagnosticNature never treats another successful value path as access proof.
func TestAccessDiagnosticNature(t *testing.T) {
	field := basetypes.ToNode{NodeKind: basetypes.KindField, Name: "Destination", IsResolved: true}.InitToNodeID()
	for _, name := range []string{"receiver", "receiver selector base", "other field occurrence", "other owner", "other sink", "missing call", "missing occurrence", "candidate call", "candidate binding", "write", "budget", "forward", "async", "missing position", "field as argument", "missing evidence", "varying receiver", "missing call position", "missing binding position", "callback", "return instead of argument"} {
		t.Run(name, func(t *testing.T) {
			read := &basetypes.Edge{From: field, To: "owner", Kind: basetypes.EdgeReads, SourceFile: "flow.go", Line: 8, SourceCol: 4, Origin: basetypes.OriginASTResolved}
			binding := &basetypes.Edge{From: "value", To: "sink", Kind: basetypes.EdgeArgOf, SourceFile: "flow.go", Line: 8, SourceCol: 2,
				Meta: map[string]any{basetypes.MetaCallerCallable: "owner", basetypes.MetaArgIndex: 1, basetypes.MetaCallSiteID: "site", basetypes.MetaOccurrenceID: "occ"}}
			call := &basetypes.Edge{From: "owner", To: "sink", Kind: basetypes.EdgeCalls, SourceFile: "flow.go", Line: 8, SourceCol: 2, Origin: basetypes.OriginASTResolved,
				Meta: map[string]any{basetypes.MetaCallSiteID: "site", basetypes.MetaOccurrenceID: "occ", basetypes.MetaReceiverPath: "c.Destination"}}
			checker := &callConsistency{calls: map[string][]*basetypes.Edge{"owner": {call}}, limited: map[string]bool{}}
			gap := bindingGap{Code: analysiscontract.GapAccessValueFlowUnproven, Edge: read}
			prefix := Path{Nodes: []string{"sink", "value", "owner"}, Edges: []*basetypes.Edge{binding}}
			switch name {
			case "receiver selector base":
				read.SourceCol = 2
			case "other field occurrence":
				read.SourceCol = 20
			case "other owner":
				binding.Meta[basetypes.MetaCallerCallable] = "other"
			case "other sink":
				prefix.Nodes[0] = "other"
			case "missing call":
				checker.calls = nil
			case "missing occurrence":
				delete(binding.Meta, basetypes.MetaOccurrenceID)
			case "candidate call":
				call.Meta[basetypes.MetaCandidate] = true
			case "candidate binding":
				binding.Meta[basetypes.MetaCandidate] = true
			case "write":
				read.Kind = basetypes.EdgeWrites
			case "budget":
				checker.limited["owner"] = true
			case "async":
				binding.Meta[basetypes.MetaMode] = basetypes.MetaModeGoroutine
			case "missing position":
				read.SourceCol = 0
			case "field as argument":
				binding.From = field
			case "missing evidence":
				gap.Code = gapMemoryBindingMissing
			case "varying receiver":
				call.Meta[basetypes.MetaReceiverMayVary] = true
			case "missing call position":
				call.Line = 0
			case "missing binding position":
				binding.SourceCol = 0
			case "callback":
				binding.Meta[basetypes.MetaAsyncCallbackInvocation] = true
			case "return instead of argument":
				binding.Kind = basetypes.EdgeReturnsTo
			}
			want := analysiscontract.DiagnosticMissing
			if name == "receiver" || name == "receiver selector base" {
				want = analysiscontract.DiagnosticFiltered
			}
			nature, err := checker.accessDiagnosticNature(t.Context(), gap, pathState{path: prefix}, name != "forward")
			require.NoError(t, err)
			require.Equal(t, want, nature)
		})
	}
}

// TestRequestSourceAccessDiagnostic requires the exact reached source boundary, not another path.
func TestRequestSourceAccessDiagnostic(t *testing.T) {
	for _, name := range []string{"bound source", "no source", "active return", "other owner", "other file", "write", "forward", "other category", "other carrier", "missing return", "missing call", "candidate return", "candidate call", "missing callsite", "missing occurrence", "missing return slot", "conflicting occurrence", "conflicting position", "async return", "async call", "callback", "budget gap", "candidate read", "missing read position", "missing source position"} {
		t.Run(name, func(t *testing.T) {
			returned := &basetypes.Edge{From: "request-source", To: "input", Kind: basetypes.EdgeReturnsTo, SourceFile: "main.go", Line: 13, SourceCol: 9, Origin: basetypes.OriginASTResolved,
				Meta: map[string]any{basetypes.MetaCallerCallable: "owner", basetypes.MetaSemanticCategory: "query_get", basetypes.MetaReturnPosition: 0, basetypes.MetaCallSiteID: "source-site", basetypes.MetaOccurrenceID: "source-occ"}}
			call := &basetypes.Edge{From: "owner", To: "request-source", Kind: basetypes.EdgeCalls, SourceFile: "main.go", Line: 13, SourceCol: 9, Origin: basetypes.OriginASTResolved,
				Meta: map[string]any{basetypes.MetaCallSiteID: "source-site", basetypes.MetaOccurrenceID: "source-occ"}}
			binding, ok := sourceBindingFromEdge(returned, "owner")
			require.True(t, ok)
			state := pathState{node: "owner", source: binding, path: Path{Nodes: []string{"sink", "input", "request-source", "owner"}, Edges: []*basetypes.Edge{returned, call}}}
			read := &basetypes.Edge{From: "field", To: "owner", Kind: basetypes.EdgeReads, SourceFile: "main.go", Line: 13, SourceCol: 11, Origin: basetypes.OriginLSPResolved}
			gap := bindingGap{Code: analysiscontract.GapAccessValueFlowUnproven, Edge: read}
			switch name {
			case "no source":
				state.source = taintSourceBinding{}
			case "active return":
				state.callFrames = []taintCallFrame{{Caller: "owner", Callee: "request-source"}}
			case "other owner":
				read.To = "other"
			case "other file":
				read.SourceFile = "other.go"
			case "write":
				read.Kind = basetypes.EdgeWrites
			case "other category":
				returned.Meta[basetypes.MetaSemanticCategory] = "ordinary-return"
			case "other carrier":
				state.source.CarrierID = "unrelated"
			case "missing return":
				state.path.Edges = []*basetypes.Edge{call}
			case "missing call":
				state.path.Edges = []*basetypes.Edge{returned}
			case "candidate return":
				returned.Meta[basetypes.MetaCandidate] = true
			case "candidate call":
				call.Meta[basetypes.MetaCandidate] = true
			case "missing callsite":
				delete(returned.Meta, basetypes.MetaCallSiteID)
			case "missing occurrence":
				delete(returned.Meta, basetypes.MetaOccurrenceID)
			case "missing return slot":
				delete(returned.Meta, basetypes.MetaReturnPosition)
			case "conflicting occurrence":
				call.Meta[basetypes.MetaOccurrenceID] = "other"
			case "conflicting position":
				call.Line++
			case "async return":
				returned.Meta[basetypes.MetaMode] = basetypes.MetaModeGoroutine
			case "async call":
				call.Meta[basetypes.MetaMode] = basetypes.MetaModeGoroutine
			case "callback":
				call.Meta[basetypes.MetaAsyncCallbackInvocation] = true
			case "budget gap":
				gap.Code = basetypes.GapValueContextBudget
			case "candidate read":
				read.Meta = map[string]any{basetypes.MetaCandidate: true}
			case "missing read position":
				read.SourceCol = 0
			case "missing source position":
				returned.SourceCol, call.SourceCol = 0, 0
			}
			want := analysiscontract.DiagnosticMissing
			if name == "bound source" {
				want = analysiscontract.DiagnosticFiltered
			} else if name == "budget gap" {
				want = analysiscontract.DiagnosticBudget
			}
			checker := newCallConsistency(nil, Policy{})
			nature, err := checker.accessDiagnosticNature(t.Context(), gap, state, name != "forward")
			require.NoError(t, err)
			require.Equal(t, want, nature)
		})
	}
}
