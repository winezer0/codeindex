package duration

import (
	"encoding/json"
	"testing"
	"time"
)

// TestDurationContract verifies parsing and JSON round trips.
func TestDurationContract(t *testing.T) {
	value, err := ParseDuration("1min30s")
	if err != nil || value.Value() != 90*time.Second || value.String() != "1m30s" {
		t.Fatalf("value = %v, error = %v", value, err)
	}
	encoded, err := json.Marshal(value)
	if err != nil || string(encoded) != `"1m30s"` {
		t.Fatalf("encoded = %s, error = %v", encoded, err)
	}
	var decoded Duration
	if err := json.Unmarshal(encoded, &decoded); err != nil || decoded != value {
		t.Fatalf("decoded = %v, error = %v", decoded, err)
	}
	text, err := value.MarshalText()
	if err != nil || string(text) != "1m30s" {
		t.Fatalf("text = %s, error = %v", text, err)
	}
}

// TestDurationValidation verifies invalid and nil targets fail closed.
func TestDurationValidation(t *testing.T) {
	tests := []string{"soon", "-1s"}
	for _, input := range tests {
		if _, err := ParseDuration(input); err == nil {
			t.Fatalf("ParseDuration(%q) error = nil", input)
		}
	}
	var target *Duration
	if err := target.UnmarshalText([]byte("1s")); err == nil {
		t.Fatal("nil text target error = nil")
	}
	if err := target.UnmarshalJSON([]byte(`"1s"`)); err == nil {
		t.Fatal("nil target error = nil")
	}
	var value Duration
	if err := value.UnmarshalJSON([]byte(`1`)); err == nil {
		t.Fatal("numeric JSON error = nil")
	}
	if err := value.UnmarshalJSON([]byte(`null`)); err != nil || value != 0 {
		t.Fatalf("null value = %v, error = %v", value, err)
	}
}
