package rule

import (
	"github.com/winezer0/codeindex/ruleengine/evidencekind"
	"path/filepath"
	"testing"
)

// TestSharedFixtureReferences validates both fixture ownership and language contracts.
func TestSharedFixtureReferences(t *testing.T) {
	for _, test := range []struct {
		file  RuleTestFile
		valid bool
	}{
		{RuleTestFile{Content: "inline"}, true},
		{RuleTestFile{Fixture: "vulndemo/others/sample.go"}, true},
		{RuleTestFile{Fixture: "vulndemo/../outside.go"}, false},
		{RuleTestFile{Fixture: "outside.go"}, false},
		{RuleTestFile{Fixture: "vulndemo/sample.go", Content: "conflict"}, false},
		{RuleTestFile{Fixture: filepath.Join(t.TempDir(), "sample.go")}, false},
	} {
		err := ValidateFixtureSource(test.file)
		if (err == nil) != test.valid {
			t.Fatalf("file=%#v error=%v", test.file, err)
		}
	}
	for _, test := range []struct {
		languages []string
		language  string
		want      bool
	}{
		{nil, "go", true}, {[]string{"go"}, "GO", true}, {[]string{"go"}, "java", false},
	} {
		if testLanguageAllowed(test.languages, test.language) != test.want {
			t.Fatal("language boundary mismatch")
		}
	}
}

// TestExplicitVerificationKind checks the closed confirmation contract set.
func TestExplicitVerificationKind(t *testing.T) {
	for _, kind := range []string{"data", "call", "state", "resource", "config", "secret", "", "boundary", "state_flow"} {
		t.Run(kind, func(t *testing.T) {
			current := Rule{Name: "audit", Description: "audit", Category: CategoryFileOperation, Severity: SeverityMedium, Mode: ModeNone, Locate: LocateCode, Sinks: []string{"signal"}}
			current.ConfirmationKind = evidencekind.Kind(kind)
			err := current.Validate()
			valid := kind != "" && kind != "boundary" && kind != "state_flow"
			if (err == nil) != valid {
				t.Fatalf("kind=%q error=%v", kind, err)
			}
		})
	}
}
