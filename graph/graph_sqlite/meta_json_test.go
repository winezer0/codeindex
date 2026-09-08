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
		"parse_errors":             0,
		"position":                 3,
		"line":                     42,
		"coverage_pct":             83.5,
		"response_envelope":        []map[string]any{{"name": "data", "type": "User"}},
		"path_param_names":         []string{"id", "org"},
		"query_params":             []string{"limit"},
		"status_codes":             []string{"200", "404"},
		"churn":                    map[string]any{"commit_count": 12, "age_days": 365, "churn_rate": 2.0, "last_author": "a@b.c"},
		"coverage":                 map[string]any{"num_stmt": 40, "hit": 33},
		"last_authored":            map[string]any{"timestamp": int64(1700000000), "email": "x@y.z"},
		"some_plugin_flag":         "go_linkname",   // Extra tail (string)
		"is_generated":             false,           // Extra tail (bool)
		basetypes.MetaHTTPHost:     "www.baidu.com", // Extra tail (HTTP host)
		basetypes.MetaHTTPExternal: true,            // Extra tail (external HTTP target)
	}
	got := roundTrip(t, node)
	assertType[int](t, got, "complexity", 7)
	assertType[int](t, got, "loop_depth", 2)
	assertType[int](t, got, "parse_errors", 0)
	assertType[int](t, got, "position", 3)
	assertType[int](t, got, "line", 42)
	assertType[float64](t, got, "coverage_pct", 83.5)
	assertType[string](t, got, basetypes.MetaSignature, "func F(x int) error")
	assertType[string](t, got, basetypes.MetaVisibility, basetypes.VisibilityPublic)
	assertType[string](t, got, "some_plugin_flag", "go_linkname")
	assertType[bool](t, got, "is_generated", false)
	assertType[string](t, got, basetypes.MetaHTTPHost, "www.baidu.com")
	assertType[bool](t, got, basetypes.MetaHTTPExternal, true)
	// response_envelope must be []map[string]any, not []any.
	if _, ok := got["response_envelope"].([]map[string]any); !ok {
		t.Errorf("response_envelope: want []map[string]any, got %T", got["response_envelope"])
	}
	// []string keys.
	for _, k := range []string{"path_param_names", "query_params", "status_codes"} {
		if _, ok := got[k].([]string); !ok {
			t.Errorf("%s: want []string, got %T", k, got[k])
		}
	}
	// Nested map children keep exact types.
	churn := got["churn"].(map[string]any)
	assertType[int](t, churn, "commit_count", 12)
	assertType[int](t, churn, "age_days", 365)
	assertType[float64](t, churn, "churn_rate", 2.0) // integral float, nested
	assertType[string](t, churn, "last_author", "a@b.c")
	cov := got["coverage"].(map[string]any)
	assertType[int](t, cov, "num_stmt", 40)
	assertType[int](t, cov, "hit", 33)
	la := got["last_authored"].(map[string]any)
	assertType[int64](t, la, "timestamp", int64(1700000000))
}
func TestEdgeMetaRoundTripExactTypes(t *testing.T) {
	edge := map[string]any{
		"candidate_count":                                2,
		basetypes.MetaCandidateIDs:                       []string{"candidate-a", "candidate-b"},
		basetypes.MetaCandidateEvidence:                  []basetypes.CandidateEvidence{{CandidateID: "candidate-a", MatchType: "method_name_arity"}},
		basetypes.MetaCandidateStatus:                    basetypes.CandidateStatusActive,
		basetypes.MetaCallablePolicyRejectedReasons:      []string{"private_owner_conflict"},
		basetypes.MetaCallablePolicyIndeterminateReasons: []string{"visibility_context_unknown"},
		basetypes.MetaCallablePolicyRejectedCount:        2,
		basetypes.MetaCallablePolicyIndeterminateCount:   1,
		basetypes.MetaArgTypes:                           []string{"string", ""},
		"similarity":                                     0.875,
		"score":                                          1.0, // integral float — must stay float64
		"count":                                          5,
		"clone_tokens":                                   128,
		"synthesized_by":                                 "grpc", // Extra tail
	}
	got := roundTrip(t, edge)
	assertType[int](t, got, "candidate_count", 2)
	assertType[float64](t, got, "similarity", 0.875)
	assertType[float64](t, got, "score", 1.0)
	assertType[int](t, got, "count", 5)
	assertType[int](t, got, "clone_tokens", 128)
	assertType[int](t, got, basetypes.MetaCallablePolicyRejectedCount, 2)
	assertType[int](t, got, basetypes.MetaCallablePolicyIndeterminateCount, 1)
	assertType[string](t, got, "synthesized_by", "grpc")
	assertType[string](t, got, basetypes.MetaCandidateStatus, basetypes.CandidateStatusActive)
	for _, key := range []string{basetypes.MetaCandidateIDs, basetypes.MetaArgTypes, basetypes.MetaCallablePolicyRejectedReasons, basetypes.MetaCallablePolicyIndeterminateReasons} {
		if _, ok := got[key].([]string); !ok {
			t.Errorf("%s: want []string, got %T", key, got[key])
		}
	}
	evidence, ok := got[basetypes.MetaCandidateEvidence].([]any)
	if !ok || len(evidence) != 1 {
		t.Fatalf("candidate evidence = %#v (%T), want one JSON-shaped item", got[basetypes.MetaCandidateEvidence], got[basetypes.MetaCandidateEvidence])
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
