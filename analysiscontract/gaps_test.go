package analysiscontract

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/parser/basetypes"
)

// TestDiagnosticNature checks conservative defaults and authoritative budget signals.
func TestDiagnosticNature(t *testing.T) {
	for _, tt := range []struct {
		name       string
		nature     DiagnosticNature
		code       string
		truncated  bool
		want       DiagnosticNature
		incomplete bool
	}{
		{"unknown", "future", "future_gap", false, DiagnosticMissing, true},
		{"missing", "", GapAccessValueFlowUnproven, false, DiagnosticMissing, true},
		{"filtered", DiagnosticFiltered, GapAccessValueFlowUnproven, false, DiagnosticFiltered, false},
		{"excluded definition branch", DiagnosticFiltered, basetypes.GapValueDefinitionMissing, false, DiagnosticFiltered, false},
		{"excluded opaque branch", DiagnosticFiltered, basetypes.GapOpaqueValueFlow, false, DiagnosticFiltered, false},
		{"unresolved definition branch", DiagnosticMissing, basetypes.GapValueDefinitionMissing, false, DiagnosticMissing, true},
		{"unresolved opaque branch", DiagnosticMissing, basetypes.GapOpaqueValueFlow, false, DiagnosticMissing, true},
		{"opaque budget retained", DiagnosticBudget, basetypes.GapOpaqueValueFlow, false, DiagnosticBudget, true},
		{"budget overrides filtered", DiagnosticFiltered, basetypes.GapValueContextBudget, false, DiagnosticBudget, true},
		{"truncation overrides filtered", DiagnosticFiltered, GapAccessValueFlowUnproven, true, DiagnosticBudget, true},
		{"explicit budget", DiagnosticBudget, "future_limit", false, DiagnosticBudget, true},
		{"binding budget", "", basetypes.GapValueBindingBudget, false, DiagnosticBudget, true},
		{"complete empty", "", GapNoPath, false, DiagnosticMissing, false},
		{"bounded empty", "", GapNoPath, true, DiagnosticBudget, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			require.Equal(t, tt.want, NormalizeDiagnosticNature(tt.nature, tt.code, tt.truncated))
			require.Equal(t, tt.incomplete, GapAffectsCompleteness(tt.nature, tt.code, tt.truncated))
		})
	}
}
