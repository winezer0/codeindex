package finding

import (
	"reflect"
	"testing"

	"github.com/winezer0/codeindex/ruleengine/rule"
)

// TestBindRuleCopiesContract verifies ownership and all metadata fields.
func TestBindRuleCopiesContract(t *testing.T) {
	current := &rule.Rule{ConfirmationKind: "data", Name: "operation", Mode: rule.ModeCF, Locate: rule.LocateNode,
		Severity: rule.SeverityMedium, Category: "resource.exhaustion", Description: "Verify release ownership"}
	var result Finding
	result.BindRule(current)
	want := Finding{RuleName: current.Name, RuleType: current.Mode, Locate: current.Locate,
		Severity: current.Severity, Category: current.Category, ConfirmationKind: current.ConfirmationKind,
		Description: "Verify release ownership"}
	current.Description = "changed"
	if !reflect.DeepEqual(result, want) {
		t.Fatalf("contract=%#v want=%#v", result, want)
	}
}
