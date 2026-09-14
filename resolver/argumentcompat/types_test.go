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
