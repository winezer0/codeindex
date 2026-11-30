package rule

import (
	"encoding/json"
	"strconv"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

// TestDefinitionRejectsLegacyFields ensures old configuration never silently changes semantics.
func TestDefinitionRejectsLegacyFields(t *testing.T) {
	for _, field := range []string{"mode", "dimension", "tags", "audit_requirements", "match_options"} {
		t.Run(field, func(t *testing.T) {
			var current Rule
			if err := yaml.Unmarshal([]byte(field+": old\n"), &current); err == nil {
				t.Fatal("obsolete YAML field accepted")
			}
			if err := json.Unmarshal([]byte(`{"`+field+`":"old"}`), &current); err == nil {
				t.Fatal("obsolete JSON field accepted")
			}
		})
	}
}

// TestDefinitionKeepsMatchAndConfirmationKindIndependent covers both serialized formats and description-only changes.
func TestDefinitionKeepsMatchAndConfirmationKindIndependent(t *testing.T) {
	input := Rule{ID: "sample", Name: "sample", Description: "Inspect shared state", Category: "concurrency.toctou", Severity: SeverityMedium, Mode: ModeCF, ConfirmationKind: "state", Locate: LocateNode, Sinks: []string{"os.Create"}}
	for _, format := range []string{"yaml", "json"} {
		t.Run(format, func(t *testing.T) {
			marshal, unmarshal := yaml.Marshal, yaml.Unmarshal
			if format == "json" {
				marshal = json.Marshal
				unmarshal = json.Unmarshal
			}
			data, err := marshal(input)
			if err != nil {
				t.Fatal(err)
			}
			var got Rule
			if err := unmarshal(data, &got); err != nil {
				t.Fatal(err)
			}
			if got.Mode != ModeCF || got.ConfirmationKind != "state" {
				t.Fatalf("contract=%+v", got)
			}
			if strings.Contains(string(data), "audit_requirements") {
				t.Fatal("legacy field serialized")
			}
			got.Description = "Different review guidance"
			if err := got.Validate(); err != nil {
				t.Fatal(err)
			}
			if got.Mode != input.Mode || got.ConfirmationKind != input.ConfirmationKind {
				t.Fatal("description changed execution contract")
			}
		})
	}
}

// TestDefinitionRequiresExplicitMetadata rejects omitted matching, verification and location values.
func TestDefinitionRequiresExplicitMetadata(t *testing.T) {
	base := Rule{ID: "sample", Name: "sample", Description: "Inspect resource limits", Category: "resource.exhaustion", Severity: SeverityMedium, Mode: ModeCF, ConfirmationKind: "resource", Locate: LocateNode, Sinks: []string{"io.ReadAll"}}
	for _, test := range []struct {
		name   string
		change func(*Rule)
	}{
		{"match", func(r *Rule) { r.Mode = "" }}, {"confirmation_kind", func(r *Rule) { r.ConfirmationKind = "" }},
		{"locate", func(r *Rule) { r.Locate = "" }}, {"description", func(r *Rule) { r.Description = " " }},
	} {
		t.Run(test.name, func(t *testing.T) {
			current := base
			test.change(&current)
			if err := current.Validate(); err == nil {
				t.Fatal("missing metadata accepted")
			}
		})
	}
	var current Rule
	if err := current.UnmarshalJSON([]byte(`{} {}`)); err == nil {
		t.Fatal("trailing definition accepted")
	}
	if err := current.UnmarshalJSON([]byte(`{} ?`)); err == nil {
		t.Fatal("invalid trailing data accepted")
	}
}

// TestConfirmationKindRejectsLegacyField uses standard unknown-field errors for obsolete input.
func TestConfirmationKindRejectsLegacyField(t *testing.T) {
	for _, test := range []struct {
		name, yaml, json string
	}{
		{"legacy", "verify: data\n", `{"verify":"data"}`},
		{"empty", "verify: ''\n", `{"verify":""}`},
		{"null", "verify: null\n", `{"verify":null}`},
		{"both", "confirmation_kind: data\nverify: data\n", `{"confirmation_kind":"data","verify":"data"}`},
		{"both reversed", "verify: state\nconfirmation_kind: data\n", `{"verify":"state","confirmation_kind":"data"}`},
		{"merged", "<<: {verify: data}\nconfirmation_kind: data\n", `{"confirmation_kind":"data","verify":false}`},
	} {
		t.Run(test.name, func(t *testing.T) {
			for _, format := range []string{"yaml", "json"} {
				t.Run(format, func(t *testing.T) {
					current := Rule{Name: "unchanged"}
					var err error
					if format == "yaml" {
						err = yaml.Unmarshal([]byte(test.yaml), &current)
					} else {
						err = json.Unmarshal([]byte(test.json), &current)
					}
					wantError := `json: unknown field "verify"`
					if format == "yaml" {
						line := 1
						if test.name == "both" {
							line = 2
						}
						wantError = "yaml: unmarshal errors:\n  line " + strconv.Itoa(line) + ": field verify not found in type rule.definition"
					}
					if err == nil || err.Error() != wantError {
						t.Fatalf("error = %v, want %q", err, wantError)
					}
					if current.Name != "unchanged" {
						t.Fatal("invalid definition changed receiver")
					}
				})
			}
		})
	}
}

// TestConfirmationKindRoundTrip verifies every explicit contract and rejects implicit defaults.
func TestConfirmationKindRoundTrip(t *testing.T) {
	for _, kind := range []string{"data", "call", "state", "resource", "config", "secret", "", "auto", "invalid", " "} {
		t.Run(kind, func(t *testing.T) {
			for _, format := range []string{"yaml", "json"} {
				t.Run(format, func(t *testing.T) {
					marshal, unmarshal := yaml.Marshal, yaml.Unmarshal
					if format == "json" {
						marshal, unmarshal = json.Marshal, json.Unmarshal
					}
					input := Rule{ID: "sample", Name: "sample", Description: "Inspect operation", Severity: SeverityHigh, Category: "custom", Mode: ModeNone, Locate: LocateCode, Sinks: []string{"marker"}}
					data, err := marshal(input)
					if err != nil {
						t.Fatal(err)
					}
					// Decode the external spelling independently of the Go field name.
					if format == "json" {
						data = []byte(strings.Replace(string(data), `"confirmation_kind":""`, `"confirmation_kind":`+strconv.Quote(kind), 1))
					} else {
						data = []byte(strings.Replace(string(data), `confirmation_kind: ""`, "confirmation_kind: "+strconv.Quote(kind), 1))
					}
					var got Rule
					if err := unmarshal(data, &got); err != nil {
						t.Fatal(err)
					}
					if string(got.ConfirmationKind) != kind {
						t.Fatalf("kind = %q, want %q", got.ConfirmationKind, kind)
					}
					valid := kind != "" && kind != "auto" && kind != "invalid" && kind != " "
					if err := got.Validate(); (err == nil) != valid {
						t.Fatalf("Validate() = %v, valid = %t", err, valid)
					}
					encoded, err := marshal(got)
					if err != nil {
						t.Fatal(err)
					}
					if strings.Contains(string(encoded), `"verify"`) || strings.Contains(string(encoded), "verify:") || !strings.Contains(string(encoded), "confirmation_kind") {
						t.Fatalf("unexpected contract: %s", encoded)
					}
				})
			}
		})
	}
}
