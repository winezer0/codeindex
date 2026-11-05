package indexer_test

import (
	"testing"

	"github.com/winezer0/codeindex/graph/graph_store"
	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/codeindex/indexer"
	"github.com/winezer0/parser/basetypes"
)

// assertRepeatedCallEndpoints checks dataflow uses the structural call decision on both backends.
func assertRepeatedCallEndpoints(t *testing.T, store graph_store.Store, result *indexer.IndexResult) {
	t.Helper()
	edges := graph_testutil.AllEdges(t, t.Context(), store)
	paramOwner := map[string]string{}
	var call *basetypes.Edge
	for _, edge := range edges {
		if edge.Kind == basetypes.EdgeParamOf {
			paramOwner[edge.From] = edge.To
		}
		if edge.Kind == basetypes.EdgeCalls && edge.SourceFile == "repeated_call.py" && edge.Line == 6 {
			if call != nil {
				t.Fatal("duplicate repeated call")
			}
			call = edge
		}
	}
	if call == nil {
		t.Fatal("missing repeated call")
	}
	assertRepeatedCandidates(t, call)
	args, returns, obligations := 0, 0, 0
	for _, edge := range edges {
		if edge.SourceFile != "repeated_call.py" || edge.Line != 6 {
			continue
		}
		switch edge.Kind {
		case basetypes.EdgeArgOf:
			args++
			target := edge.To
			if owner := paramOwner[target]; owner != "" {
				target = owner
			}
			assertRepeatedCandidates(t, edge)
			if basetypes.ToNodeFromID(target).Name != "choose" || edge.SourceCol != 14 || edge.Meta[basetypes.MetaCallerCallable] != call.From || edge.Meta[basetypes.MetaArgIndex] != 1 || edge.Meta[basetypes.MetaCallSiteID] != call.Meta[basetypes.MetaCallSiteID] {
				t.Errorf("argument target=%q call=%q owner=%v/%q states=%v/%v counts=%v/%v", target, call.To, edge.Meta[basetypes.MetaCallerCallable], call.From, edge.ResolutionState, call.ResolutionState, edge.Meta[basetypes.MetaCandidateCount], call.Meta[basetypes.MetaCandidateCount])
			}
		case basetypes.EdgeReturnsTo:
			if edge.From == call.From && edge.Meta[basetypes.MetaValueAssumption] == basetypes.ValueAssumptionOpaqueCall {
				obligations++
				if edge.SourceCol != 14 || basetypes.ToNodeFromID(edge.To).Name != "output" ||
					edge.Meta[basetypes.MetaValueProof] != basetypes.ValueProofCandidate || edge.Meta[basetypes.MetaReturnsToCall] != true ||
					edge.Meta[basetypes.MetaCallSiteID] != call.Meta[basetypes.MetaCallSiteID] {
					t.Errorf("opaque result obligation mismatch: %+v", edge)
				}
				continue
			}
			returns++
			if edge.From != call.To || edge.SourceCol != 14 || basetypes.ToNodeFromID(edge.To).Name != "output" {
				t.Errorf("return mismatch: %+v", edge)
			}
		}
	}
	pending := 0
	for _, fact := range result.UnresolvedDataflowEvidence {
		if fact.Kind != basetypes.EdgeReturnsTo || fact.SourceFile != "repeated_call.py" || fact.Line != 6 {
			continue
		}
		pending++
		if fact.SourceKey != call.To || basetypes.ToNodeFromID(fact.TargetID).Name != "output" {
			t.Errorf("pending return mismatch: %+v call=%+v", fact, call)
		}
	}
	if args != 1 || returns+pending != 1 {
		t.Errorf("args=%d returns=%d pending=%d", args, returns, pending)
	}
	if returns != 0 || pending != 1 {
		t.Errorf("ambiguous return must remain pending: returns=%d pending=%d", returns, pending)
	}
	owner, err := graph_store.ReadNodeStrict(t.Context(), store, call.From)
	if err != nil {
		t.Fatal(err)
	}
	wantObligations := 0
	if owner != nil && owner.Meta[basetypes.MetaConservativeValueFlow] == true {
		wantObligations = 1
	}
	if obligations != wantObligations {
		t.Errorf("opaque obligations=%d want=%d", obligations, wantObligations)
	}
}

// assertRepeatedCandidates requires both compatible definitions without selecting either as authoritative.
func assertRepeatedCandidates(t *testing.T, edge *basetypes.Edge) {
	t.Helper()
	if basetypes.ToNodeFromID(edge.To).IsResolved {
		t.Fatalf("unexpected resolved candidate: %+v", edge)
	}
	candidates, err := basetypes.DecodeCandidateEvidence(edge.Meta[basetypes.MetaCandidateEvidence])
	if err != nil {
		t.Fatal(err)
	}
	seen := map[int]int{}
	for _, candidate := range candidates {
		node := basetypes.ToNodeFromID(candidate.CandidateID)
		if node.Name != "choose" || node.FilePath != "repeated_call.py" || node.StartCol != 5 {
			t.Errorf("unexpected candidate: %+v", node)
		}
		seen[node.StartLine]++
	}
	if len(candidates) != 2 || seen[2] != 1 || seen[4] != 1 {
		t.Errorf("candidates=%v", candidates)
	}
}
