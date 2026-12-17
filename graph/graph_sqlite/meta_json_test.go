package graph_sqlite

import (
	"testing"

	"github.com/winezer0/parser/basetypes"
)

// roundTrip encodes Meta to JSON and decodes it back, the persist->reload
// path every reader sees after a daemon restart / store hydration.
func roundTrip(t *testing.T, in map[string]any) map[string]any {
	t.Helper()
	b, err := encodeMeta(in)
	if err != nil {
		t.Fatalf("encodeMeta: %v", err)
	}
	if !isJSONObject(b) {
		t.Fatalf("encodeMeta did not produce a JSON object: %q", b)
	}
	out, err := decodeMeta(b)
	if err != nil {
		t.Fatalf("decodeMeta: %v", err)
	}
	return out
}

// TestMetaRoundTripExactTypes is a fidelity canary: every key read through a raw type
// assertion in the audit must survive the JSON round-trip with its exact Go type, otherwise
// the corresponding reader silently corrupts.
func TestMetaRoundTripExactTypes(t *testing.T) {
	node := map[string]any{
		basetypes.MetaSignature:    "func F(x int) error",
		basetypes.MetaVisibility:   basetypes.VisibilityPublic,
		basetypes.MetaDoc:          "F does a thing.",
		"complexity":               7,
		"loop_depth":               2,
		"position":                 3,
		"line":                     42,
		"some_plugin_flag":         "go_linkname",   // Extra tail (string)
		"is_generated":             false,           // Extra tail (bool)
		basetypes.MetaHTTPHost:     "www.baidu.com", // Extra tail (HTTP host)
		basetypes.MetaHTTPExternal: true,            // Extra tail (external HTTP target)
	}
	got := roundTrip(t, node)
	assertType[int](t, got, "complexity", 7)
	assertType[int](t, got, "loop_depth", 2)
	assertType[int](t, got, "position", 3)
	assertType[int](t, got, "line", 42)
	assertType[string](t, got, basetypes.MetaSignature, "func F(x int) error")
	assertType[string](t, got, basetypes.MetaVisibility, basetypes.VisibilityPublic)
	assertType[string](t, got, "some_plugin_flag", "go_linkname")
	assertType[bool](t, got, "is_generated", false)
	assertType[string](t, got, basetypes.MetaHTTPHost, "www.baidu.com")
	assertType[bool](t, got, basetypes.MetaHTTPExternal, true)
}
func TestEdgeMetaRoundTripExactTypes(t *testing.T) {
	edge := map[string]any{
		"candidate_count":                                2,
		basetypes.MetaCandidateEvidence:                  []basetypes.CandidateEvidence{{CandidateID: "candidate-a", Supports: []basetypes.CandidateSupport{{MatchType: basetypes.CandidateMatchMethodNameArity, Reason: "test"}}}},
		basetypes.MetaCandidateExclusions:                []basetypes.CandidateExclusion{{CandidateID: "candidate-b", Evidence: basetypes.EvidenceTypeInference, Reason: basetypes.CandidateExclusionArityConflict}},
		basetypes.MetaResolutionSupports:                 []basetypes.CandidateSupport{{MatchType: basetypes.CandidateMatchMethodNameArity, Reason: "confirmed"}},
		basetypes.MetaCandidateStatus:                    basetypes.CandidateStatusActive,
		basetypes.MetaCallablePolicyRejectedReasons:      []string{"private_owner_conflict"},
		basetypes.MetaCallablePolicyIndeterminateReasons: []string{"visibility_context_unknown"},
		basetypes.MetaCallablePolicyRejectedCount:        2,
		basetypes.MetaCallablePolicyIndeterminateCount:   1,
		basetypes.MetaArgTypes:                           []string{"string", ""},
		"synthesized_by":                                 "grpc", // Extra tail
	}
	got := roundTrip(t, edge)
	assertType[int](t, got, "candidate_count", 2)
	assertType[int](t, got, basetypes.MetaCallablePolicyRejectedCount, 2)
	assertType[int](t, got, basetypes.MetaCallablePolicyIndeterminateCount, 1)
	assertType[string](t, got, "synthesized_by", "grpc")
	assertType[string](t, got, basetypes.MetaCandidateStatus, basetypes.CandidateStatusActive)
	for _, key := range []string{basetypes.MetaArgTypes, basetypes.MetaCallablePolicyRejectedReasons, basetypes.MetaCallablePolicyIndeterminateReasons} {
		if _, ok := got[key].([]string); !ok {
			t.Errorf("%s: want []string, got %T", key, got[key])
		}
	}
	evidence, ok := got[basetypes.MetaCandidateEvidence].([]basetypes.CandidateEvidence)
	if !ok || len(evidence) != 1 {
		t.Fatalf("candidate evidence = %#v (%T), want one typed item", got[basetypes.MetaCandidateEvidence], got[basetypes.MetaCandidateEvidence])
	}
	if exclusions, err := basetypes.DecodeCandidateExclusions(got[basetypes.MetaCandidateExclusions]); err != nil || len(exclusions) != 1 {
		t.Fatalf("candidate exclusions = %#v, err = %v", exclusions, err)
	}
	if supports, err := basetypes.DecodeResolutionSupports(got[basetypes.MetaResolutionSupports]); err != nil || len(supports) != 1 {
		t.Fatalf("resolution supports = %#v, err = %v", supports, err)
	}
}
func TestDecodeRejectsNonJSONMeta(t *testing.T) {
	if _, err := decodeMeta([]byte{0x03, 0x10, 0x00}); err == nil {
		t.Fatal("decodeMeta accepted a non-JSON metadata blob")
	}
}
func TestEncodeMetaEmpty(t *testing.T) {
	b, err := encodeMeta(nil)
	if err != nil || b != nil {
		t.Fatalf("encodeMeta(nil) = %q, %v; want nil, nil", b, err)
	}
	b, err = encodeMeta(map[string]any{})
	if err != nil || b != nil {
		t.Fatalf("encodeMeta(empty) = %q, %v; want nil, nil", b, err)
	}
	m, err := decodeMeta(nil)
	if err != nil || m != nil {
		t.Fatalf("decodeMeta(nil) = %v, %v; want nil, nil", m, err)
	}
}
func assertType[T comparable](t *testing.T, m map[string]any, key string, want T) {
	t.Helper()
	v, ok := m[key]
	if !ok {
		t.Errorf("%s: missing from decoded map", key)
		return
	}
	got, ok := v.(T)
	if !ok {
		t.Errorf("%s: want type %T, got %T (value %v)", key, want, v, v)
		return
	}
	if got != want {
		t.Errorf("%s: want %v, got %v", key, want, got)
	}
}

// TestFrozenCandidateExclusionsWire retains the existing JSON and reopen type.
func TestFrozenCandidateExclusionsWire(t *testing.T) {
	values := []basetypes.CandidateExclusion{{CandidateID: "candidate", Evidence: basetypes.EvidenceTypeInference, Reason: basetypes.CandidateExclusionArityConflict}}
	frozen, err := basetypes.FreezeCandidateExclusions(values)
	if err != nil {
		t.Fatal(err)
	}
	meta := map[string]any{basetypes.MetaCandidateExclusions: frozen}
	before, err := encodeMeta(meta)
	if err != nil {
		t.Fatal(err)
	}
	wire := roundTrip(t, meta)
	after, err := encodeMeta(wire)
	if err != nil {
		t.Fatal(err)
	}
	if string(before) != string(after) {
		t.Fatalf("wire changed: %s != %s", before, after)
	}
	got, err := basetypes.DecodeCandidateExclusions(wire[basetypes.MetaCandidateExclusions])
	if err != nil || len(got) != 1 || got[0] != values[0] {
		t.Fatalf("reopened exclusions = %+v, err=%v", got, err)
	}
}
