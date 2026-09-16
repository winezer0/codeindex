package graphboundary

import (
	"testing"

	"github.com/winezer0/parser/basetypes"
)

func TestRewriteCandidateMetadataIDs(t *testing.T) {
	edge := &basetypes.Edge{Meta: map[string]any{
		basetypes.MetaCandidateEvidence: []basetypes.CandidateEvidence{{
			CandidateID: "candidate", Supports: []basetypes.CandidateSupport{{MatchType: basetypes.CandidateMatchName, Reason: "test"}},
		}, {CandidateID: "unchanged", Supports: []basetypes.CandidateSupport{{MatchType: basetypes.CandidateMatchName, Reason: "test"}}}},
	}}
	RewriteCandidateMetadataIDs(edge, map[string]string{"candidate": "scoped-candidate"})
	evidence := edge.Meta[basetypes.MetaCandidateEvidence].([]basetypes.CandidateEvidence)
	if evidence[0].CandidateID != "scoped-candidate" {
		t.Fatalf("candidate evidence = %#v", evidence)
	}
}

func TestRewriteCandidateMetadataIDsAfterJSONRoundTrip(t *testing.T) {
	edge := &basetypes.Edge{Meta: map[string]any{
		basetypes.MetaCandidateEvidence: []any{map[string]any{"candidate_id": "candidate", "supports": []any{map[string]any{"match_type": basetypes.CandidateMatchName, "reason": "test"}}}},
	}}
	RewriteCandidateMetadataIDs(edge, map[string]string{"candidate": "scoped-candidate"})
	entry := edge.Meta[basetypes.MetaCandidateEvidence].([]any)[0].(map[string]any)
	if entry["candidate_id"] != "scoped-candidate" {
		t.Fatalf("round-tripped candidate evidence = %#v", entry)
	}
}
