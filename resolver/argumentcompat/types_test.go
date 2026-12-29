package argumentcompat

import (
	"testing"

	"github.com/winezer0/parser/basetypes"
)

func TestEvaluate(t *testing.T) {
	tests := []struct {
		name     string
		expected []string
		actual   []string
		want     basetypes.EvidenceVerdict
	}{
		{name: "equal", expected: []string{"[]byte"}, actual: []string{"[]byte"}, want: basetypes.EvidenceMatch},
		{name: "conflict", expected: []string{"[]byte"}, actual: []string{"string"}, want: basetypes.EvidenceConflict},
		{name: "interface", expected: []string{"io.Writer"}, actual: []string{"*bytes.Buffer"}, want: basetypes.EvidenceUnknown},
		{name: "unknown", expected: []string{"string"}, actual: []string{""}, want: basetypes.EvidenceUnknown},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Evaluate(tt.expected, tt.actual); got != tt.want {
				t.Fatalf("Evaluate() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestEdgeTypesAndEvidence(t *testing.T) {
	edge := &basetypes.Edge{Meta: map[string]any{basetypes.MetaArgTypes: []any{"string", ""}}}
	got := EdgeTypes(edge)
	if len(got) != 2 || got[0] != "string" || got[1] != "" || !HasEvidence(edge) {
		t.Fatalf("edge argument types = %#v", got)
	}
}

// TestJavaConversionsRemainConservative separates fixed array contradictions from unknown conversions.
func TestJavaConversionsRemainConservative(t *testing.T) {
	for _, tc := range []struct {
		name, expected, actual string
		want                   basetypes.EvidenceVerdict
	}{
		{"same", "String", "String", basetypes.EvidenceMatch},
		{"fixed array", "Object[]", "String", basetypes.EvidenceConflict},
		{"null", "Object[]", "", basetypes.EvidenceUnknown},
		{"explicit null", "Object[]", "null", basetypes.EvidenceUnknown},
		{"covariance", "Object[]", "String[]", basetypes.EvidenceUnknown},
		{"inheritance", "Object", "String", basetypes.EvidenceUnknown},
		{"boxing", "Integer", "int", basetypes.EvidenceUnknown},
		{"generic", "Object[]", "List<String>", basetypes.EvidenceUnknown},
		{"missing expected", "", "String", basetypes.EvidenceUnknown},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := EvaluateLanguage(basetypes.LanguageJava, []string{tc.expected}, []string{tc.actual}); got != tc.want {
				t.Fatalf("verdict=%v want %v", got, tc.want)
			}
		})
	}
	if EvaluateLanguage(basetypes.LanguageJava, nil, []string{"String"}) != basetypes.EvidenceUnknown {
		t.Fatal("missing declaration types became a contradiction")
	}
	if EvaluateLanguage(basetypes.LanguageGo, []string{"[]byte"}, []string{"string"}) != basetypes.EvidenceConflict {
		t.Fatal("changed Go compatibility")
	}
}

// TestRestoredArgumentAndDeclarationTypes preserves unknown slots after JSON-backed storage.
func TestRestoredArgumentAndDeclarationTypes(t *testing.T) {
	for _, raw := range []any{[]string{"String", ""}, []any{"String", 3}} {
		node := &basetypes.Node{Meta: map[string]any{basetypes.MetaParamTypes: raw}}
		edge := &basetypes.Edge{Meta: map[string]any{basetypes.MetaArgTypes: raw}}
		if got := NodeTypes(node); len(got) != 2 || got[0] != "String" || got[1] != "" {
			t.Fatalf("declarations=%#v", got)
		}
		if got := EdgeTypes(edge); len(got) != 2 || got[0] != "String" || got[1] != "" {
			t.Fatalf("arguments=%#v", got)
		}
	}
	if NodeTypes(nil) != nil || NodeTypes(&basetypes.Node{}) != nil || EdgeTypes(nil) != nil || EdgeTypes(&basetypes.Edge{}) != nil {
		t.Fatal("missing types became facts")
	}
	if HasEvidence(&basetypes.Edge{Meta: map[string]any{basetypes.MetaArgTypes: []string{"", " "}}}) {
		t.Fatal("unknown slots became type evidence")
	}
	if NodeTypes(&basetypes.Node{Meta: map[string]any{basetypes.MetaParamTypes: "bad"}}) != nil || EdgeTypes(&basetypes.Edge{Meta: map[string]any{basetypes.MetaArgTypes: "bad"}}) != nil {
		t.Fatal("malformed types accepted")
	}
}
