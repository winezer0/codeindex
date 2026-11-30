package rule

import (
	"os"
	"path/filepath"
	"testing"
)

// TestLoader_LoadRuleMetadata verifies explicit matching and confirmation metadata.
func TestLoader_LoadRuleMetadata(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "rules.yaml")
	data := `rules:
    - name: metadata-rule
      locate: CODE
      severity: high
      category: sensitive_data_leak
      match: direct
      confirmation_kind: secret
      sinks: ["password"]
      description: Fixture audit guidance
`
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatalf("write rules: %v", err)
	}
	rules, err := NewLoader(path).Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if rules.Count() != 1 {
		t.Fatalf("Count() = %d", rules.Count())
	}
	got := rules.Rules[0]
	if got.ConfirmationKind != "secret" || got.GetMode() != ModeNone {
		t.Fatalf("metadata = %#v", got)
	}
}
