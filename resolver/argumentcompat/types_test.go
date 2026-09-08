package argumentcompat

import (
	"testing"

	"github.com/winezer0/parser/basetypes"
)

func TestCompatible(t *testing.T) {
	tests := []struct {
		name     string
		expected []string
		actual   []string
		want     bool
	}{
		{name: "equal", expected: []string{"[]byte"}, actual: []string{"[]byte"}, want: true},
		{name: "conflict", expected: []string{"[]byte"}, actual: []string{"string"}},
		{name: "interface", expected: []string{"io.Writer"}, actual: []string{"*bytes.Buffer"}, want: true},
		{name: "unknown", expected: []string{"string"}, actual: []string{""}, want: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Compatible(tt.expected, tt.actual); got != tt.want {
				t.Fatalf("Compatible() = %t, want %t", got, tt.want)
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
