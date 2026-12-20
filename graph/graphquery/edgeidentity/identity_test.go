package edgeidentity

import (
	"encoding/json"
	"math"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/parser/basetypes"
)

// TestEnvironmentRootsDoNotChangeEvidenceIdentity preserves all other metadata.
func TestEnvironmentRootsDoNotChangeEvidenceIdentity(t *testing.T) {
	a := map[string]any{basetypes.MetaWorkspaceRoot: "/sessions/one", basetypes.MetaModuleRoot: "/sessions/one/module", "call_line": 12, "slot": 0, "unknown_fact": "retain"}
	b := map[string]any{basetypes.MetaWorkspaceRoot: "/sessions/two", basetypes.MetaModuleRoot: "/sessions/two/module", "call_line": 12, "slot": 0, "unknown_fact": "retain"}
	first, err := Metadata(a, false)
	require.NoError(t, err)
	second, err := Metadata(b, false)
	require.NoError(t, err)
	require.Equal(t, first, second)
	raw, err := json.Marshal(b)
	require.NoError(t, err)
	var restored map[string]any
	require.NoError(t, json.Unmarshal(raw, &restored))
	third, err := Metadata(restored, false)
	require.NoError(t, err)
	require.Equal(t, first, third)
	b["slot"] = 1
	changed, err := Metadata(b, false)
	require.NoError(t, err)
	require.NotEqual(t, first, changed)
	b[basetypes.MetaWorkspaceRoot] = 42
	_, err = Metadata(b, false)
	require.Error(t, err)
	require.Equal(t, "/sessions/one", a[basetypes.MetaWorkspaceRoot])
}

// TestMetadataContract separates diagnostics, invocation coverage, and unknown semantic facts.
func TestMetadataContract(t *testing.T) {
	for _, tt := range []struct {
		name string
		meta map[string]any
		call bool
		want string
	}{
		{"empty", nil, false, ""},
		{"reason", map[string]any{basetypes.MetaResolverReason: strings.Repeat("explanation", 100)}, false, ""},
		{"provider", map[string]any{basetypes.MetaSemanticSource: "one", basetypes.MetaSemanticSources: []any{"one", "two"}}, false, ""},
		{"support", map[string]any{MetaResolverReasons: []string{"a", "b"}}, false, ""},
		{"unknown", map[string]any{"future_binding": "x"}, true, `{"future_binding":"x"}`},
		{"slot", map[string]any{basetypes.MetaArgIndex: 2}, true, `{"arg_index":2}`},
		{"callsite", map[string]any{basetypes.MetaCallSiteID: "site", basetypes.MetaOccurrenceOrdinal: float64(0)}, true, ""},
		{"exact_callsite", map[string]any{basetypes.MetaCallSiteID: "site"}, false, `{"call_site_id":"site"}`},
		{"unknown_ordinal", map[string]any{basetypes.MetaOccurrenceOrdinal: "unproven"}, true, `{"occurrence_ordinal":"unproven"}`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			key, err := Metadata(tt.meta, tt.call)
			require.NoError(t, err)
			require.Equal(t, tt.want, key)
		})
	}
	cycle := map[string]any{}
	cycle["self"] = cycle
	for _, meta := range []map[string]any{
		{"bad": make(chan int)}, {"bad": math.NaN()}, cycle, {basetypes.MetaResolverReason: 3},
		{basetypes.MetaResolverReason: make(chan int)}, {basetypes.MetaCallSiteID: make(chan int)},
	} {
		_, err := Metadata(meta, true)
		require.ErrorIs(t, err, ErrInvalidMetadata)
	}
}

// TestEdgeIdentityRoundTrip preserves bindings across memory and JSON representations.
func TestEdgeIdentityRoundTrip(t *testing.T) {
	edge := &basetypes.Edge{From: "a", To: "b", Kind: basetypes.EdgeCalls, Line: 2, SourceCol: 3,
		Origin: basetypes.OriginASTInferred, Meta: map[string]any{
			basetypes.MetaCandidateEvidence:    []basetypes.CandidateEvidence{{CandidateID: "target", Supports: []basetypes.CandidateSupport{{MatchType: basetypes.CandidateMatchName, Reason: "matched"}}}},
			basetypes.MetaQueryCandidateBranch: true,
		}}
	encoded, err := json.Marshal(edge)
	require.NoError(t, err)
	var restored basetypes.Edge
	require.NoError(t, json.Unmarshal(encoded, &restored))
	for _, coverage := range []bool{false, true} {
		before, err := Edge(edge, coverage)
		require.NoError(t, err)
		after, err := Edge(&restored, coverage)
		require.NoError(t, err)
		require.Equal(t, before, after)
	}
	first, err := Edge(edge, false)
	require.NoError(t, err)
	restored.SourceCol = 8
	second, err := Edge(&restored, false)
	require.NoError(t, err)
	require.NotEqual(t, first, second)
	first, err = Edge(edge, true)
	require.NoError(t, err)
	second, err = Edge(&restored, true)
	require.NoError(t, err)
	require.Equal(t, first, second)
	edge.Kind, restored.Kind = basetypes.EdgeValueFlow, basetypes.EdgeValueFlow
	first, err = Edge(edge, true)
	require.NoError(t, err)
	second, err = Edge(&restored, true)
	require.NoError(t, err)
	require.NotEqual(t, first, second)
	key, err := Edge(nil, false)
	require.NoError(t, err)
	require.Empty(t, key)
	require.NotEqual(t, Sequence("a\x00b", "c"), Sequence("a", "b\x00c"))
}

// TestMergeAnnotationsPreservesSources keeps supporting diagnostics without graph mutation.
func TestMergeAnnotationsPreservesSources(t *testing.T) {
	left := &basetypes.Edge{From: "a", To: "b", Line: 8, Meta: map[string]any{basetypes.MetaResolverReason: "z", basetypes.MetaSemanticSource: "p2"}, Vias: []string{basetypes.ViaGRPCStub}}
	right := &basetypes.Edge{From: "a", To: "b", Line: 9, Meta: map[string]any{basetypes.MetaResolverReason: "a", basetypes.MetaSemanticSources: []any{"p1"}}, Vias: []string{basetypes.ViaTemporalStub}}
	merged := Merge(left, right)
	require.Equal(t, 8, merged.Line)
	require.Equal(t, []string{"a", "z"}, merged.Meta[MetaResolverReasons])
	require.Equal(t, []string{"p1", "p2"}, merged.Meta[basetypes.MetaSemanticSources])
	require.ElementsMatch(t, []string{basetypes.ViaGRPCStub, basetypes.ViaTemporalStub}, merged.Vias)
	require.Equal(t, "z", left.Meta[basetypes.MetaResolverReason])
	require.NotContains(t, left.Meta, MetaResolverReasons)
	before, err := Edge(left, false)
	require.NoError(t, err)
	after, err := Edge(merged, false)
	require.NoError(t, err)
	require.Equal(t, before, after)
	require.Nil(t, MergeAnnotations(nil, nil))
	require.Equal(t, map[string]any{basetypes.MetaResolverReason: "a"}, MergeAnnotations(nil, map[string]any{basetypes.MetaResolverReason: "a"}))
	_, valid := stringValues([]any{"ok", 1})
	require.False(t, valid)
}

// TestTypedMetadataNormalization checks the fast path and canonical fallback against JSON persistence.
func TestTypedMetadataNormalization(t *testing.T) {
	type binding struct {
		Z string `json:"z"`
		A int    `json:"a"`
	}
	for _, value := range []any{
		nil, []int{1, 2}, []any{"x", float64(2)}, map[string]any{"z": "x", "a": 1},
		binding{Z: "value", A: 1}, &binding{Z: "value", A: 1},
		[]binding{{Z: "value", A: 1}}, map[string]binding{"x": {Z: "value", A: 1}},
		json.RawMessage(`{"z":"value","a":1}`),
	} {
		meta := map[string]any{"binding": value}
		encoded, err := json.Marshal(meta)
		require.NoError(t, err)
		var restored map[string]any
		require.NoError(t, json.Unmarshal(encoded, &restored))
		before, err := Metadata(meta, false)
		require.NoError(t, err)
		after, err := Metadata(restored, false)
		require.NoError(t, err)
		require.Equal(t, before, after)
	}
	deep := map[string]any{"value": "end"}
	for range metadataScanDepth + 1 {
		deep = map[string]any{"nested": deep}
	}
	_, err := Metadata(deep, false)
	require.NoError(t, err)
}

// TestCallSourceSpanIdentity distinguishes exact evidence while retaining Calls coverage.
func TestCallSourceSpanIdentity(t *testing.T) {
	span := func(end uint32) map[string]any {
		return map[string]any{"Type": "call_expression", "StartByte": uint32(10), "EndByte": end,
			"StartLine": 2, "StartCol": 3, "EndLine": 2, "EndCol": int(end) - 7}
	}
	first := &basetypes.Edge{From: "caller", To: "callee", Kind: basetypes.EdgeCalls, SourceFile: "file.go", Line: 2, SourceCol: 3,
		Meta: map[string]any{basetypes.MetaCallSourceSpan: span(20), basetypes.MetaCallSiteID: "unchanged"}}
	second := *first
	second.Meta = map[string]any{basetypes.MetaCallSourceSpan: span(30), basetypes.MetaCallSiteID: "unchanged"}
	fullFirst, err := Edge(first, false)
	require.NoError(t, err)
	fullSecond, err := Edge(&second, false)
	require.NoError(t, err)
	require.NotEqual(t, fullFirst, fullSecond)
	coverageFirst, err := Edge(first, true)
	require.NoError(t, err)
	coverageSecond, err := Edge(&second, true)
	require.NoError(t, err)
	require.Equal(t, coverageFirst, coverageSecond, "exact invocation spans must not split Calls coverage")
	wire, err := json.Marshal(first)
	require.NoError(t, err)
	var restored basetypes.Edge
	require.NoError(t, json.Unmarshal(wire, &restored))
	for _, coverage := range []bool{false, true} {
		before, identityErr := Edge(first, coverage)
		require.NoError(t, identityErr)
		after, identityErr := Edge(&restored, coverage)
		require.NoError(t, identityErr)
		require.Equal(t, before, after)
	}
	first.Kind, second.Kind = basetypes.EdgeArgOf, basetypes.EdgeArgOf
	coverageFirst, err = Edge(first, true)
	require.NoError(t, err)
	coverageSecond, err = Edge(&second, true)
	require.NoError(t, err)
	require.NotEqual(t, coverageFirst, coverageSecond)
}

// TestCallSourceSpanCoverageRetainsMalformedData does not erase unsupported semantic fields.
func TestCallSourceSpanCoverageRetainsMalformedData(t *testing.T) {
	for _, value := range []any{
		"unresolved",
		map[string]any{"Type": "call_expression", "EndByte": 10},
		map[string]any{"Type": "call_expression", "StartByte": 0, "EndByte": 4, "StartLine": 1, "StartCol": 1, "EndLine": 1, "EndCol": 5, "Owner": "semantic"},
		basetypes.SyntaxFact{Type: "call_expression", Text: "run()", StartByte: 0, EndByte: 5, StartLine: 1, StartCol: 1, EndLine: 1, EndCol: 6},
	} {
		meta := map[string]any{basetypes.MetaCallSourceSpan: value}
		full, err := Metadata(meta, false)
		require.NoError(t, err)
		coverage, err := Metadata(meta, true)
		require.NoError(t, err)
		require.NotEmpty(t, coverage)
		require.Equal(t, full, coverage)
	}
}
