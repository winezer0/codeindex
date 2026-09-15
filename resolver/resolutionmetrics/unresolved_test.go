package resolutionmetrics

import (
	"testing"

	"github.com/winezer0/parser/basetypes"
)

func TestDiagnoseUnresolved(t *testing.T) {
	tests := []struct {
		name         string
		edge         *basetypes.Edge
		wantReason   UnresolvedReason
		wantProvider bool
	}{
		{name: "resolved", edge: &basetypes.Edge{To: basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "Run", IsResolved: true}.ToNodeID()}, wantReason: UnresolvedReasonNone},
		{name: "ambiguous", edge: unresolvedDiagnosticEdge(basetypes.KindFunction, basetypes.EdgeCalls, basetypes.ResolutionAmbiguous), wantReason: UnresolvedReasonAmbiguousValidTargets},
		{name: "local declaration", edge: unresolvedDiagnosticEdge(basetypes.KindLocal, basetypes.EdgeReads, basetypes.ResolutionUnresolved), wantReason: UnresolvedReasonParserFactMissing},
		{name: "receiver", edge: unresolvedDiagnosticEdge(basetypes.KindMethod, basetypes.EdgeCalls, basetypes.ResolutionUnresolved), wantReason: UnresolvedReasonReceiverTypeMissing, wantProvider: true},
		{name: "argument signature", edge: unresolvedDiagnosticEdge(basetypes.KindFunction, basetypes.EdgeArgOf, basetypes.ResolutionUnresolved), wantReason: UnresolvedReasonCallableSignatureMissing, wantProvider: true},
		{name: "external function", edge: func() *basetypes.Edge {
			edge := unresolvedDiagnosticEdge(basetypes.KindFunction, basetypes.EdgeCalls, basetypes.ResolutionUnresolved)
			edge.TargetModuleClass = basetypes.ModuleDependency
			return edge
		}(), wantReason: UnresolvedReasonExternalDeclarationMissing, wantProvider: true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got := DiagnoseUnresolved(test.edge)
			if got.Reason != test.wantReason || got.NeedsSemanticProvider != test.wantProvider {
				t.Fatalf("DiagnoseUnresolved() = %#v, want reason=%q provider=%t", got, test.wantReason, test.wantProvider)
			}
		})
	}
}

func TestSummarizeUnresolvedDiagnostics(t *testing.T) {
	local := unresolvedDiagnosticEdge(basetypes.KindLocal, basetypes.EdgeReads, basetypes.ResolutionUnresolved)
	local.SourceFile = "local.go"
	external := unresolvedDiagnosticEdge(basetypes.KindFunction, basetypes.EdgeCalls, basetypes.ResolutionUnresolved)
	external.SourceFile = "external.go"
	external.TargetModuleClass = basetypes.ModuleDependency
	resolved := &basetypes.Edge{To: basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "Done", IsResolved: true}.ToNodeID()}
	summary := SummarizeUnresolvedDiagnostics([]*basetypes.Edge{local, external, resolved})
	if summary.Total != 2 || summary.NeedsProvider != 1 || summary.ByReason[UnresolvedReasonParserFactMissing] != 1 || summary.ProviderFiles["external.go"] != 1 {
		t.Fatalf("summary = %#v", summary)
	}
}

func unresolvedDiagnosticEdge(kind basetypes.NodeKind, relation basetypes.EdgeKind, state basetypes.ResolutionState) *basetypes.Edge {
	return &basetypes.Edge{To: basetypes.ToNode{NodeKind: kind, Name: "Target"}.ToNodeID(), Kind: relation, ResolutionState: state}
}
