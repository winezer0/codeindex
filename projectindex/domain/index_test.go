package domain

import "testing"

// TestActions verifies the stable graph-index lifecycle values.
func TestActions(t *testing.T) {
	if ActionGenerated != "generated" || ActionReused != "reused" {
		t.Fatalf("actions = %q, %q", ActionGenerated, ActionReused)
	}
}

// TestPreparationDiagnosticsIncomplete separates an observed complete build from extraction loss.
func TestPreparationDiagnosticsIncomplete(t *testing.T) {
	for _, test := range []struct {
		name        string
		diagnostics PreparationDiagnostics
		want        bool
	}{
		{name: "complete"},
		{name: "failed", diagnostics: PreparationDiagnostics{FailedFiles: []string{"bad.go"}}, want: true},
		{name: "quarantined", diagnostics: PreparationDiagnostics{QuarantinedFiles: 1}, want: true},
		{name: "skipped", diagnostics: PreparationDiagnostics{SkippedFiles: 1}, want: true},
		{name: "error", diagnostics: PreparationDiagnostics{Errors: []PreparationError{{FilePath: "bad.go", Error: "failed"}}}, want: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			if got := test.diagnostics.Incomplete(); got != test.want {
				t.Fatalf("Incomplete()=%v want=%v", got, test.want)
			}
		})
	}
}
