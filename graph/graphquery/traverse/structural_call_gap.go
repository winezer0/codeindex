package traverse

import (
	"github.com/winezer0/codeindex/analysiscontract"
	"github.com/winezer0/codeindex/graph/graphquery"
	"github.com/winezer0/parser/basetypes"
)

// structuralCallThroughGaps identifies the call whose argument-to-return semantics are unknown.
func structuralCallThroughGaps(gaps []QueryGap, paths []Path) []QueryGap {
	collection := queryGapCollection{values: gaps}
	for _, path := range paths {
		for i := 1; i < len(path.Edges); i++ {
			first, second := path.Edges[i-1], path.Edges[i]
			if !graphquery.StructuralCallThrough(first, second) {
				continue
			}
			if first.Kind != basetypes.EdgeArgOf {
				first, second = second, first
			}
			if hasVerifiedModelCallThrough(paths, first, second) {
				continue
			}
			diagnostic := &basetypes.StageDiagnostic{Code: basetypes.GapOpaqueValueFlow,
				Message:  "call argument-to-return propagation has no semantic evidence",
				FilePath: first.SourceFile, Line: first.Line, Column: first.SourceCol, NodeID: first.To, Symbol: first.To}
			collection.add(QueryGap{Code: diagnostic.Code, Scope: analysiscontract.GapScopeQuery,
				From: first.From, To: second.To, BreakpointNodeID: first.To, BoundaryEdge: first, Diagnostic: diagnostic})
		}
	}
	return collection.values
}

// hasVerifiedModelCallThrough suppresses structural uncertainty only when the same
// call occurrence also has a verified, catalog-modeled value-flow edge.
func hasVerifiedModelCallThrough(paths []Path, argument, result *basetypes.Edge) bool {
	argumentFact := basetypes.DataflowFactFromEdge(argument)
	resultFact := basetypes.DataflowFactFromEdge(result)
	if argumentFact.CallSiteID == "" || argumentFact.OccurrenceID == "" || argumentFact.CallerCallable == "" ||
		argumentFact.CallSiteID != resultFact.CallSiteID || argumentFact.OccurrenceID != resultFact.OccurrenceID || argumentFact.CallerCallable != resultFact.CallerCallable {
		return false
	}
	for _, path := range paths {
		for _, edge := range path.Edges {
			if edge == nil || edge.Kind != basetypes.EdgeValueFlow || edge.From != argument.From || edge.To != result.To || edge.Meta == nil {
				continue
			}
			fact := basetypes.DataflowFactFromEdge(edge)
			if fact.CallSiteID != argumentFact.CallSiteID || fact.OccurrenceID != argumentFact.OccurrenceID || fact.CallerCallable != argumentFact.CallerCallable {
				continue
			}
			model, _ := edge.Meta[basetypes.MetaContentModel].(string)
			if model != "" && edge.Meta[basetypes.MetaValueProof] == basetypes.ValueProofVerified {
				return true
			}
		}
	}
	return false
}
