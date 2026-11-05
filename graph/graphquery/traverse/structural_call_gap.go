package traverse

import (
	"github.com/winezer0/codeindex/analysiscontract"
	"github.com/winezer0/codeindex/graph/graphquery"
	"github.com/winezer0/parser/basetypes"
)

// structuralCallThroughGaps identifies the call whose argument-to-return semantics are unknown.
func structuralCallThroughGaps(gaps []QueryGap, paths []Path) []QueryGap {
	for _, path := range paths {
		for i := 1; i < len(path.Edges); i++ {
			first, second := path.Edges[i-1], path.Edges[i]
			if !graphquery.StructuralCallThrough(first, second) {
				continue
			}
			if first.Kind != basetypes.EdgeArgOf {
				first, second = second, first
			}
			diagnostic := &basetypes.StageDiagnostic{Code: basetypes.GapOpaqueValueFlow,
				Message:  "call argument-to-return propagation has no semantic evidence",
				FilePath: first.SourceFile, Line: first.Line, Column: first.SourceCol, NodeID: first.To, Symbol: first.To}
			gaps = appendQueryGap(gaps, QueryGap{Code: diagnostic.Code, Scope: analysiscontract.GapScopeQuery,
				From: first.From, To: second.To, BreakpointNodeID: first.To, BoundaryEdge: first, Diagnostic: diagnostic})
		}
	}
	return gaps
}
