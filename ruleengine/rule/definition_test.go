package rule

import (
	"encoding/json"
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

// TestDefinitionKeepsMatchAndVerifyIndependent covers both serialized formats and description-only changes.
func TestDefinitionKeepsMatchAndVerifyIndependent(t *testing.T) {
	input := Rule{ID: "sample", Name: "sample", Description: "Inspect shared state", Category: "concurrency.toctou", Severity: SeverityMedium, Mode: ModeCF, Verify: "state", Locate: LocateNode, Sinks: []string{"os.Create"}}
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
			if got.Mode != ModeCF || got.Verify != "state" {
				t.Fatalf("contract=%+v", got)
			}
			if strings.Contains(string(data), "audit_requirements") {
				t.Fatal("legacy field serialized")
			}
			got.Description = "Different review guidance"
			if err := got.Validate(); err != nil {
				t.Fatal(err)
			}
			if got.Mode != input.Mode || got.Verify != input.Verify {
				t.Fatal("description changed execution contract")
			}
		})
	}
}

// TestDefinitionRequiresExplicitMetadata rejects omitted matching, verification and location values.
func TestDefinitionRequiresExplicitMetadata(t *testing.T) {
	base := Rule{ID: "sample", Name: "sample", Description: "Inspect resource limits", Category: "resource.exhaustion", Severity: SeverityMedium, Mode: ModeCF, Verify: "resource", Locate: LocateNode, Sinks: []string{"io.ReadAll"}}
	for _, test := range []struct {
		name   string
		change func(*Rule)
	}{
		{"match", func(r *Rule) { r.Mode = "" }}, {"verify", func(r *Rule) { r.Verify = "" }},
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
