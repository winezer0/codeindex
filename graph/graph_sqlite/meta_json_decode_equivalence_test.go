package graph_sqlite

import (
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/winezer0/parser/basetypes"
)

// decodeMetaBeforeDirectUnmarshal freezes the wrapper used before H11. The
// custom DTO decoder remains shared because H11 changes only its caller.
func decodeMetaBeforeDirectUnmarshal(blob []byte) (map[string]any, error) {
	if len(blob) == 0 {
		return nil, nil
	}
	if !isJSONObject(blob) {
		return nil, fmt.Errorf("meta blob is not a JSON object")
	}
	var wire metaWire
	if err := json.Unmarshal(blob, &wire); err != nil {
		return nil, err
	}
	return wire.toMap(), nil
}

// metaDecodeEquivalenceInputs covers valid metadata and malformed persisted input.
func metaDecodeEquivalenceInputs() map[string][]byte {
	return map[string][]byte{
		"nil":                    nil,
		"empty":                  {},
		"whitespace_only":        []byte(" \r\n\t"),
		"empty_object":           []byte(`{}`),
		"leading_whitespace":     []byte(" \r\n\t{\"complexity\":7,\"custom\":true}\r\n"),
		"trailing_whitespace":    []byte("{\"custom\":1}\t\n "),
		"top_level_null":         []byte(`null`),
		"top_level_array":        []byte(`[]`),
		"top_level_string":       []byte(`"object"`),
		"truncated":              []byte(`{"custom":`),
		"malformed_escape":       []byte(`{"custom":"\q"}`),
		"leading_malformed":      []byte(" \r\n{\"custom\":}"),
		"second_value":           []byte(`{"custom":1} {}`),
		"trailing_garbage":       []byte(`{"custom":1}garbage`),
		"null_fields":            []byte(`{"signature":null,"complexity":null,"candidate_evidence":null,"contract_meta":null,"custom":null}`),
		"case_insensitive_known": []byte(`{"SIGNATURE":"F()","Complexity":7,"CANDIDATE_COUNT":2,"custom":true}`),
		"duplicate_fields":       []byte(`{"complexity":1,"complexity":3,"custom":{"x":1},"custom":{"x":4}}`),
		"duplicate_casing":       []byte(`{"complexity":1,"Complexity":3,"COMPLEXITY":5}`),
		"duplicate_null":         []byte(`{"signature":"F()","signature":null,"candidate_count":2,"candidate_count":null}`),
		"wrong_string":           []byte(`{"signature":3}`),
		"wrong_integer":          []byte(`{"complexity":1.5}`),
		"integer_overflow":       []byte(`{"complexity":9223372036854775808}`),
		"wrong_nested_map":       []byte(`{"contract_meta":[]}`),
		"contract_meta_overflow": []byte(`{"contract_meta":{"huge":1e1000}}`),
		"wrong_typed_array":      []byte(`{"candidate_evidence":{}}`),
		"wrong_nested_scalar":    []byte(`{"candidate_evidence":[{"candidate_id":7}]}`),
		"leading_type_error":     []byte(" \t\r\n{\"complexity\":\"invalid\"}"),
		"type_error_then_syntax": []byte(`{"complexity":"invalid","custom":}`),
		"exact_extra_integer":    []byte(`{"extra_integer":9007199254740993,"negative":-9007199254740993,"fraction":1.25,"exponent":1e3,"large":1e100}`),
		"numeric_edges":          []byte(`{"min":-9223372036854775808,"max":9223372036854775807,"overflow":9223372036854775808,"negative_zero":-0}`),
		"nested_extra":           []byte(`{"custom":{"n":9007199254740993,"items":[1,2.5,{"methods":["A",null,7,"B"]}]},"arg_names":["x",null,7,"y"]}`),
		"nested_contract":        []byte(`{"contract_meta":{"line":42,"nested":{"count":3},"items":[1,2.5]},"candidate_count":2}`),
		"invalid_utf8":           {'{', '"', 'x', '"', ':', '"', 0xff, '"', '}'},
	}
}

// assertMetaDecodeEquivalent compares decoded types and complete error details.
func assertMetaDecodeEquivalent(t *testing.T, input []byte) {
	t.Helper()
	want, wantErr := decodeMetaBeforeDirectUnmarshal(input)
	got, gotErr := decodeMeta(input)
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("decoded metadata differs for %q:\n got: %#v\nwant: %#v", input, got, want)
	}
	// Deep equality includes SyntaxError and UnmarshalTypeError offsets, field
	// names, and concrete error types, in addition to the displayed message.
	if !reflect.DeepEqual(gotErr, wantErr) {
		t.Fatalf("decode error differs for %q:\n got: %#v (%T)\nwant: %#v (%T)", input, gotErr, gotErr, wantErr, wantErr)
	}
}

// TestDecodeMetaDirectUnmarshalEquivalent preserves the previous wrapper contract.
func TestDecodeMetaDirectUnmarshalEquivalent(t *testing.T) {
	for name, input := range metaDecodeEquivalenceInputs() {
		t.Run(name, func(t *testing.T) {
			assertMetaDecodeEquivalent(t, input)
		})
	}
}

func TestDecodeMetaForAuditPreservesStrictValidation(t *testing.T) {
	for name, input := range metaDecodeEquivalenceInputs() {
		t.Run(name, func(t *testing.T) {
			_, fullErr := decodeMeta(input)
			_, auditErr := decodeMetaForAudit(input)
			if (fullErr == nil) != (auditErr == nil) {
				t.Fatalf("audit validation error = %v, full decode error = %v", auditErr, fullErr)
			}
		})
	}
}

func TestDecodeMetaForAuditCapturesOnlyAuditFields(t *testing.T) {
	got, err := decodeMetaForAudit([]byte(`{"version":"v1","query_candidate_branch":true,"value_flow_diagnostics":null,"large":[1,{"nested":true}]}`))
	if err != nil {
		t.Fatal(err)
	}
	want := auditMetaSummary{version: "v1", hasValueFlowDiagnostics: true, queryCandidateBranch: true}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("audit metadata summary = %#v, want %#v", got, want)
	}
	got, err = decodeMetaForAudit([]byte(`{"version":"v1","version":null,"query_candidate_branch":true,"query_candidate_branch":false,"VALUE_FLOW_DIAGNOSTICS":null}`))
	if err != nil {
		t.Fatal(err)
	}
	want = auditMetaSummary{}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("duplicate/case-sensitive audit metadata summary = %#v, want %#v", got, want)
	}
}

// TestDecodeMetaDirectUnmarshalNestedTypedValues preserves nested DTOs and exact integers.
func TestDecodeMetaDirectUnmarshalNestedTypedValues(t *testing.T) {
	input := map[string]any{
		basetypes.MetaCandidateEvidence: []basetypes.CandidateEvidence{{
			CandidateID: "candidate-a",
			Supports:    []basetypes.CandidateSupport{{MatchType: basetypes.CandidateMatchMethodNameArity, Reason: "arity matches"}},
		}},
		basetypes.MetaCandidateExclusions: []basetypes.CandidateExclusion{{
			CandidateID: "candidate-b", Evidence: basetypes.EvidenceTypeInference, Reason: basetypes.CandidateExclusionArityConflict,
		}},
		basetypes.MetaResolutionSupports: []basetypes.CandidateSupport{{MatchType: basetypes.CandidateMatchMethodNameArity, Reason: "confirmed"}},
		basetypes.MetaArgTypes:           []string{"string", ""},
		"exact_integer":                  int64(9007199254740993),
	}
	blob, err := json.Marshal(input)
	if err != nil {
		t.Fatal(err)
	}
	assertMetaDecodeEquivalent(t, blob)
	got, err := decodeMeta(blob)
	if err != nil {
		t.Fatal(err)
	}
	assertType[int](t, got, "exact_integer", 9007199254740993)
	if !reflect.DeepEqual(got[basetypes.MetaCandidateEvidence], input[basetypes.MetaCandidateEvidence]) {
		t.Fatalf("candidate evidence lost its typed nested values: %#v", got[basetypes.MetaCandidateEvidence])
	}
}

// FuzzDecodeMetaDirectUnmarshalEquivalent checks arbitrary blobs against the prior wrapper.
func FuzzDecodeMetaDirectUnmarshalEquivalent(f *testing.F) {
	for _, input := range metaDecodeEquivalenceInputs() {
		f.Add(input)
	}
	f.Fuzz(func(t *testing.T, input []byte) {
		if len(input) > 1<<20 {
			t.Skip()
		}
		assertMetaDecodeEquivalent(t, input)
	})
}

var benchmarkDecodedMeta map[string]any

// BenchmarkDecodeMetaDirectUnmarshal measures small metadata and large diagnostic arrays.
func BenchmarkDecodeMetaDirectUnmarshal(b *testing.B) {
	fixtures := []struct {
		name string
		blob []byte
	}{
		{"small_node", []byte(`{"complexity":3,"loop_depth":1,"language":"go","scope_id":"scope-a","methods":["A","B"]}`)},
		{"candidate_edge", []byte(`{"candidate_count":1,"candidate_evidence":[{"candidate_id":"candidate-a","supports":[{"match_type":"method_name_arity","reason":"arity matches"}]}],"resolution_state":"candidate","scope_id":"scope-a"}`)},
		{"node_diagnostics_80KiB", benchmarkDiagnosticMeta(b, 80<<10)},
		{"node_diagnostics_850KiB", benchmarkDiagnosticMeta(b, 850<<10)},
	}
	for _, fixture := range fixtures {
		b.Run(fixture.name, func(b *testing.B) {
			b.Run("before", func(b *testing.B) { benchmarkMetaDecoder(b, fixture.blob, decodeMetaBeforeDirectUnmarshal) })
			b.Run("current", func(b *testing.B) { benchmarkMetaDecoder(b, fixture.blob, decodeMeta) })
		})
	}
}

// benchmarkMetaDecoder measures decoding while retaining the returned metadata.
func benchmarkMetaDecoder(b *testing.B, blob []byte, decode func([]byte) (map[string]any, error)) {
	b.Helper()
	b.ReportAllocs()
	b.SetBytes(int64(len(blob)))
	for b.Loop() {
		value, err := decode(blob)
		if err != nil {
			b.Fatal(err)
		}
		benchmarkDecodedMeta = value
	}
}

// benchmarkDiagnosticMeta builds diagnostic metadata near the requested byte size.
func benchmarkDiagnosticMeta(b *testing.B, targetBytes int) []byte {
	b.Helper()
	// The accepted O5 graph stores large arrays of diagnostics in node Meta.
	// Use synthetic identity-shaped text alongside locations and numeric counts.
	// The fixture measures JSON decoding and does not validate or persist IDs.
	identityText := "NODE::[local]::[value]::[models/handler.go]::[89]::[9]::[ScopeID:scope-a]::[Language:go]"
	diagnostic := map[string]any{
		"node_id": strings.Repeat(identityText, 3), "symbol": strings.Repeat(identityText, 2),
		"code": "value_definition_missing", "file_path": "models/handler.go", "line": 89, "column": 9, "count": 1,
	}
	entry, err := json.Marshal(diagnostic)
	if err != nil {
		b.Fatal(err)
	}
	diagnostics := make([]map[string]any, targetBytes/(len(entry)+1)+1)
	for i := range diagnostics {
		diagnostics[i] = diagnostic
	}
	blob, err := json.Marshal(map[string]any{"value_flow_diagnostics": diagnostics, "scope_id": "scope-a", "complexity": 3})
	if err != nil {
		b.Fatal(err)
	}
	return blob
}
