package indexer

import (
	"testing"

	"github.com/winezer0/parser/basetypes"
)

func TestRewriteCandidateMetadataIDs(t *testing.T) {
	edge := &basetypes.Edge{Meta: map[string]any{
		basetypes.MetaCandidateIDs: []string{"candidate", "unchanged"},
		basetypes.MetaCandidateEvidence: []basetypes.CandidateEvidence{{
			CandidateID: "candidate",
		}},
	}}
	rewriteCandidateMetadataIDs(edge, map[string]string{"candidate": "scoped-candidate"})
	ids := edge.Meta[basetypes.MetaCandidateIDs].([]string)
	if ids[0] != "scoped-candidate" || ids[1] != "unchanged" {
		t.Fatalf("candidate IDs = %#v", ids)
	}
	evidence := edge.Meta[basetypes.MetaCandidateEvidence].([]basetypes.CandidateEvidence)
	if evidence[0].CandidateID != "scoped-candidate" {
		t.Fatalf("candidate evidence = %#v", evidence)
	}
}

func TestRewriteCandidateMetadataIDsAfterJSONRoundTrip(t *testing.T) {
	edge := &basetypes.Edge{Meta: map[string]any{
		basetypes.MetaCandidateEvidence: []any{map[string]any{"candidate_id": "candidate"}},
	}}
	rewriteCandidateMetadataIDs(edge, map[string]string{"candidate": "scoped-candidate"})
	entry := edge.Meta[basetypes.MetaCandidateEvidence].([]any)[0].(map[string]any)
	if entry["candidate_id"] != "scoped-candidate" {
		t.Fatalf("round-tripped candidate evidence = %#v", entry)
	}
}
