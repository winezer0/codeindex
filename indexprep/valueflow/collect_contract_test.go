package valueflow

import (
	"testing"

	"github.com/winezer0/codeindex/graph/enrichment"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graphquery"
	"github.com/winezer0/parser/basetypes"
)

// collectContractFacts runs migrated producer invariants against actual native Memory reads.
func collectContractFacts(t *testing.T, edges []*basetypes.Edge, candidates []enrichment.FullValueFlowCandidate) *graphquery.EnrichedFactSet {
	t.Helper()
	store := graph_memory.New()
	if err := store.AddBatchContext(t.Context(), nil, edges); err != nil {
		t.Fatal(err)
	}
	facts, err := Collect(t.Context(), store, candidates)
	if err != nil {
		t.Fatal(err)
	}
	return facts
}

// TestNativeValueFlowBindingMetadata preserves parser facts without an intermediate edge DTO.
func TestNativeValueFlowBindingMetadata(t *testing.T) {
	facts := collectContractFacts(t, []*basetypes.Edge{{From: "value", To: "sink", Kind: basetypes.EdgeArgOf, Meta: map[string]any{
		basetypes.MetaArgIndex: 1, basetypes.MetaCallSiteID: "call-1", basetypes.MetaOccurrenceID: "occ-1", basetypes.MetaCallerCallable: "handler",
		basetypes.MetaSemanticCategory: "query_get", basetypes.MetaMemoryLocation: "handler.host", basetypes.MetaFieldPath: "query.host",
	}}}, []enrichment.FullValueFlowCandidate{{FilePath: "main.go", FunctionID: "handler"}})
	if len(facts.Edges) != 1 {
		t.Fatalf("edges=%+v", facts.Edges)
	}
	fact := basetypes.DataflowFactFromEdge(facts.Edges[0])
	if !fact.HasArgIndex || fact.ArgIndex != 1 || fact.CallSiteID != "call-1" || fact.OccurrenceID != "occ-1" || fact.CallerCallable != "handler" {
		t.Fatalf("binding=%+v", fact)
	}
	if facts.Edges[0].Meta[basetypes.MetaMemoryLocation] != "handler.host" || facts.Edges[0].Meta[basetypes.MetaFieldPath] != "query.host" {
		t.Fatalf("metadata=%v", facts.Edges[0].Meta)
	}
}

// TestNativeValueFlowStableCallableIdentity tolerates arity enrichment while retaining declaration identity.
func TestNativeValueFlowStableCallableIdentity(t *testing.T) {
	candidateArity, parserArity := basetypes.ExactArity(1), basetypes.ExactArity(2)
	declaration := basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "handler", FilePath: "main.go", StartLine: 10, StartCol: 1, PkgName: "app", ScopeID: "scope", Language: basetypes.LanguageGo, ArgCount: &candidateArity, IsResolved: true}
	candidateID := declaration.ToNodeID()
	declaration.ArgCount = &parserArity
	parserID := declaration.ToNodeID()
	facts := collectContractFacts(t, []*basetypes.Edge{{From: "source", To: "result", Kind: basetypes.EdgeValueFlow, SourceFile: "main.go", Meta: map[string]any{basetypes.MetaCallerCallable: parserID}}}, []enrichment.FullValueFlowCandidate{{FilePath: "main.go", FunctionID: candidateID, Language: "go"}})
	if len(facts.Edges) != 1 || len(facts.GapCodes) != 0 {
		t.Fatalf("stable facts=%+v", facts)
	}
}

// TestNativeValueFlowCandidateScope retains all prior positive and negative scope boundaries.
func TestNativeValueFlowCandidateScope(t *testing.T) {
	for _, tc := range []struct {
		name, file, caller string
		candidate          enrichment.FullValueFlowCandidate
		edges              int
		gap                string
		marked             bool
	}{
		{name: "exact_owner", caller: "handler", candidate: enrichment.FullValueFlowCandidate{FunctionID: "handler"}, edges: 1},
		{name: "different_owner", caller: "other", candidate: enrichment.FullValueFlowCandidate{FunctionID: "handler"}},
		{name: "unbound_other_file", file: "other.go", candidate: enrichment.FullValueFlowCandidate{FunctionID: "handler", FilePath: "main.go"}},
		{name: "selected_file_owner", file: "main.go", caller: "handler", candidate: enrichment.FullValueFlowCandidate{FilePath: "main.go"}, edges: 1},
		{name: "other_file_owner", file: "other.go", caller: "handler", candidate: enrichment.FullValueFlowCandidate{FilePath: "main.go"}},
		{name: "unbound_outside_scope", candidate: enrichment.FullValueFlowCandidate{FunctionID: "handler"}, gap: graphquery.GapCandidateScopeUnresolved},
		{name: "same_file_unbound", file: "main.go", candidate: enrichment.FullValueFlowCandidate{FunctionID: "handler", FilePath: "main.go"}, edges: 1, gap: graphquery.GapCallerMissing, marked: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			facts := collectContractFacts(t, []*basetypes.Edge{{From: "in", To: "sink", Kind: basetypes.EdgeValueFlow, SourceFile: tc.file, Meta: map[string]any{basetypes.MetaCallerCallable: tc.caller}}}, []enrichment.FullValueFlowCandidate{tc.candidate})
			if len(facts.Edges) != tc.edges {
				t.Fatalf("edges=%+v", facts.Edges)
			}
			if tc.gap == "" {
				if len(facts.GapCodes) != 0 {
					t.Fatalf("gaps=%v", facts.GapCodes)
				}
			} else if len(facts.GapCodes) != 1 || facts.GapCodes[0] != tc.gap {
				t.Fatalf("gaps=%v", facts.GapCodes)
			}
			if tc.marked && facts.Edges[0].Meta[basetypes.MetaCandidate] != true {
				t.Fatal("ambiguous same-file evidence was promoted")
			}
		})
	}
}
