package detector

import "testing"

func TestRegistryRejectsDuplicatesAndReturnsSnapshots(t *testing.T) {
	registry := NewRegistry()
	original := &Detector{
		Name: "demo", Severity: "warning", Languages: map[string]string{"Go": "(identifier) @match"},
		Tags: []string{"security"},
	}
	if err := registry.Register(original); err != nil {
		t.Fatalf("register detector: %v", err)
	}
	original.Tags[0] = "changed"
	original.Languages["Go"] = "changed"

	got := registry.Lookup("demo")
	if got == nil || got.Tags[0] != "security" || got.Languages["go"] != "(identifier) @match" {
		t.Fatalf("registry returned a mutable or unnormalized detector: %#v", got)
	}
	if err := registry.Register(&Detector{Name: "demo"}); err == nil {
		t.Fatal("duplicate detector registration unexpectedly succeeded")
	}
}

func TestRuleSpecToDetectorDefaults(t *testing.T) {
	got := (RuleSpec{Name: "rule", Pat: map[string]string{"Go": "(identifier) @match"}}).ToDetector()
	if got.Category != CategorySAST || got.Severity != "warning" || !got.ExcludeTests {
		t.Fatalf("unexpected defaults: %#v", got)
	}
	if got.Languages["go"] != "(identifier) @match" {
		t.Fatalf("language key was not normalized: %#v", got.Languages)
	}
}
