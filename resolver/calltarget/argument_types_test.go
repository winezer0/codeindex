package calltarget

import (
	"testing"

	"github.com/winezer0/parser/basetypes"
)

func TestAPIParamTypesCompatible(t *testing.T) {
	if !apiParamTypesCompatible([]string{"[]byte"}, []string{"[]byte"}) {
		t.Fatal("equal slice types should match")
	}
	if apiParamTypesCompatible([]string{"[]byte"}, []string{"string"}) {
		t.Fatal("proven type conflict should not match")
	}
	if !apiParamTypesCompatible([]string{"io.Writer"}, []string{"*bytes.Buffer"}) {
		t.Fatal("interface-shaped API parameter should remain compatible")
	}
	if !apiParamTypesCompatible([]string{"string"}, []string{""}) {
		t.Fatal("unknown argument type should not reject a candidate")
	}
}

func TestEdgeArgTypesSupportsJSONShape(t *testing.T) {
	edge := &basetypes.Edge{Meta: map[string]any{
		basetypes.MetaArgTypes: []any{"string", ""},
	}}
	got := edgeArgTypes(edge)
	if len(got) != 2 || got[0] != "string" || got[1] != "" {
		t.Fatalf("edge argument types = %#v", got)
	}
}
