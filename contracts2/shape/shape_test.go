package shape_test

import (
	"testing"

	"github.com/winezer0/codeindex/contracts2"
	"github.com/winezer0/codeindex/contracts2/shape"
)

func TestExtractShape_ValidJSON(t *testing.T) {
	data := []byte(`{
		"name": "UserProfile",
		"type": "struct",
		"fields": [
			{"name": "id", "type": "int", "required": true},
			{"name": "email", "type": "string", "json_tag": "email", "required": false}
		]
	}`)

	got, err := shape.ExtractShape(data)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.Name != "UserProfile" {
		t.Errorf("expected name UserProfile, got %s", got.Name)
	}
	if got.Type != "struct" {
		t.Errorf("expected type struct, got %s", got.Type)
	}
	if len(got.Fields) != 2 {
		t.Fatalf("expected 2 fields, got %d", len(got.Fields))
	}
	if got.Fields[0].Name != "id" || !got.Fields[0].Required {
		t.Errorf("field[0] mismatch: %+v", got.Fields[0])
	}
	if got.Fields[1].Name != "email" || got.Fields[1].Required {
		t.Errorf("field[1] mismatch: %+v", got.Fields[1])
	}
}

func TestExtractShape_InvalidJSON(t *testing.T) {
	data := []byte(`not json`)
	_, err := shape.ExtractShape(data)
	if err == nil {
		t.Fatal("expected error for invalid JSON")
	}
}

func TestExtractShape_EmptyFields(t *testing.T) {
	data := []byte(`{"name": "Empty"}`)
	got, err := shape.ExtractShape(data)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(got.Fields) != 0 {
		t.Errorf("expected 0 fields, got %d", len(got.Fields))
	}
}

func TestInferType_AllTypes(t *testing.T) {
	tests := []struct {
		name string
		val  any
		want string
	}{
		{"string", "hello", "string"},
		{"int", float64(42), "int"},
		{"float", float64(3.14), "float64"},
		{"bool", true, "bool"},
		{"null", nil, "null"},
		{"array", []any{1, 2}, "array"},
		{"object", map[string]any{"k": "v"}, "object"},
		{"unknown", struct{}{}, "unknown"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := shape.InferType(tt.val)
			if got != tt.want {
				t.Errorf("InferType(%v) = %s, want %s", tt.val, got, tt.want)
			}
		})
	}
}

func TestEnrichShapeMeta_NonNil(t *testing.T) {
	data := []byte(`{"name": "Req"}`)
	sh, err := shape.ExtractShape(data)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	c := &contracts2.Contract{
		Meta: map[string]any{"existing": "data"},
	}
	shape.EnrichShapeMeta(c, sh)

	if c.Meta["shape"] == nil {
		t.Error("expected shape in Meta")
	}
	if c.Meta["schema_source"] != "extracted" {
		t.Errorf("expected schema_source=extracted, got %v", c.Meta["schema_source"])
	}
	if c.Meta["existing"] != "data" {
		t.Error("existing Meta data should be preserved")
	}
}

func TestEnrichShapeMeta_NilContract(t *testing.T) {
	data := []byte(`{"name": "Req"}`)
	sh, err := shape.ExtractShape(data)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	// Should not panic
	shape.EnrichShapeMeta(nil, sh)
}

func TestEnrichShapeMeta_NilShape(t *testing.T) {
	c := &contracts2.Contract{
		Meta: map[string]any{"existing": "data"},
	}
	shape.EnrichShapeMeta(c, nil)
	// Should not panic
	if c.Meta["existing"] != "data" {
		t.Error("Meta should be unchanged")
	}
}
