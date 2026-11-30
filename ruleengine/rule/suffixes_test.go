package rule

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

// TestTextSuffixes verifies all language and suffix combinations.
func TestTextSuffixes(t *testing.T) {
	var absent *Rule
	if _, err := absent.TextSuffixes(); err == nil {
		t.Fatal("nil rule accepted")
	}
	tests := []struct {
		name      string
		languages []string
		suffixes  []string
		want      []string
		invalid   bool
	}{
		{name: "unrestricted", want: []string{}},
		{name: "language", languages: []string{"rust"}, want: []string{".rs"}},
		{name: "suffix", suffixes: []string{".ENV.Production", ".env.production"}, want: []string{".env.production"}},
		{name: "union", languages: []string{"rust"}, suffixes: []string{".RS", ".conf"}, want: []string{".conf", ".rs"}},
		{name: "dot", suffixes: []string{"."}, invalid: true},
		{name: "path", suffixes: []string{"./secret"}, invalid: true},
		{name: "wildcard", suffixes: []string{".*"}, invalid: true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, err := (&Rule{Description: "Fixture audit guidance", Locate: "NODE", ConfirmationKind: "data", Mode: "call", Languages: test.languages, Suffixes: test.suffixes}).TextSuffixes()
			if (err != nil) != test.invalid || (!test.invalid && !reflect.DeepEqual(got, test.want)) {
				t.Fatalf("TextSuffixes() = %v, %v; want %v, invalid %v", got, err, test.want, test.invalid)
			}
		})
	}
}

// TestSuffixesJSON verifies the inline HTTP rule field contract.
func TestSuffixesJSON(t *testing.T) {
	var current Rule
	if err := json.Unmarshal([]byte(`{"name":"config","description":"Inspect configuration secrets","match":"direct","confirmation_kind":"data","locate":"CODE","severity":"high","category":"sensitive_data_leak","sinks":["password"],"suffixes":[".env"]}`), &current); err != nil {
		t.Fatal(err)
	}
	if err := current.Validate(); err != nil || !reflect.DeepEqual(current.Suffixes, []string{".env"}) {
		t.Fatalf("inline rule = %#v, %v", current, err)
	}
	encoded, err := json.Marshal(current)
	if err != nil || !strings.Contains(string(encoded), `"suffixes":[".env"]`) {
		t.Fatalf("export = %s, %v", encoded, err)
	}
}

// TestValidateFileSuffixMode checks that only NONE CODE accepts suffixes.
func TestValidateFileSuffixMode(t *testing.T) {
	for _, mode := range []RuleMode{ModeNone, ModeCF, ModeTF, RuleMode("REG")} {
		t.Run(string(mode), func(t *testing.T) {
			current := Rule{Description: "Fixture audit guidance", ConfirmationKind: "data", Name: "suffix", Severity: SeverityHigh, Category: CategorySensitiveDataLeak, Mode: mode, Locate: LocateCode, Sinks: []string{"secret"}, Suffixes: []string{".env"}}
			err := current.Validate()
			if (err == nil) != (mode == ModeNone) {
				t.Fatalf("Validate() = %v for mode %q", err, mode)
			}
		})
	}
	node := Rule{Description: "Fixture audit guidance", ConfirmationKind: "data", Name: "node", Severity: SeverityHigh, Category: CategorySensitiveDataLeak,
		Mode: ModeCF, Locate: LocateNode, Sinks: []string{"sink"}, Suffixes: []string{".env"}}
	if err := node.Validate(); err == nil {
		t.Fatal("NODE rule accepted suffixes")
	}
}
