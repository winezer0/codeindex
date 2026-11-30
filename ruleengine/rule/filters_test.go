package rule

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoaderReadsGroupedRuleFilters(t *testing.T) {
	path := filepath.Join(t.TempDir(), "rules.yaml")
	data := `rules:
    - name: grouped-filters
      severity: high
      category: command_injection
      match: call
      confirmation_kind: data
      sources: ["app.Input"]
      sinks: ["os/exec.Command"]
      source_filters:
        kinds: [function]
        packages: [app/input]
      sink_filters:
        kinds: [function, method]
        packages: [os/exec]
      edge_filters:
        kinds: [calls, value_flow]
        origins: [ast_resolved, lsp_resolved]
      description: Fixture audit guidance
      locate: NODE
`
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatalf("write rule file: %v", err)
	}
	rules, err := NewLoader(path).Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if len(rules.Rules) != 1 {
		t.Fatalf("rule count = %d, want 1", len(rules.Rules))
	}
	got := rules.Rules[0]
	if err := got.Validate(); err != nil {
		t.Fatalf("Validate() error = %v", err)
	}
	if got.SourceFilters == nil || strings.Join(got.SourceFilters.Kinds, ",") != "function" || strings.Join(got.SourceFilters.Packages, ",") != "app/input" {
		t.Fatalf("source filters = %#v", got.SourceFilters)
	}
	if got.SinkFilters == nil || strings.Join(got.SinkFilters.Kinds, ",") != "function,method" || strings.Join(got.SinkFilters.Packages, ",") != "os/exec" {
		t.Fatalf("sink filters = %#v", got.SinkFilters)
	}
	if got.EdgeFilters == nil || strings.Join(got.EdgeFilters.Kinds, ",") != "calls,value_flow" || strings.Join(got.EdgeFilters.Origins, ",") != "ast_resolved,lsp_resolved" {
		t.Fatalf("edge filters = %#v", got.EdgeFilters)
	}

	encoded, err := json.Marshal(got)
	if err != nil {
		t.Fatalf("MarshalJSON() error = %v", err)
	}
	var roundTrip Rule
	if err := json.Unmarshal(encoded, &roundTrip); err != nil {
		t.Fatalf("UnmarshalJSON() error = %v", err)
	}
	if roundTrip.SourceFilters == nil || roundTrip.SinkFilters == nil || roundTrip.EdgeFilters == nil || roundTrip.EdgeFilters.Origins[1] != "lsp_resolved" {
		t.Fatalf("JSON round trip filters = %#v / %#v / %#v", roundTrip.SourceFilters, roundTrip.SinkFilters, roundTrip.EdgeFilters)
	}
}

func TestRuleValidateRejectsEmptyGroupedFilterValues(t *testing.T) {
	base := func() Rule {
		return Rule{Description: "Fixture audit guidance", Locate: "NODE", ConfirmationKind: "data", Name: "filters", Severity: SeverityHigh, Category: CategoryCommandInjection, Mode: ModeCF, Sources: []string{"source"}, Sinks: []string{"sink"}}
	}
	tests := []struct {
		name   string
		mutate func(*Rule)
		want   string
	}{
		{name: "source kind", mutate: func(value *Rule) { value.SourceFilters = &EndpointFilters{Kinds: []string{" "}} }, want: "source_filters.kinds"},
		{name: "source package", mutate: func(value *Rule) { value.SourceFilters = &EndpointFilters{Packages: []string{""}} }, want: "source_filters.packages"},
		{name: "sink kind", mutate: func(value *Rule) { value.SinkFilters = &EndpointFilters{Kinds: []string{" "}} }, want: "sink_filters.kinds"},
		{name: "sink package", mutate: func(value *Rule) { value.SinkFilters = &EndpointFilters{Packages: []string{""}} }, want: "sink_filters.packages"},
		{name: "edge kind", mutate: func(value *Rule) { value.EdgeFilters = &EdgeFilters{Kinds: []string{" "}} }, want: "edge_filters.kinds"},
		{name: "edge origin", mutate: func(value *Rule) { value.EdgeFilters = &EdgeFilters{Origins: []string{""}} }, want: "edge_filters.origins"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			value := base()
			test.mutate(&value)
			err := value.Validate()
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("Validate() error = %v, want field %q", err, test.want)
			}
		})
	}
}
